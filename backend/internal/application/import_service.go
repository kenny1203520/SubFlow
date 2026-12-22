package application

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"subflow/internal/domain"
)

const (
	ImportPreviewAction = "import.previewed"
	ImportCommitAction  = "import.completed"
	importResource      = "import"
)

// ImportCounts summarises a plan. It holds no file content.
type ImportCounts struct {
	Rows        int `json:"rows"`
	Expenses    int `json:"expenses"`
	Settlements int `json:"settlements"`
	Errors      int `json:"errors"`
	Duplicates  int `json:"duplicates"`
	Skipped     int `json:"skipped"`
	NewMembers  int `json:"newMembers"`
	// PossibleDuplicates are left out; IncludedDuplicates were chosen anyway.
	PossibleDuplicates int `json:"possibleDuplicates"`
	IncludedDuplicates int `json:"includedDuplicates"`
}

type ImportPreview struct {
	Preset       string             `json:"preset"`
	FileHash     string             `json:"fileHash"`
	Headers      []string           `json:"headers"`
	NeedsMapping bool               `json:"needsMapping"`
	Rows         []ImportRowPreview `json:"rows"`
	Members      []ImportMember     `json:"members"`
	Categories   []ImportCategory   `json:"categories"`
	Counts       ImportCounts       `json:"counts"`
	CanCommit    bool               `json:"canCommit"`
}

type ImportResult struct {
	Expenses       int `json:"expenses"`
	Settlements    int `json:"settlements"`
	MembersCreated int `json:"membersCreated"`
	Duplicates     int `json:"duplicates"`
	Skipped        int `json:"skipped"`

	PossibleDuplicates int `json:"possibleDuplicates"`
}

func (plan *importPlan) counts() ImportCounts {
	counts := ImportCounts{Rows: len(plan.rows)}
	for _, row := range plan.rows {
		if row.preview.PossibleDuplicate && row.preview.Status == ImportStatusReady {
			counts.IncludedDuplicates++
		}
		switch {
		case row.preview.Status == ImportStatusPossibleDuplicate:
			counts.PossibleDuplicates++
		case row.preview.Status == ImportStatusError:
			counts.Errors++
		case row.preview.Status == ImportStatusDuplicate:
			counts.Duplicates++
		case row.preview.Status == ImportStatusSkipped:
			counts.Skipped++
		case row.settlement != nil:
			counts.Settlements++
		default:
			counts.Expenses++
		}
	}
	for _, member := range plan.members {
		if member.Action == ImportMemberCreate {
			counts.NewMembers++
		}
	}
	return counts
}

func (c ImportCounts) auditDetails(preset string) map[string]any {
	return map[string]any{"preset": preset, "rows": c.Rows, "expenses": c.Expenses, "settlements": c.Settlements, "errors": c.Errors, "duplicates": c.Duplicates, "skipped": c.Skipped, "new_members": c.NewMembers, "possible_duplicates": c.PossibleDuplicates, "included_duplicates": c.IncludedDuplicates}
}

// RejectImport records a request refused before its file could be read.
func (s *Service) RejectImport(ctx context.Context, userID, groupID, action, code string) error {
	return s.importFailure(ctx, userID, groupID, action, map[string]any{"reason": code}, importError(code))
}

func (s *Service) importFailure(ctx context.Context, userID, groupID, action string, details map[string]any, cause error) error {
	var rejected *ImportError
	if _, ok := details["reason"]; !ok && errors.As(cause, &rejected) {
		details["reason"] = rejected.Code
	}
	return s.auditedFailureDetails(ctx, userID, groupID, action, importResource, "", details, cause)
}

// PreviewImport reports what committing the file would do. It writes nothing
// but the audit row.
func (s *Service) PreviewImport(ctx context.Context, userID, groupID string, data []byte, options ImportOptions) (*ImportPreview, error) {
	plan, err := s.planImport(ctx, userID, groupID, data, options)
	if err != nil {
		return nil, s.importFailure(ctx, userID, groupID, ImportPreviewAction, map[string]any{}, err)
	}
	preview := &ImportPreview{Preset: plan.sheet.preset, FileHash: fileHash(data), Headers: plan.sheet.headers, NeedsMapping: plan.sheet.needsMapping, Rows: make([]ImportRowPreview, len(plan.rows)), Members: plan.members, Categories: plan.categories, Counts: plan.counts()}
	for i, row := range plan.rows {
		preview.Rows[i] = row.preview
	}
	preview.CanCommit = preview.Counts.Errors == 0 && preview.Counts.Expenses+preview.Counts.Settlements > 0
	if err := s.audit(ctx, userID, groupID, ImportPreviewAction, importResource, "", "success", encodeAuditSummary(preview.Counts.auditDetails(preview.Preset), nil)); err != nil {
		return nil, err
	}
	return preview, nil
}

// CommitImport writes every new row of a previewed file in one transaction,
// or nothing at all.
func (s *Service) CommitImport(ctx context.Context, userID, groupID string, data []byte, options ImportOptions) (*ImportResult, error) {
	fail := func(details map[string]any, err error) (*ImportResult, error) {
		return nil, s.importFailure(ctx, userID, groupID, ImportCommitAction, details, err)
	}
	if options.FileHash == "" || !strings.EqualFold(options.FileHash, fileHash(data)) {
		return fail(map[string]any{}, importError("file_changed"))
	}
	plan, err := s.planImport(ctx, userID, groupID, data, options)
	if err != nil {
		return fail(map[string]any{}, err)
	}
	counts := plan.counts()
	details := counts.auditDetails(plan.sheet.preset)
	if plan.sheet.needsMapping {
		return fail(details, importError("needs_mapping"))
	}
	if counts.Errors > 0 {
		return fail(details, importError("invalid_rows"))
	}
	result := &ImportResult{Expenses: counts.Expenses, Settlements: counts.Settlements, Duplicates: counts.Duplicates, Skipped: counts.Skipped, PossibleDuplicates: counts.PossibleDuplicates}
	line := 0
	err = s.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		for _, id := range plan.stale {
			if err := s.Stores.ImportRecords.Delete(tx, id); err != nil {
				return err
			}
		}
		created, err := s.createImportMembers(tx, userID, groupID, plan)
		if err != nil {
			return err
		}
		result.MembersCreated = len(created)
		for _, row := range plan.rows {
			line = row.preview.Line
			if err := s.writeImportRow(tx, userID, groupID, row, created); err != nil {
				return err
			}
		}
		line = 0
		return s.audit(tx, userID, groupID, ImportCommitAction, importResource, "", "success", encodeAuditSummary(map[string]any{"preset": plan.sheet.preset, "expenses": result.Expenses, "settlements": result.Settlements, "members_created": result.MembersCreated, "duplicates": result.Duplicates, "skipped": result.Skipped, "possible_duplicates": result.PossibleDuplicates, "included_duplicates": counts.IncludedDuplicates}, nil))
	})
	if err != nil {
		details["reason"] = failureReason(err)
		if line > 0 {
			details["line"] = line
		}
		return fail(details, err)
	}
	return result, nil
}

// createImportMembers creates the temporary members the plan's records name
// and returns their ids by placeholder token.
func (s *Service) createImportMembers(tx context.Context, userID, groupID string, plan *importPlan) (map[string]string, error) {
	used := map[string]bool{}
	for _, row := range plan.rows {
		if row.expense != nil {
			used[row.expense.PaidBy] = true
			for _, split := range row.expense.Splits {
				used[split.UserID] = true
			}
		}
		if row.settlement != nil {
			used[row.settlement.FromUserID], used[row.settlement.ToUserID] = true, true
		}
	}
	created := map[string]string{}
	for _, member := range plan.members {
		token := importTokenPrefix + nameKey(member.Name)
		if member.Action != ImportMemberCreate || !used[token] {
			continue
		}
		membership, err := s.createTempMember(tx, userID, groupID, member.Name)
		if err != nil {
			return nil, err
		}
		created[token] = membership.UserID
	}
	return created, nil
}

func (s *Service) writeImportRow(tx context.Context, userID, groupID string, row plannedRow, created map[string]string) error {
	member := func(id string) string {
		if real, ok := created[id]; ok {
			return real
		}
		return id
	}
	record := domain.ImportRecord{GroupID: groupID, Fingerprint: row.fingerprint}
	switch {
	case row.expense != nil:
		value := *row.expense
		value.PaidBy = member(value.PaidBy)
		value.Splits = make([]*domain.ExpenseSplit, len(row.expense.Splits))
		for i, split := range row.expense.Splits {
			copied := *split
			copied.UserID = member(copied.UserID)
			value.Splits[i] = &copied
		}
		if err := s.persistExpense(tx, userID, &value); err != nil {
			return err
		}
		record.Kind, record.RecordID = importKindExpense, value.ID
	case row.settlement != nil:
		value := *row.settlement
		value.FromUserID, value.ToUserID = member(value.FromUserID), member(value.ToUserID)
		if err := s.persistSettlement(tx, userID, &value); err != nil {
			return err
		}
		record.Kind, record.RecordID = importKindSettlement, value.ID
	default:
		return nil
	}
	// The fingerprint is unique per group, so this fails when another commit of
	// the same row won the race.
	if err := s.Stores.ImportRecords.Create(tx, &record); err != nil {
		return fmt.Errorf("%w: %w", domain.ErrConflict, err)
	}
	return nil
}
