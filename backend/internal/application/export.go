package application

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"subflow/internal/domain"
	"subflow/internal/ports"
)

const exportPageSize = 100

// Positions of the export's columns. The CSV import finds them by header text.
const (
	exportColumnType = iota
	exportColumnDate
	exportColumnName
	exportColumnAmount
	exportColumnCurrency
	exportColumnCategory
	exportColumnParty
	exportColumnStatus
	exportColumnSplit
	exportColumnNotes
	exportColumnRate
	exportColumnRateBase
)

// settlementArrow joins the two parties of a settlement in the party column.
const settlementArrow = " → "

// ExportLedger builds a single CSV combining every expense, subscription and
// settlement the caller can see, either for their personal ledger
// (groupID=="") or for a group's shared ledger. There is no date-range
// filter: the existing list queries have none, and the user asked for full
// history. locale selects which language the written content (headers,
// labels, category names) is translated into; anything other than "en"
// falls back to zh-TW, mirroring the frontend's own default.
func (s *Service) ExportLedger(ctx context.Context, userID, groupID, locale string) ([]byte, string, error) {
	msgs := exportMessagesFor(locale)
	loc := s.exportLocation(ctx, userID, groupID)

	names := map[string]string{}
	lookupName := func(id string) string {
		if id == "" {
			return ""
		}
		if name, ok := names[id]; ok {
			return name
		}
		name := id
		if user, err := s.Stores.Users.Get(ctx, id); err == nil {
			name = user.Name
		}
		names[id] = name
		return name
	}
	categories := map[string]*domain.Category{}
	lookupCategory := func(id string) *domain.Category {
		if id == "" {
			return nil
		}
		if v, ok := categories[id]; ok {
			return v
		}
		v, _ := s.Stores.Categories.Get(ctx, id)
		categories[id] = v
		return v
	}

	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF") // UTF-8 BOM so Excel opens CJK text correctly.
	w := csv.NewWriter(&buf)
	tzNote := fmt.Sprintf(msgs.tzNotePersonal, loc.String())
	if groupID != "" {
		tzNote = fmt.Sprintf(msgs.tzNoteGroup, loc.String())
	}
	// Padded to the same column count as every other row: csv.Reader (and
	// some spreadsheet tools) treat a short first record as fixing the
	// field count for the whole file, which would otherwise misparse every
	// subsequent 10-column row as "too many fields".
	noteRow := make([]string, len(msgs.headers))
	noteRow[0] = tzNote
	_ = w.Write(noteRow)
	_ = w.Write(msgs.headers)

	if groupID == "" {
		expenses, err := listAllPersonalExpenses(ctx, s, userID)
		if err != nil {
			return nil, "", err
		}
		for _, v := range expenses {
			_ = w.Write(expenseRow(v, loc, lookupName, msgs))
		}
		incomes, err := listAllPersonalIncomes(ctx, s, userID)
		if err != nil {
			return nil, "", err
		}
		for _, v := range incomes {
			_ = w.Write(incomeRow(v, loc, lookupName, lookupCategory, msgs))
		}
		subs, err := listAllPersonalSubscriptions(ctx, s, userID)
		if err != nil {
			return nil, "", err
		}
		for _, v := range subs {
			for _, row := range subscriptionRows(v, loc, lookupName, lookupCategory, msgs) {
				_ = w.Write(row)
			}
		}
	} else {
		if err := s.groupPermission(ctx, userID, groupID, "group.view"); err != nil {
			return nil, "", err
		}
		expenses, err := listAllExpenses(ctx, s, userID, groupID)
		if err != nil {
			return nil, "", err
		}
		for _, v := range expenses {
			_ = w.Write(expenseRow(v, loc, lookupName, msgs))
		}
		incomes, err := listAllGroupIncomes(ctx, s, userID, groupID)
		if err != nil {
			return nil, "", err
		}
		for _, v := range incomes {
			_ = w.Write(incomeRow(v, loc, lookupName, lookupCategory, msgs))
		}
		subs, err := listAllSubscriptions(ctx, s, userID, groupID)
		if err != nil {
			return nil, "", err
		}
		for _, v := range subs {
			for _, row := range subscriptionRows(v, loc, lookupName, lookupCategory, msgs) {
				_ = w.Write(row)
			}
		}
		settlements, err := listAllSettlements(ctx, s, userID, groupID)
		if err != nil {
			return nil, "", err
		}
		for _, v := range settlements {
			_ = w.Write(settlementRow(v, loc, lookupName, msgs))
		}
	}

	w.Flush()
	if err := w.Error(); err != nil {
		return nil, "", err
	}

	return buf.Bytes(), s.exportFilename(ctx, userID, groupID), nil
}

// ExportLedgerSources combines the private ledger and explicitly selected
// groups into one CSV. Each group is independently authorized by ExportLedger.
func (s *Service) ExportLedgerSources(ctx context.Context, userID string, includePersonal bool, groupIDs []string, includeForecast bool, locale string) (data []byte, filename string, resultErr error) {
	defer func() {
		outcome, reason := "success", ""
		if resultErr != nil {
			outcome, reason = "failure", "export_failed"
		}
		auditErr := s.audit(ctx, userID, "", "ledger.exported", "ledger_export", "", outcome, encodeAuditSummary(map[string]any{"include_personal": includePersonal, "group_count": len(groupIDs), "include_forecast": includeForecast, "reason": reason}, nil))
		if auditErr != nil {
			data = nil
			filename = ""
			resultErr = errors.Join(domain.ErrAuditUnavailable, auditErr, resultErr)
		}
	}()
	if !includePersonal && len(groupIDs) == 0 {
		return nil, "", domain.ErrInvalid
	}
	seen := map[string]bool{}
	for _, id := range groupIDs {
		if strings.TrimSpace(id) == "" || seen[id] {
			return nil, "", domain.ErrInvalid
		}
		seen[id] = true
	}
	if len(groupIDs) > 100 {
		return nil, "", domain.ErrInvalid
	}
	type sourceFile struct {
		data      []byte
		source    string
		forecasts [][]string
	}
	items := make([]sourceFile, 0, len(groupIDs)+1)
	msgs := exportMessagesFor(locale)
	if includePersonal {
		data, _, err := s.ExportLedger(ctx, userID, "", locale)
		if err != nil {
			return nil, "", err
		}
		var forecasts [][]string
		if includeForecast {
			forecasts, err = s.exportIncomeForecastRows(ctx, userID, "", locale)
			if err != nil {
				return nil, "", err
			}
		}
		items = append(items, sourceFile{data, msgs.sourcePersonal, forecasts})
	}
	for _, id := range groupIDs {
		group, err := s.Stores.Groups.Get(ctx, id)
		if err != nil {
			return nil, "", err
		}
		data, _, err := s.ExportLedger(ctx, userID, id, locale)
		if err != nil {
			return nil, "", err
		}
		var forecasts [][]string
		if includeForecast {
			forecasts, err = s.exportIncomeForecastRows(ctx, userID, id, locale)
			if err != nil {
				return nil, "", err
			}
		}
		items = append(items, sourceFile{data, group.Name, forecasts})
	}
	var output bytes.Buffer
	output.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(&output)
	for index, item := range items {
		rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(item.data, []byte("\xEF\xBB\xBF")))).ReadAll()
		if err != nil {
			return nil, "", err
		}
		if len(rows) < 2 {
			return nil, "", domain.ErrInvalid
		}
		if index == 0 {
			rows[0] = append(rows[0], "")
			rows[1] = append(rows[1], msgs.sourceHeader)
			_ = w.Write(rows[0])
			_ = w.Write(rows[1])
		}
		for _, row := range rows[2:] {
			row = append(row, guardFormulaCell(item.source))
			if err := w.Write(row); err != nil {
				return nil, "", err
			}
		}
		for _, row := range item.forecasts {
			row = append(row, guardFormulaCell(item.source))
			if err := w.Write(row); err != nil {
				return nil, "", err
			}
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, "", err
	}
	return output.Bytes(), s.exportFilename(ctx, userID, ""), nil
}

func (s *Service) exportIncomeForecastRows(ctx context.Context, userID, groupID, locale string) ([][]string, error) {
	if groupID != "" {
		if err := s.groupPermission(ctx, userID, groupID, "ledger.incomes.read"); err != nil {
			return nil, err
		}
	}
	ownerID := userID
	if groupID != "" {
		ownerID = ""
	}
	msgs := exportMessagesFor(locale)
	loc := s.exportLocation(ctx, userID, groupID)
	names := map[string]string{}
	lookupName := func(id string) string {
		if id == "" {
			return ""
		}
		if name, ok := names[id]; ok {
			return name
		}
		name := id
		if user, err := s.Stores.Users.Get(ctx, id); err == nil {
			name = user.Name
		}
		names[id] = name
		return name
	}
	categoryNames := map[string]*domain.Category{}
	lookupCategory := func(id string) *domain.Category {
		if id == "" {
			return nil
		}
		if category, ok := categoryNames[id]; ok {
			return category
		}
		category, _ := s.Stores.Categories.Get(ctx, id)
		categoryNames[id] = category
		return category
	}
	rows := make([][]string, 0)
	for pageNumber := 1; ; pageNumber++ {
		page, err := s.Stores.RecurringIncomes.List(ctx, ownerID, groupID, ports.PageRequest{Page: pageNumber, PerPage: exportPageSize, Sort: "next_on"})
		if err != nil {
			return nil, err
		}
		for _, series := range page.Items {
			periods := make([]domain.IncomeOccurrence, 0)
			for occurrencePage := 1; ; occurrencePage++ {
				occurrencePageResult, listErr := s.Stores.RecurringIncomes.ListOccurrences(ctx, series.ID, ports.PageRequest{Page: occurrencePage, PerPage: exportPageSize, Sort: "scheduled_on"})
				if listErr != nil {
					return nil, listErr
				}
				periods = append(periods, occurrencePageResult.Items...)
				if occurrencePageResult.TotalPages == 0 || occurrencePage >= occurrencePageResult.TotalPages {
					break
				}
			}
			knownDates := make(map[string]bool, len(periods))
			for _, period := range periods {
				knownDates[period.ScheduledOn.UTC().Format(time.RFC3339Nano)] = true
				if period.Status != "pending" && period.Status != "failed" {
					continue
				}
				income := period.Template
				rows = append(rows, forecastIncomeRow(income, period.ScheduledOn, msgs.statusPending, loc, lookupName, lookupCategory, msgs))
			}
			if series.Status == "active" && !knownDates[series.NextOn.UTC().Format(time.RFC3339Nano)] {
				rows = append(rows, forecastIncomeRow(series.Template, series.NextOn, msgs.statusForecast, loc, lookupName, lookupCategory, msgs))
			}
		}
		if page.TotalPages == 0 || pageNumber >= page.TotalPages {
			break
		}
	}
	return rows, nil
}

func forecastIncomeRow(v domain.Income, scheduledOn time.Time, status string, loc *time.Location, lookupName func(string) string, lookupCategory func(string) *domain.Category, msgs exportMessages) []string {
	return []string{msgs.typeForecastIncome, formatDate(scheduledOn, loc), guardFormulaCell(v.Title), formatAmount(v.AmountMinor, v.Currency), string(v.Currency), guardFormulaCell(msgs.categoryLabel(lookupCategory(v.CategoryID), v.Category)), guardFormulaCell(lookupName(v.EarnedBy)), status, guardFormulaCell(splitDetail(v.Splits, v.Currency, lookupName)), guardFormulaCell(v.Notes), "", ""}
}

// exportLocation resolves which timezone dates should be shown in: the
// group's accounting timezone first (matching how the app already computes
// billing/month boundaries in group time), falling back to the viewer's own
// timezone, and finally UTC if neither is set or valid. This is the
// timezone the CSV *content* uses, and is called out in a note row so it
// isn't ambiguous once the file leaves the app.
func (s *Service) exportLocation(ctx context.Context, userID, groupID string) *time.Location {
	if groupID != "" {
		if group, err := s.Stores.Groups.Get(ctx, groupID); err == nil {
			if loc, locErr := time.LoadLocation(group.Timezone); locErr == nil {
				return loc
			}
		}
	}
	if user, err := s.Stores.Users.Get(ctx, userID); err == nil {
		if loc, locErr := time.LoadLocation(user.Timezone); locErr == nil {
			return loc
		}
	}
	return time.UTC
}

// exportFilename always stamps the export in the *exporting user's own*
// timezone, independent of exportLocation's content timezone (which for a
// group export is the group's accounting timezone): the filename records
// when the viewer personally triggered the download, not when the group's
// books are dated.
func (s *Service) exportFilename(ctx context.Context, userID, groupID string) string {
	site := "SubFlow"
	if settings, err := s.Stores.Settings.Get(ctx); err == nil {
		if sanitized := sanitizeFilenamePart(settings.SiteName); sanitized != "" {
			site = sanitized
		}
	}
	scope, id := "personal", userID
	if groupID != "" {
		scope, id = "group", groupID
	}
	userLoc := time.UTC
	if user, err := s.Stores.Users.Get(ctx, userID); err == nil {
		if l, locErr := time.LoadLocation(user.Timezone); locErr == nil {
			userLoc = l
		}
	}
	stamp := s.Now().In(userLoc).Format("20060102-150405-0700")
	return fmt.Sprintf("%s-ledger-%s-%s-%s.csv", site, scope, id, stamp)
}

// sanitizeFilenamePart keeps a filename segment portable across OSes and
// browsers by dropping everything but ASCII letters/digits and collapsing
// any run of other characters (spaces, CJK, punctuation) into a single
// hyphen. A site name that sanitizes to nothing (e.g. a purely CJK name)
// falls back to the default "SubFlow" in the caller.
func sanitizeFilenamePart(v string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.TrimSpace(v) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash && b.Len() > 0 {
				b.WriteRune('-')
				lastDash = true
			}
		}
	}
	return strings.TrimRight(b.String(), "-")
}

func listAllPersonalExpenses(ctx context.Context, s *Service, userID string) ([]domain.Expense, error) {
	var all []domain.Expense
	for page := 1; ; page++ {
		result, err := s.ListPersonalExpenses(ctx, userID, ports.PageRequest{Page: page, PerPage: exportPageSize, Sort: "-incurred_on"})
		if err != nil {
			return nil, err
		}
		all = append(all, result.Items...)
		if page >= result.TotalPages || len(result.Items) == 0 {
			return all, nil
		}
	}
}

func listAllExpenses(ctx context.Context, s *Service, userID, groupID string) ([]domain.Expense, error) {
	var all []domain.Expense
	for page := 1; ; page++ {
		result, err := s.ListExpenses(ctx, userID, groupID, ports.PageRequest{Page: page, PerPage: exportPageSize, Sort: "-incurred_on"})
		if err != nil {
			return nil, err
		}
		all = append(all, result.Items...)
		if page >= result.TotalPages || len(result.Items) == 0 {
			return all, nil
		}
	}
}

func listAllPersonalSubscriptions(ctx context.Context, s *Service, userID string) ([]domain.Subscription, error) {
	var all []domain.Subscription
	for page := 1; ; page++ {
		result, err := s.ListPersonalSubscriptions(ctx, userID, ports.PageRequest{Page: page, PerPage: exportPageSize, Sort: "-created"})
		if err != nil {
			return nil, err
		}
		all = append(all, result.Items...)
		if page >= result.TotalPages || len(result.Items) == 0 {
			return all, nil
		}
	}
}

func listAllSubscriptions(ctx context.Context, s *Service, userID, groupID string) ([]domain.Subscription, error) {
	var all []domain.Subscription
	for page := 1; ; page++ {
		result, err := s.ListSubscriptions(ctx, userID, groupID, ports.PageRequest{Page: page, PerPage: exportPageSize, Sort: "-created"})
		if err != nil {
			return nil, err
		}
		all = append(all, result.Items...)
		if page >= result.TotalPages || len(result.Items) == 0 {
			return all, nil
		}
	}
}

func listAllGroups(ctx context.Context, s *Service, userID string) ([]domain.Group, error) {
	var all []domain.Group
	for page := 1; ; page++ {
		result, err := s.ListGroups(ctx, userID, ports.PageRequest{Page: page, PerPage: exportPageSize})
		if err != nil {
			return nil, err
		}
		all = append(all, result.Items...)
		if page >= result.TotalPages || len(result.Items) == 0 {
			return all, nil
		}
	}
}

func listAllSettlements(ctx context.Context, s *Service, userID, groupID string) ([]domain.Settlement, error) {
	var all []domain.Settlement
	for page := 1; ; page++ {
		result, err := s.ListSettlements(ctx, userID, groupID, ports.SettlementQuery{PageRequest: ports.PageRequest{Page: page, PerPage: exportPageSize, Sort: "-settled_on"}})
		if err != nil {
			return nil, err
		}
		for _, item := range result.Items {
			if domain.SettlementIsEffective(item) {
				all = append(all, item)
			}
		}
		if page >= result.TotalPages || len(result.Items) == 0 {
			return all, nil
		}
	}
}

// formatAmount renders minor units with the number of decimals the currency
// actually has: yen have none, Kuwaiti dinars three.
func formatAmount(minor int64, currency domain.Currency) string {
	digits, err := domain.CurrencyDigits(currency)
	if err != nil {
		digits = 2
	}
	return new(big.Rat).SetFrac(big.NewInt(minor), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)).FloatString(digits)
}
func formatDate(t time.Time, loc *time.Location) string {
	if t.IsZero() {
		return ""
	}
	return t.In(loc).Format("2006-01-02")
}

func expenseRow(v domain.Expense, loc *time.Location, lookupName func(string) string, msgs exportMessages) []string {
	rate, rateBase := "", ""
	if v.BaseCurrency != "" && v.BaseCurrency != v.Currency {
		rate, rateBase = v.ExchangeRate, string(v.BaseCurrency)
	}
	return []string{msgs.typeExpense, formatDate(v.IncurredOn, loc), guardFormulaCell(v.Title), formatAmount(v.AmountMinor, v.Currency), string(v.Currency), guardFormulaCell(msgs.categoryLabel(v.CategoryInfo, v.Category)), guardFormulaCell(lookupName(v.PaidBy)), "", guardFormulaCell(splitDetail(v.Splits, v.Currency, lookupName)), guardFormulaCell(v.Notes), rate, rateBase}
}

func incomeRow(v domain.Income, loc *time.Location, lookupName func(string) string, lookupCategory func(string) *domain.Category, msgs exportMessages) []string {
	return []string{msgs.typeIncome, formatDate(v.ReceivedOn, loc), guardFormulaCell(v.Title), formatAmount(v.AmountMinor, v.Currency), string(v.Currency), guardFormulaCell(msgs.categoryLabel(lookupCategory(v.CategoryID), v.Category)), guardFormulaCell(lookupName(v.EarnedBy)), msgs.statusReceived, guardFormulaCell(splitDetail(v.Splits, v.Currency, lookupName)), guardFormulaCell(v.Notes), "", ""}
}

// splitDetail renders every participant's share as "姓名:金額" pairs so the
// export fully reflects how an expense was divided, not just its total.
func splitDetail[T domain.Split](splits []T, currency domain.Currency, lookupName func(string) string) string {
	if len(splits) == 0 {
		return ""
	}
	parts := make([]string, 0, len(splits))
	for _, split := range splits {
		base := split.GetBaseSplit()
		parts = append(parts, fmt.Sprintf("%s:%s", lookupName(base.UserID), formatAmount(base.AmountMinor, currency)))
	}
	return strings.Join(parts, "; ")
}

// subscriptionRows returns one row per billing period that isn't already
// represented by an expense row. A "posted" occurrence always has a matching
// Expense (created by postSubscriptionOccurrence), so including it here too
// would double the amount in the exported ledger; a "failed" occurrence never
// gets an Expense, so it's the only period-level detail worth surfacing. A
// synthetic placeholder row (using the subscription's own current settings)
// is only added when the subscription has *never* billed at all — i.e.
// v.Occurrences is empty. If occurrences exist but every one of them is
// "posted" (the normal steady state once a subscription is caught up, and
// always true right after a historical backfill), every period already has
// its own expense row, and adding this placeholder would double-count the
// first period under a second "訂閱" row dated on StartsOn.
func subscriptionRows(v domain.Subscription, loc *time.Location, lookupName func(string) string, lookupCategory func(string) *domain.Category, msgs exportMessages) [][]string {
	revisionByID := make(map[string]domain.SubscriptionRevision, len(v.Revisions))
	for _, revision := range v.Revisions {
		revisionByID[revision.ID] = revision
	}

	var rows [][]string
	for _, occurrence := range v.Occurrences {
		if occurrence.Status == "posted" {
			continue
		}
		name, amount, currency, paidBy := v.Name, v.AmountMinor, v.Currency, v.PaidBy
		categoryInfo, categoryLegacy := v.CategoryInfo, v.Category
		if revision, ok := revisionByID[occurrence.RevisionID]; ok {
			name, amount, currency, paidBy = revision.Name, revision.AmountMinor, revision.Currency, revision.PaidBy
			categoryInfo, categoryLegacy = lookupCategory(revision.CategoryID), revision.Category
		}
		rows = append(rows, []string{msgs.typeSubscription, formatDate(occurrence.BillingAt, loc), guardFormulaCell(name), formatAmount(amount, currency), string(currency), guardFormulaCell(msgs.categoryLabel(categoryInfo, categoryLegacy)), guardFormulaCell(lookupName(paidBy)), msgs.occurrenceStatusLabel(occurrence.Status), "", guardFormulaCell(v.Notes), "", ""})
	}
	if len(v.Occurrences) == 0 {
		rows = append(rows, []string{msgs.typeSubscription, formatDate(v.StartsOn, loc), guardFormulaCell(v.Name), formatAmount(v.AmountMinor, v.Currency), string(v.Currency), guardFormulaCell(msgs.categoryLabel(v.CategoryInfo, v.Category)), guardFormulaCell(lookupName(v.PaidBy)), msgs.subscriptionStatusLabel(v.Status), "", guardFormulaCell(v.Notes), "", ""})
	}
	return rows
}

func settlementRow(v domain.Settlement, loc *time.Location, lookupName func(string) string, msgs exportMessages) []string {
	party := lookupName(v.FromUserID) + settlementArrow + lookupName(v.ToUserID)
	return []string{msgs.typeSettlement, formatDate(v.SettledOn, loc), "", formatAmount(v.AmountMinor, v.Currency), string(v.Currency), "", guardFormulaCell(party), "", "", guardFormulaCell(v.Notes), "", ""}
}

// exportMessages holds every piece of written text the export CSV needs,
// translated up front for the requested locale so row-building code never
// writes raw literals directly into the file.
type exportMessages struct {
	headers                                                                                  []string
	typeExpense, typeIncome, typeForecastIncome, typeSubscription, typeSettlement            string
	statusActive, statusPaused, statusCancelled, statusPending, statusFailed, statusReceived string
	statusForecast                                                                           string
	uncategorized                                                                            string
	category                                                                                 map[string]string
	tzNoteGroup, tzNotePersonal                                                              string
	sourceHeader                                                                             string
	sourcePersonal                                                                           string
}

func (m exportMessages) categoryLabel(info *domain.Category, legacy string) string {
	if info != nil {
		if info.SystemKey != "" {
			if label, ok := m.category[info.SystemKey]; ok {
				return label
			}
		}
		if info.CustomName != "" {
			return info.CustomName
		}
	}
	if legacy != "" {
		return legacy
	}
	return m.uncategorized
}

func (m exportMessages) subscriptionStatusLabel(status domain.SubscriptionStatus) string {
	switch status {
	case domain.SubscriptionActive:
		return m.statusActive
	case domain.SubscriptionPaused:
		return m.statusPaused
	case domain.SubscriptionCancelled:
		return m.statusCancelled
	default:
		return string(status)
	}
}

func (m exportMessages) occurrenceStatusLabel(status string) string {
	switch status {
	case "pending":
		return m.statusPending
	case "failed":
		return m.statusFailed
	default:
		return status
	}
}

// exportMessagesFor mirrors frontend/src/locales/{zh-TW,en}.ts and
// frontend/src/category.ts's systemKeys map so the export reads the same
// language as the rest of the app. domain.ResolveLocale falls back to zh-TW,
// matching the frontend's own locale fallback in i18n.ts.
func exportMessagesFor(locale string) exportMessages {
	if domain.ResolveLocale(locale) == domain.LocaleEN {
		return exportMessages{
			headers:            []string{"Type", "Date", "Name", "Amount", "Currency", "Category", "Payer / Receiver", "Status", "Split detail", "Notes", "Exchange rate", "Rate base currency"},
			typeExpense:        "Expense",
			typeIncome:         "Income",
			typeForecastIncome: "Forecast income",
			typeSubscription:   "Subscription",
			typeSettlement:     "Settlement",
			statusActive:       "Active",
			statusPaused:       "Paused",
			statusCancelled:    "Cancelled",
			statusPending:      "Not yet billed",
			statusFailed:       "Posting failed",
			statusReceived:     "Received",
			statusForecast:     "Expected",
			sourceHeader:       "Source",
			sourcePersonal:     "Personal",
			uncategorized:      "Uncategorized",
			category: map[string]string{
				"food_dining": "Food & dining", "transport": "Transport", "housing": "Housing", "utilities": "Utilities & bills",
				"shopping": "Shopping", "entertainment": "Entertainment", "health": "Health", "education": "Education",
				"travel": "Travel", "insurance": "Insurance", "software_digital": "Software & digital services",
				"memberships": "Memberships", "taxes_fees": "Taxes & fees", "gifts_donations": "Gifts & donations", "other": "Other",
			},
			tzNoteGroup:    "Export timezone: %s (the group's accounting time zone)",
			tzNotePersonal: "Export timezone: %s (your personal time zone)",
		}
	}
	return exportMessages{
		headers:            []string{"類型", "日期", "名稱", "金額", "幣別", "分類", "付款人/收款人", "狀態", "分帳明細", "備註", "匯率", "匯率基準幣別"},
		typeExpense:        "支出",
		typeIncome:         "收入",
		typeForecastIncome: "預計收入",
		typeSubscription:   "訂閱",
		typeSettlement:     "還款",
		statusActive:       "啟用",
		statusPaused:       "暫停",
		statusCancelled:    "已取消",
		statusPending:      "尚未入帳",
		statusFailed:       "入帳失敗",
		statusReceived:     "已收款",
		statusForecast:     "預計",
		sourceHeader:       "來源",
		sourcePersonal:     "個人",
		uncategorized:      "未分類",
		category: map[string]string{
			"food_dining": "餐飲", "transport": "交通", "housing": "住家", "utilities": "水電與帳單",
			"shopping": "購物", "entertainment": "娛樂", "health": "健康", "education": "教育",
			"travel": "旅行", "insurance": "保險", "software_digital": "軟體與數位服務",
			"memberships": "會員", "taxes_fees": "稅務與手續費", "gifts_donations": "禮物與捐款", "other": "其他",
		},
		tzNoteGroup:    "匯出時區：%s（群組記帳時區）",
		tzNotePersonal: "匯出時區：%s（你的個人時區）",
	}
}
