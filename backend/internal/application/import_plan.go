package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"subflow/internal/domain"
)

const (
	ImportStatusReady     = "ready"
	ImportStatusError     = "error"
	ImportStatusDuplicate = "duplicate"
	ImportStatusSkipped   = "skipped"
	// ImportStatusPossibleDuplicate marks a row that resembles an existing
	// record. It is left out unless the user includes it.
	ImportStatusPossibleDuplicate = "possible_duplicate"

	maxImportTitle = 160
	maxImportNotes = 4000
)

// ImportOptions are the user's choices for reading one file.
type ImportOptions struct {
	Preset           string            `json:"preset,omitempty"`
	Mapping          map[string]string `json:"mapping,omitempty"`    // field to column header
	Members          map[string]string `json:"members,omitempty"`    // file name to user id or "new"
	Categories       map[string]string `json:"categories,omitempty"` // file name to category id or ""
	DefaultCurrency  domain.Currency   `json:"defaultCurrency,omitempty"`
	DefaultSplitMode domain.SplitMode  `json:"defaultSplitMode,omitempty"`
	// IncludeRows are the lines of possible duplicates to import anyway.
	IncludeRows []int `json:"includeRows,omitempty"`
	// FileHash is the hash the preview returned; a commit must echo it.
	FileHash string `json:"fileHash,omitempty"`
}

// ImportRowPreview is what one file row would do.
type ImportRowPreview struct {
	Line         int      `json:"line"`
	Kind         string   `json:"kind,omitempty"`
	Status       string   `json:"status"`
	Date         string   `json:"date"`
	Title        string   `json:"title"`
	Amount       string   `json:"amount"`
	Currency     string   `json:"currency"`
	Payer        string   `json:"payer"`
	Receiver     string   `json:"receiver,omitempty"`
	Participants string   `json:"participants,omitempty"`
	Errors       []string `json:"errors,omitempty"`
	Warnings     []string `json:"warnings,omitempty"`
	// PossibleDuplicate stays set once the user has included the row.
	PossibleDuplicate bool `json:"possibleDuplicate,omitempty"`
}

type plannedRow struct {
	preview     ImportRowPreview
	fingerprint string
	expense     *domain.Expense
	settlement  *domain.Settlement
}

// importPlan is everything a commit would write, built without writing.
type importPlan struct {
	sheet      importSheet
	rows       []plannedRow
	members    []ImportMember
	categories []ImportCategory
	// stale are records of earlier imports whose ledger record was deleted.
	stale []string
}

type importPlanner struct {
	service    *Service
	userID     string
	group      domain.Group
	options    ImportOptions
	location   *time.Location
	permission map[string]bool
	members    *importMemberResolver
	categories *importCategoryResolver
	existing   map[string]domain.ImportRecord
	seen       map[string]int
	ledger     *importLedger
}

// importCandidate is a row after its own values have been read, before it is
// compared with the ledger and resolved against the group.
type importCandidate struct {
	row      importRow
	result   plannedRow
	date     time.Time
	amount   int64
	currency domain.Currency
	digits   int // decimals the row's amounts are written with
	decided  bool
}

func (s *Service) planImport(ctx context.Context, userID, groupID string, data []byte, options ImportOptions) (*importPlan, error) {
	planner, err := s.newImportPlanner(ctx, userID, groupID, options)
	if err != nil {
		return nil, err
	}
	records, err := readCSV(data)
	if err != nil {
		return nil, err
	}
	sheet, err := readImportSheet(records, options)
	if err != nil {
		return nil, err
	}
	plan := &importPlan{sheet: sheet, rows: make([]plannedRow, 0, len(sheet.rows))}
	// Rows already imported claim their records first, so that no other row is
	// reported as resembling them.
	candidates := make([]importCandidate, len(sheet.rows))
	for i, row := range sheet.rows {
		if candidates[i], err = planner.read(ctx, row, plan); err != nil {
			return nil, err
		}
	}
	for _, candidate := range candidates {
		planned, err := planner.plan(ctx, candidate)
		if err != nil {
			return nil, err
		}
		plan.rows = append(plan.rows, planned)
	}
	plan.members, plan.categories = planner.members.list(), planner.categories.list()
	return plan, nil
}

// newImportPlanner also is the import's authorization: the caller must be a
// member who may create at least one kind of record it can import.
func (s *Service) newImportPlanner(ctx context.Context, userID, groupID string, options ImportOptions) (*importPlanner, error) {
	permissions, err := s.GroupPermissions(ctx, userID, groupID)
	if err != nil {
		return nil, err
	}
	p := &importPlanner{service: s, userID: userID, options: options, permission: map[string]bool{}, existing: map[string]domain.ImportRecord{}, seen: map[string]int{}}
	for _, value := range permissions {
		p.permission[value] = true
	}
	if !p.permission["group.view"] || !p.permission["ledger.expenses.write"] && !p.permission["ledger.settlements.create"] {
		return nil, domain.ErrForbidden
	}
	group, err := s.Stores.Groups.Get(ctx, groupID)
	if err != nil {
		return nil, err
	}
	p.group = *group
	if p.location, err = time.LoadLocation(group.Timezone); err != nil {
		p.location = time.UTC
	}
	ids, err := s.memberIDs(ctx, groupID)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(ids))
	for _, id := range ids {
		user, err := s.Stores.Users.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		names[id] = user.Name
	}
	p.members = newImportMemberResolver(names, options.Members, p.permission["group.members.manage"])
	if p.categories, err = s.newImportCategoryResolver(ctx, userID, groupID, options.Categories); err != nil {
		return nil, err
	}
	imported, err := s.Stores.ImportRecords.List(ctx, groupID)
	if err != nil {
		return nil, err
	}
	for _, record := range imported {
		p.existing[record.Fingerprint] = record
	}
	if p.ledger, err = s.loadImportLedger(ctx, p.group, p.location); err != nil {
		return nil, err
	}
	return p, nil
}

func (c importCandidate) fail(codes ...string) (plannedRow, error) {
	c.result.preview.Status, c.result.preview.Errors = ImportStatusError, codes
	c.result.expense, c.result.settlement = nil, nil
	return c.result, nil
}

// read parses a row's own values and recognises rows imported before. Only
// infrastructure failures are returned as errors.
func (p *importPlanner) read(ctx context.Context, row importRow, plan *importPlan) (importCandidate, error) {
	result := plannedRow{preview: ImportRowPreview{Line: row.line, Kind: row.kind, Status: ImportStatusReady, Date: row.date, Title: row.title, Amount: row.amount, Currency: strings.ToUpper(row.currency), Payer: row.payer, Receiver: row.receiver, Participants: row.participants}}
	candidate := importCandidate{row: row}
	decided := func() (importCandidate, error) {
		candidate.result, candidate.decided = result, true
		return candidate, nil
	}
	if row.skipped != "" {
		result.preview.Status, result.preview.Warnings = ImportStatusSkipped, []string{row.skipped}
		return decided()
	}

	currency := domain.Currency(strings.ToUpper(row.currency))
	if currency == "" {
		currency = p.options.DefaultCurrency
	}
	if currency == "" || row.kind == importKindSettlement && row.currency == "" {
		currency = p.group.Currency
	}
	result.preview.Currency = string(currency)
	date, dateOK := parseImportDate(row.date, p.location)
	digits, currencyErr := domain.CurrencyDigits(currency)
	textDigits, scaleWarning, scaleProblem := amountDigits(row, digits)
	amount, amountOK := parseDecimal(row.amount, textDigits)
	var problems []string
	if !dateOK {
		problems = append(problems, "invalid_date")
	}
	if currencyErr != nil {
		problems = append(problems, "invalid_currency")
	} else if scaleProblem != "" {
		problems = append(problems, scaleProblem)
	} else if !amountOK || amount <= 0 {
		problems = append(problems, "invalid_amount")
	}
	if utf8.RuneCountInString(row.notes) > maxImportNotes {
		problems = append(problems, "notes_too_long")
	}
	if len(problems) > 0 {
		result.preview.Status, result.preview.Errors = ImportStatusError, problems
		return decided()
	}
	// Show what will be stored, not what the cell said.
	result.preview.Amount = formatAmount(amount, currency)
	if scaleWarning != "" {
		result.preview.Warnings = []string{scaleWarning}
	}

	result.fingerprint = p.fingerprint(row)
	if record, ok := p.existing[result.fingerprint]; ok {
		live, err := p.service.importedRecordExists(ctx, record)
		if err != nil {
			return candidate, err
		}
		if live {
			result.preview.Status = ImportStatusDuplicate
			p.ledger.claim(record.RecordID)
			return decided()
		}
		plan.stale = append(plan.stale, record.ID)
	}
	candidate.result, candidate.date, candidate.amount, candidate.currency, candidate.digits = result, date, amount, currency, textDigits
	return candidate, nil
}

// plan turns a row into a preview and, when it is to be imported, the record
// to write.
func (p *importPlanner) plan(ctx context.Context, c importCandidate) (plannedRow, error) {
	if c.decided {
		return c.result, nil
	}
	if p.resemblesExisting(c) {
		c.result.preview.PossibleDuplicate = true
		c.result.preview.Warnings = append(c.result.preview.Warnings, "possible_duplicate")
		if !slices.Contains(p.options.IncludeRows, c.row.line) {
			c.result.preview.Status = ImportStatusPossibleDuplicate
			return c.result, nil
		}
	}
	if c.row.kind == importKindSettlement {
		settlement, problem := p.settlement(c.row, c.date, c.amount, c.currency)
		if problem != "" {
			return c.fail(problem)
		}
		c.result.settlement = settlement
		return c.result, nil
	}
	expense, warnings, problem, err := p.expense(ctx, c.row, c.date, c.amount, c.currency, c.digits)
	if err != nil {
		return c.result, err
	}
	c.result.preview.Warnings = append(c.result.preview.Warnings, warnings...)
	if problem != "" {
		return c.fail(problem)
	}
	c.result.expense = expense
	return c.result, nil
}

func (p *importPlanner) resemblesExisting(c importCandidate) bool {
	party := func(name string) ledgerParty { return ledgerParty{id: p.members.peek(name), name: name} }
	key := ledgerKey{kind: c.row.kind, date: c.date.In(p.location).Format(time.DateOnly), amount: c.amount, currency: c.currency}
	if c.row.kind == importKindSettlement {
		return p.ledger.take(key, party(c.row.payer), party(c.row.receiver))
	}
	key.title = ledgerText(c.row.title)
	// A row without a payer is paid by the importer, as planned below.
	if c.row.payer == "" {
		return p.ledger.take(key, ledgerParty{id: p.userID})
	}
	return p.ledger.take(key, party(c.row.payer))
}

// fingerprint identifies a row by the text of its cells, so choosing another
// member, category, default split mode or default currency does not make it
// look new. Identical rows in one file are told apart by their order.
func (p *importPlanner) fingerprint(row importRow) string {
	base := strings.Join([]string{row.kind, row.date, row.title, row.amount, row.currency, row.payer, row.receiver, row.splitModeCell, row.participants, row.notes}, "\x1f")
	p.seen[base]++
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\x1f%d", base, p.seen[base]))
	return hex.EncodeToString(sum[:])
}

func (s *Service) importedRecordExists(ctx context.Context, record domain.ImportRecord) (bool, error) {
	var err error
	live := true
	if record.Kind == importKindSettlement {
		var settlement *domain.Settlement
		if settlement, err = s.Stores.Settlements.Get(ctx, record.RecordID); err == nil {
			live = settlementCounts(*settlement)
		}
	} else {
		_, err = s.Stores.Expenses.Get(ctx, record.RecordID)
	}
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	return err == nil && live, err
}

// settlementCounts reports whether a settlement still stands for a repayment:
// one awaiting approval does, a rejected, voided or withdrawn one does not.
func settlementCounts(value domain.Settlement) bool {
	return domain.SettlementIsEffective(value) || value.Status == "pending"
}

func (p *importPlanner) settlement(row importRow, date time.Time, amount int64, currency domain.Currency) (*domain.Settlement, string) {
	// Reading is required too: duplicate detection reveals what the ledger holds.
	if !p.permission["ledger.settlements.create"] || !p.permission["ledger.settlements.read"] {
		return nil, "forbidden"
	}
	if currency != p.group.Currency {
		return nil, "settlement_currency_mismatch"
	}
	if row.payer == "" || row.receiver == "" {
		return nil, "missing_party"
	}
	from, problem := p.members.resolve(row.payer)
	if problem != "" {
		return nil, problem
	}
	to, problem := p.members.resolve(row.receiver)
	if problem != "" {
		return nil, problem
	}
	if from == to {
		return nil, "same_party"
	}
	if from != p.userID && !p.permission["ledger.settlements.manage"] {
		return nil, "forbidden"
	}
	value := domain.Settlement{GroupID: p.group.ID, FromUserID: from, ToUserID: to, AmountMinor: amount, SettledOn: date, Notes: row.notes}
	applySettlementDefaults(&value, p.group, p.userID)
	return &value, ""
}

func (p *importPlanner) expense(ctx context.Context, row importRow, date time.Time, amount int64, currency domain.Currency, digits int) (*domain.Expense, []string, string, error) {
	var warnings []string
	problem := func(code string) (*domain.Expense, []string, string, error) { return nil, warnings, code, nil }
	switch {
	case !p.permission["ledger.expenses.write"] || !p.permission["ledger.expenses.read"]:
		return problem("forbidden")
	case row.title == "":
		return problem("missing_title")
	case utf8.RuneCountInString(row.title) > maxImportTitle:
		return problem("title_too_long")
	case row.splitMode == "invalid":
		return problem("invalid_split_mode")
	}
	payer := p.userID
	if row.payer != "" {
		var code string
		if payer, code = p.members.resolve(row.payer); code != "" {
			return problem(code)
		}
	}
	mode := row.splitMode
	parts, ok := parseParticipants(row.participants, mode)
	if !ok {
		return problem("invalid_split")
	}
	splits := make([]*domain.ExpenseSplit, 0, len(parts))
	for _, part := range parts {
		id, code := p.members.resolve(part.name)
		if code != "" {
			return problem(code)
		}
		if slices.ContainsFunc(splits, func(s *domain.ExpenseSplit) bool { return s.UserID == id }) {
			return problem("duplicate_participant")
		}
		split := &domain.ExpenseSplit{BaseSplit: domain.BaseSplit{UserID: id}}
		if !splitFigure(split, mode, part.value, digits) {
			return problem("invalid_split")
		}
		splits = append(splits, split)
	}
	if len(splits) == 0 {
		mode, splits = domain.SplitAmount, []*domain.ExpenseSplit{{BaseSplit: domain.BaseSplit{UserID: payer, AmountMinor: amount}}}
	}
	if code := splitTotalProblem(mode, amount, splits); code != "" {
		return problem(code)
	}
	splits, err := domain.CanonicalSplits(amount, payer, mode, splits, p.members.allowed())
	if err != nil {
		return problem("invalid_split")
	}
	category, warning, code := p.categories.resolve(row.category)
	if code != "" {
		return problem(code)
	}
	if warning != "" {
		warnings = append(warnings, warning)
	}
	value := domain.Expense{GroupID: p.group.ID, Title: row.title, CategoryID: category, AmountMinor: amount, Currency: currency, BaseCurrency: p.group.Currency, RateMode: domain.RateAutomatic, PaidBy: payer, IncurredOn: date, Notes: row.notes, SplitMode: mode, Splits: splits}
	if currency != p.group.Currency && row.rate != "" {
		// An exported rate only applies to the currency it converted into.
		if row.rateBase == "" || domain.Currency(row.rateBase) == p.group.Currency {
			if _, err := domain.ParseRate(row.rate); err != nil {
				return problem("invalid_exchange_rate")
			}
			value.RateMode, value.ExchangeRate = domain.RateManual, row.rate
		} else {
			warnings = append(warnings, "exchange_rate_recalculated")
		}
	}
	if err := p.service.priceExpense(ctx, p.userID, &value); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, warnings, "", err
		}
		if currency != p.group.Currency && value.RateMode == domain.RateAutomatic {
			return problem("rate_unavailable")
		}
		return problem("invalid_row")
	}
	return &value, warnings, "", nil
}

// splitTotalProblem gives a clearer code than the allocation's plain failure.
func splitTotalProblem(mode domain.SplitMode, amount int64, splits []*domain.ExpenseSplit) string {
	var sum int64
	for _, split := range splits {
		switch mode {
		case domain.SplitAmount:
			sum += split.AmountMinor
		case domain.SplitPercentage:
			sum += int64(split.PercentageBasisPoints)
		}
	}
	if mode == domain.SplitAmount && sum != amount || mode == domain.SplitPercentage && sum != 10_000 {
		return "split_total_mismatch"
	}
	return ""
}
