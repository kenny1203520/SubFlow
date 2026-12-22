package application_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"subflow/internal/application"
	"subflow/internal/domain"
	"subflow/internal/ports"
)

const (
	payerName = "shares-payer@example.com"
	otherName = "shares-other@example.com"
)

var genericMapping = map[string]string{"date": "When", "title": "What", "amount": "Cost", "currency": "Cur", "payer": "Who", "participants": "Split", "splitMode": "Mode", "category": "Cat", "notes": "Memo", "exchangeRate": "Rate"}

const genericHeader = "When,What,Cost,Cur,Who,Split,Mode,Cat,Memo,Rate\n"

func genericOptions() application.ImportOptions {
	return application.ImportOptions{Preset: application.ImportPresetGeneric, Mapping: genericMapping}
}

func (f sharesFixture) preview(t *testing.T, data string, options application.ImportOptions) *application.ImportPreview {
	t.Helper()
	preview, err := f.service.PreviewImport(context.Background(), f.payer, f.group.ID, []byte(data), options)
	if err != nil {
		t.Fatal(err)
	}
	return preview
}

func (f sharesFixture) commit(t *testing.T, actor, data string, options application.ImportOptions) (*application.ImportResult, error) {
	t.Helper()
	preview, err := f.service.PreviewImport(context.Background(), actor, f.group.ID, []byte(data), options)
	if err != nil {
		t.Fatal(err)
	}
	options.FileHash = preview.FileHash
	return f.service.CommitImport(context.Background(), actor, f.group.ID, []byte(data), options)
}

func (f sharesFixture) count(t *testing.T, collection, filter string) int {
	t.Helper()
	records, err := f.app.FindRecordsByFilter(collection, filter, "", 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	return len(records)
}

func (f sharesFixture) audits(t *testing.T, action, outcome string) []*core.Record {
	t.Helper()
	records, err := f.app.FindRecordsByFilter("audit_logs", "action='"+action+"' && outcome='"+outcome+"'", "", 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	return records
}

func (f sharesFixture) expenses(t *testing.T) []domain.Expense {
	t.Helper()
	page, err := f.service.ListExpenses(context.Background(), f.payer, f.group.ID, ports.PageRequest{Page: 1, PerPage: 100, Sort: "incurred_on"})
	if err != nil {
		t.Fatal(err)
	}
	return page.Items
}

func (f sharesFixture) assertNothingWritten(t *testing.T) {
	t.Helper()
	for _, collection := range []string{"expenses", "expense_splits", "settlements", "import_records"} {
		if got := f.count(t, collection, ""); got != 0 {
			t.Fatalf("%s holds %d records", collection, got)
		}
	}
	if got := f.count(t, "group_members", ""); got != 2 {
		t.Fatalf("group has %d members", got)
	}
}

func TestImportPreviewWritesNothingAndCommitWritesEverySplitMode(t *testing.T) {
	f := newSharesFixture(t)
	// BOM, quoted fields with a comma, thousands separators and Excel dates.
	data := "\xEF\xBB\xBF" + genericHeader +
		"2026/8/1,\"Dinner, late\",\"1,000.00\",TWD," + payerName + "," + payerName + "; Carol,equal,Food & dining,,\n" +
		"2026-08-02,Taxi,100,USD," + otherName + "," + payerName + ":40; " + otherName + ":60,amount,Nonsense,note,31.5\n" +
		"2026-08-03,Hotel,900,TWD,carol," + payerName + ":25%; carol:75%,percentage,交通,,\n" +
		"2026-08-04,Gift,300,,," + payerName + ":1; " + otherName + ":2,shares,,,\n"

	preview := f.preview(t, data, genericOptions())
	if !preview.CanCommit || preview.Counts.Expenses != 4 || preview.Counts.Errors != 0 || preview.Counts.NewMembers != 1 {
		t.Fatalf("preview = %+v rows %+v", preview.Counts, preview.Rows)
	}
	if !slices.Contains(preview.Rows[1].Warnings, "category_defaulted") {
		t.Fatalf("unknown category not reported: %+v", preview.Rows[1])
	}
	f.assertNothingWritten(t)
	if len(f.audits(t, "import.previewed", "success")) != 1 {
		t.Fatal("preview was not audited")
	}

	result, err := f.commit(t, f.payer, data, genericOptions())
	if err != nil {
		t.Fatal(err)
	}
	if result.Expenses != 4 || result.MembersCreated != 1 {
		t.Fatalf("result = %+v", result)
	}
	values := f.expenses(t)
	if len(values) != 4 {
		t.Fatalf("expenses = %d", len(values))
	}
	dinner, taxi, hotel, gift := values[0], values[1], values[2], values[3]
	if dinner.Title != "Dinner, late" || dinner.AmountMinor != 100000 || len(dinner.Splits) != 2 || dinner.CategoryInfo.SystemKey != "food_dining" {
		t.Fatalf("dinner = %+v %+v", dinner, dinner.CategoryInfo)
	}
	if taxi.BaseAmountMinor != 315000 || taxi.ExchangeRate != "31.5" || taxi.PaidBy != f.other || taxi.CategoryInfo.SystemKey != "other" || taxi.Notes != "note" {
		t.Fatalf("taxi = %+v", taxi)
	}
	carol := hotel.PaidBy
	if carol == f.payer || carol == f.other || hotel.CategoryInfo.SystemKey != "transport" {
		t.Fatalf("hotel = %+v", hotel)
	}
	for _, split := range hotel.Splits {
		want := int64(22500)
		if split.UserID == carol {
			want = 67500
		}
		if split.AmountMinor != want {
			t.Fatalf("hotel split = %+v", split)
		}
	}
	if gift.PaidBy != f.payer || gift.SplitMode != domain.SplitShares || gift.CategoryID != "" {
		t.Fatalf("gift = %+v", gift)
	}
	if got := len(f.audits(t, "import.completed", "success")); got != 1 {
		t.Fatalf("completed audits = %d", got)
	}
	if got := len(f.audits(t, "expense.created", "success")); got != 4 {
		t.Fatalf("expense audits = %d", got)
	}
	if len(f.audits(t, "temp_member.created", "success")) != 1 {
		t.Fatal("temporary member was not audited")
	}
	for _, record := range f.audits(t, "import.completed", "success") {
		if summary := record.GetString("summary"); strings.Contains(summary, "Dinner") || strings.Contains(summary, "Carol") {
			t.Fatalf("file content in audit: %s", summary)
		}
	}
}

func TestImportReportsBadRowsAndRefusesToCommit(t *testing.T) {
	f := newSharesFixture(t)
	rows := []struct{ line, code string }{
		{"yesterday,A,10,TWD,,,,,,", "invalid_date"},
		{"2026-08-01,,10,TWD,,,,,,", "missing_title"},
		{"2026-08-01,A,-5,TWD,,,,,,", "invalid_amount"},
		{"2026-08-01,A,1.005,TWD,,,,,,", "invalid_amount"},
		{"2026-08-01,A,10,XXX,,,,,,", "invalid_currency"},
		{"2026-08-01,A,10,TWD,," + payerName + ":4; " + otherName + ":5,amount,,,", "split_total_mismatch"},
		{"2026-08-01,A,10,TWD,," + payerName + ":40; " + otherName + ":50,percentage,,,", "split_total_mismatch"},
		{"2026-08-01,A,10,TWD,," + payerName + "; " + payerName + ",equal,,,", "duplicate_participant"},
		{"2026-08-01,A,10,TWD,," + payerName + ",amount,,,", "invalid_split"},
		{"2026-08-01,A,10,TWD,,,thirds,,,", "invalid_split_mode"},
		{"2026-08-01,A,10,USD,,,,,,abc", "invalid_exchange_rate"},
		{"2026-08-01,A,10,USD,,,,,,", "rate_unavailable"},
	}
	data := genericHeader + "2026-08-01,Fine,10,TWD,,,,,,\n"
	for _, row := range rows {
		data += row.line + "\n"
	}
	preview := f.preview(t, data, genericOptions())
	if preview.CanCommit || preview.Counts.Errors != len(rows) || preview.Counts.Expenses != 1 {
		t.Fatalf("counts = %+v", preview.Counts)
	}
	for i, row := range rows {
		got := preview.Rows[i+1]
		if got.Line != i+3 || !slices.Contains(got.Errors, row.code) {
			t.Errorf("row %q = %+v, want %s", row.line, got, row.code)
		}
	}
	_, err := f.commit(t, f.payer, data, genericOptions())
	assertImportCode(t, err, "invalid_rows")
	f.assertNothingWritten(t)
	if len(f.audits(t, "import.completed", "failure")) != 1 {
		t.Fatal("refused commit was not audited")
	}
}

func assertImportCode(t *testing.T, err error, code string) {
	t.Helper()
	var rejected *application.ImportError
	if !errors.As(err, &rejected) || rejected.Code != code {
		t.Fatalf("error = %v, want import code %s", err, code)
	}
}

func TestImportRejectsUnreadableFiles(t *testing.T) {
	f := newSharesFixture(t)
	row := "2026-08-01,A,10,TWD,,,,,,\n"
	for code, data := range map[string]string{
		"file_too_large": genericHeader + strings.Repeat("x", application.MaxImportBytes),
		"too_many_rows":  genericHeader + strings.Repeat(row, application.MaxImportRows+1),
		"not_utf8":       genericHeader + "\xa4\xa4",
		"invalid_csv":    genericHeader + "\"unterminated",
		"no_rows":        genericHeader,
	} {
		_, err := f.service.PreviewImport(context.Background(), f.payer, f.group.ID, []byte(data), genericOptions())
		assertImportCode(t, err, code)
	}
	if got := len(f.audits(t, "import.previewed", "failure")); got != 5 {
		t.Fatalf("failure audits = %d", got)
	}
	_, err := f.service.CommitImport(context.Background(), f.payer, f.group.ID, []byte(genericHeader+row), genericOptions())
	assertImportCode(t, err, "file_changed")

	unmapped := f.preview(t, genericHeader+row, application.ImportOptions{})
	if !unmapped.NeedsMapping || unmapped.CanCommit || len(unmapped.Headers) != 10 || unmapped.Preset != application.ImportPresetGeneric {
		t.Fatalf("unmapped preview = %+v", unmapped)
	}
}

func TestImportFollowsManualPermissions(t *testing.T) {
	f := newSharesFixture(t)
	data := genericHeader + "2026-08-01,A,10,TWD," + otherName + "," + otherName + "; Stranger,equal,,,\n"
	ctx := context.Background()

	_, err := f.service.PreviewImport(ctx, "outsider0000001", f.group.ID, []byte(data), genericOptions())
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("outsider preview error = %v", err)
	}
	_, err = f.service.CommitImport(ctx, "outsider0000001", f.group.ID, []byte(data), application.ImportOptions{FileHash: "0"})
	if err == nil {
		t.Fatal("outsider commit succeeded")
	}
	// A plain member may record expenses but not add members.
	preview, err := f.service.PreviewImport(ctx, f.other, f.group.ID, []byte(data), genericOptions())
	if err != nil {
		t.Fatal(err)
	}
	if preview.CanCommit || !slices.Contains(preview.Rows[0].Errors, "member_create_forbidden") {
		t.Fatalf("member preview = %+v", preview.Rows[0])
	}
	// Mapping the name to an existing member removes the need to create one.
	options := genericOptions()
	options.Members = map[string]string{"Stranger": f.payer}
	if _, err := f.commit(t, f.other, data, options); err != nil {
		t.Fatal(err)
	}
	options.Members = map[string]string{"Stranger": "not-a-member-id"}
	preview, err = f.service.PreviewImport(ctx, f.other, f.group.ID, []byte(data+"2026-08-02,B,10,TWD,,Stranger,equal,,,\n"), options)
	if err != nil || !slices.Contains(preview.Rows[1].Errors, "member_not_found") {
		t.Fatalf("unknown member id: %v %+v", err, preview)
	}
}

func subflowSettlements(rows ...string) string {
	return "note,,,,,,,,,\nType,Date,Name,Amount,Currency,Category,Payer / Receiver,Status,Split detail,Notes\n" + strings.Join(rows, "\n") + "\n"
}

func TestImportSettlementsFollowTheSettlementRules(t *testing.T) {
	f := newSharesFixture(t)
	ctx := context.Background()
	data := subflowSettlements(
		"Settlement,2026-08-01,,50.00,TWD,,"+otherName+" → "+payerName+",,,",
		"Settlement,2026-08-02,,50.00,TWD,,"+payerName+" → "+otherName+",,,",
		"Settlement,2026-08-03,,50.00,USD,,"+otherName+" → "+payerName+",,,",
		"Settlement,2026-08-04,,50.00,TWD,,"+otherName+" → "+otherName+",,,",
		"Income,2026-08-05,Salary,1.00,TWD,,x,,,",
	)
	preview, err := f.service.PreviewImport(ctx, f.other, f.group.ID, []byte(data), application.ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if preview.Preset != application.ImportPresetSubFlow || preview.Counts.Settlements != 1 || preview.Counts.Errors != 3 || preview.Counts.Skipped != 1 {
		t.Fatalf("preview = %+v %+v", preview.Counts, preview.Rows)
	}
	for i, code := range []string{"forbidden", "settlement_currency_mismatch", "same_party"} {
		if !slices.Contains(preview.Rows[i+1].Errors, code) {
			t.Errorf("row %d = %+v, want %s", i+1, preview.Rows[i+1], code)
		}
	}
	result, err := f.commit(t, f.other, subflowSettlements("Settlement,2026-08-01,,50.00,TWD,,"+otherName+" → "+payerName+",,,"), application.ImportOptions{})
	if err != nil || result.Settlements != 1 {
		t.Fatalf("result = %+v, %v", result, err)
	}
	if f.count(t, "settlements", "amount_minor=5000 && from_user='"+f.other+"'") != 1 || len(f.audits(t, "settlement.created", "success")) != 1 {
		t.Fatal("settlement or its audit is missing")
	}
}

func TestImportDoesNotCreateTheSameRowsTwice(t *testing.T) {
	f := newSharesFixture(t)
	row := "2026-08-01,Coffee,60,TWD,,Dora,equal,,,\n"
	data := genericHeader + row + row
	if result, err := f.commit(t, f.payer, data, genericOptions()); err != nil || result.Expenses != 2 || result.MembersCreated != 1 {
		t.Fatalf("first import = %+v, %v", result, err)
	}
	// Identical rows are both kept once; a new third row is the only addition.
	result, err := f.commit(t, f.payer, data+"2026-08-02,Tea,40,TWD,,Dora,equal,,,\n", genericOptions())
	if err != nil || result.Expenses != 1 || result.Duplicates != 2 || result.MembersCreated != 0 {
		t.Fatalf("second import = %+v, %v", result, err)
	}
	// A deleted record may be imported again.
	if err := f.service.DeleteExpense(context.Background(), f.payer, f.expenses(t)[0].ID); err != nil {
		t.Fatal(err)
	}
	result, err = f.commit(t, f.payer, data, genericOptions())
	if err != nil || result.Expenses != 1 || result.Duplicates != 1 {
		t.Fatalf("third import = %+v, %v", result, err)
	}
	if got := len(f.expenses(t)); got != 3 {
		t.Fatalf("expenses = %d", got)
	}
}

type failingExpenses struct {
	ports.ExpenseRepository
	allowed *int
}

func (r failingExpenses) Create(ctx context.Context, value *domain.Expense) error {
	if *r.allowed == 0 {
		return errors.New("disk full")
	}
	*r.allowed--
	return r.ExpenseRepository.Create(ctx, value)
}

func TestImportRollsBackWhenAWriteFailsPartway(t *testing.T) {
	f := newSharesFixture(t)
	allowed := 1
	f.service.Stores.Expenses = failingExpenses{f.service.Stores.Expenses, &allowed}
	data := genericHeader + "2026-08-01,A,10,TWD,,Eve,equal,,,\n2026-08-02,B,10,TWD,,Eve,equal,,,\n"
	if _, err := f.commit(t, f.payer, data, genericOptions()); err == nil {
		t.Fatal("commit succeeded")
	}
	f.assertNothingWritten(t)
	if f.count(t, "users", "name='Eve'") != 0 {
		t.Fatal("temporary user survived the rollback")
	}
	if len(f.audits(t, "expense.created", "success")) != 0 || len(f.audits(t, "import.completed", "success")) != 0 {
		t.Fatal("success audits survived the rollback")
	}
	failures := f.audits(t, "import.completed", "failure")
	if len(failures) != 1 || !strings.Contains(failures[0].GetString("summary"), `"line":3`) {
		t.Fatalf("failure audit = %v", failures)
	}
}

func TestExportThenImportRoundTrips(t *testing.T) {
	for _, locale := range []string{"en", "zh-TW"} {
		t.Run(locale, func(t *testing.T) {
			f := newSharesFixture(t)
			ctx := context.Background()
			first := f.expense(2, 3)
			first.Title, first.Notes = "=HYPERLINK(\"x\")", "-not a formula"
			if _, err := f.service.CreateExpense(ctx, f.payer, first); err != nil {
				t.Fatal(err)
			}
			if _, err := f.service.CreateExpense(ctx, f.payer, domain.Expense{GroupID: f.group.ID, Title: "Yen", AmountMinor: 1000, Currency: "JPY", RateMode: domain.RateManual, ExchangeRate: "0.21", PaidBy: f.other, IncurredOn: f.service.Now()}); err != nil {
				t.Fatal(err)
			}
			if _, err := f.service.CreateSettlement(ctx, f.payer, domain.Settlement{GroupID: f.group.ID, FromUserID: f.payer, ToUserID: f.other, AmountMinor: 500, SettledOn: f.service.Now()}); err != nil {
				t.Fatal(err)
			}
			exported, _, err := f.service.ExportLedgerSources(ctx, f.payer, false, []string{f.group.ID}, false, locale)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(exported), ",=HYPERLINK") {
				t.Fatal("export wrote a live formula")
			}

			target := &domain.Group{Name: "Copy", Currency: domain.CurrencyTWD, Color: "#7057e8", OwnerID: f.payer, Timezone: "Asia/Taipei"}
			if err := f.stores.Groups.Create(ctx, target); err != nil {
				t.Fatal(err)
			}
			for id, role := range map[string]domain.MemberRole{f.payer: domain.RoleOwner, f.other: domain.RoleMember} {
				if err := f.stores.Memberships.Create(ctx, &domain.Membership{GroupID: target.ID, UserID: id, Role: role}); err != nil {
					t.Fatal(err)
				}
			}
			source := f.expenses(t)
			f.group = target
			result, err := f.commit(t, f.payer, string(exported), application.ImportOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if result.Expenses != 2 || result.Settlements != 1 {
				t.Fatalf("result = %+v", result)
			}
			copied := f.expenses(t)
			byTitle := func(values []domain.Expense, title string) domain.Expense {
				i := slices.IndexFunc(values, func(v domain.Expense) bool { return v.Title == title })
				if i < 0 {
					t.Fatalf("no expense titled %q in %+v", title, values)
				}
				return values[i]
			}
			for _, want := range source {
				got := byTitle(copied, want.Title)
				if got.AmountMinor != want.AmountMinor || got.Currency != want.Currency || got.BaseAmountMinor != want.BaseAmountMinor || got.PaidBy != want.PaidBy || got.Notes != want.Notes || got.IncurredOn.Format(time.DateOnly) != want.IncurredOn.Format(time.DateOnly) {
					t.Errorf("copy of %q = %+v, want %+v", want.Title, got, want)
				}
				shares := map[string]int64{}
				for _, split := range want.Splits {
					shares[split.UserID] = split.AmountMinor
				}
				for _, split := range got.Splits {
					if split.AmountMinor != shares[split.UserID] {
						t.Errorf("%q split = %+v", want.Title, split)
					}
				}
			}
		})
	}
}

func TestImportQueuesSettlementsForApproval(t *testing.T) {
	f := newSharesFixture(t)
	f.group.SettlementApprovalEnabled = true
	if err := f.stores.Groups.Update(context.Background(), f.group); err != nil {
		t.Fatal(err)
	}
	data := subflowSettlements("Settlement,2026-08-01,,50.00,TWD,," + payerName + " → " + otherName + ",,,")
	if _, err := f.commit(t, f.payer, data, application.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	if f.count(t, "settlements", "status='pending'") != 1 || f.count(t, "settlement_reviews", "") != 1 {
		t.Fatal("settlement skipped approval")
	}
}

// Exports written before the exchange rate columns divided every amount by 100.
func TestImportReadsOlderExportsOfCurrenciesWithoutTwoDecimals(t *testing.T) {
	f := newSharesFixture(t)
	f.group.Currency = "JPY"
	if err := f.stores.Groups.Update(context.Background(), f.group); err != nil {
		t.Fatal(err)
	}
	data := "note,,,,,,,,,\nType,Date,Name,Amount,Currency,Category,Payer / Receiver,Status,Split detail,Notes\n" +
		"Expense,2026-08-01,Ramen,10.00,JPY,," + payerName + ",," + payerName + ":6.00; " + otherName + ":4.00,\n"
	if _, err := f.commit(t, f.payer, data, application.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	value := f.expenses(t)[0]
	if value.AmountMinor != 1000 || len(value.Splits) != 2 || value.Splits[0].AmountMinor+value.Splits[1].AmountMinor != 1000 {
		t.Fatalf("expense = %+v", value)
	}
}

func TestImportRefusesDecimalCommas(t *testing.T) {
	f := newSharesFixture(t)
	for _, amount := range []string{"12,50", "1,00", "1,2345", "0,500", ",500", "1,000,00", "12,5.0"} {
		data := genericHeader + "2026-08-01,A,\"" + amount + "\",TWD,,,,,,\n"
		preview := f.preview(t, data, genericOptions())
		if preview.CanCommit || !slices.Contains(preview.Rows[0].Errors, "invalid_amount") || preview.Rows[0].Amount != amount {
			t.Errorf("amount %q = %+v", amount, preview.Rows[0])
		}
	}
	// Splits are read by the same rule.
	data := genericHeader + "2026-08-01,A,20,TWD,,\"" + payerName + ":7,50; " + otherName + ":12,50\",amount,,,\n"
	if preview := f.preview(t, data, genericOptions()); preview.CanCommit {
		t.Errorf("split with decimal commas = %+v", preview.Rows[0])
	}
	preview := f.preview(t, genericHeader+"2026-08-01,A,\"1,234,567.5\",TWD,,,,,,\n", genericOptions())
	if !preview.CanCommit || preview.Rows[0].Amount != "1234567.50" {
		t.Fatalf("grouped amount = %+v", preview.Rows[0])
	}
}

func TestImportDoesNotGuessTheScaleOfZeroDecimalAmounts(t *testing.T) {
	f := newSharesFixture(t)
	f.group.Currency = "JPY"
	if err := f.stores.Groups.Update(context.Background(), f.group); err != nil {
		t.Fatal(err)
	}
	row := func(amount string) string {
		return "note,,,,,,,,,\nType,Date,Name,Amount,Currency,Category,Payer / Receiver,Status,Split detail,Notes\nExpense,2026-08-01,Ramen," + amount + ",JPY,,,,,\n"
	}
	// A current export whose empty rate columns were deleted.
	preview := f.preview(t, row("1000"), application.ImportOptions{})
	if !preview.CanCommit || preview.Rows[0].Amount != "1000" || len(preview.Rows[0].Warnings) != 0 {
		t.Fatalf("current amount = %+v", preview.Rows[0])
	}
	preview = f.preview(t, row("10.00"), application.ImportOptions{})
	if preview.Rows[0].Amount != "1000" || !slices.Contains(preview.Rows[0].Warnings, "old_export_amount") {
		t.Fatalf("old amount = %+v", preview.Rows[0])
	}
	preview = f.preview(t, row("12.34"), application.ImportOptions{})
	if preview.CanCommit || !slices.Contains(preview.Rows[0].Errors, "ambiguous_old_amount") {
		t.Fatalf("ambiguous amount = %+v", preview.Rows[0])
	}
}

func TestImportRecognisesRowsAfterTheDefaultsChange(t *testing.T) {
	f := newSharesFixture(t)
	data := genericHeader + "2026-08-01,A,10,,," + payerName + "; " + otherName + ",,,,\n"
	if result, err := f.commit(t, f.payer, data, genericOptions()); err != nil || result.Expenses != 1 {
		t.Fatalf("first import = %+v, %v", result, err)
	}
	for _, mode := range []domain.SplitMode{domain.SplitShares, domain.SplitPercentage, domain.SplitAmount} {
		options := genericOptions()
		options.DefaultSplitMode, options.DefaultCurrency = mode, domain.CurrencyUSD
		preview := f.preview(t, data, options)
		if preview.Counts.Duplicates != 1 || preview.Counts.Errors != 0 || preview.CanCommit {
			t.Errorf("mode %s = %+v", mode, preview.Rows[0])
		}
	}
}

func TestImportAllowsSettlementsThatNoLongerCount(t *testing.T) {
	for status, again := range map[string]bool{"confirmed": false, "pending": false, "rejected": true, "voided": true, "withdrawn": true} {
		t.Run(status, func(t *testing.T) {
			f := newSharesFixture(t)
			data := subflowSettlements("Settlement,2026-08-01,,50.00,TWD,," + payerName + " → " + otherName + ",,,")
			if _, err := f.commit(t, f.payer, data, application.ImportOptions{}); err != nil {
				t.Fatal(err)
			}
			records, err := f.app.FindRecordsByFilter("settlements", "", "", 0, 0, nil)
			if err != nil || len(records) != 1 {
				t.Fatalf("settlements = %d, %v", len(records), err)
			}
			records[0].Set("status", status)
			if err := f.app.Save(records[0]); err != nil {
				t.Fatal(err)
			}
			preview := f.preview(t, data, application.ImportOptions{})
			if got := preview.Counts.Settlements == 1; got != again {
				t.Fatalf("importable again = %v, want %v: %+v", got, again, preview.Rows[0])
			}
		})
	}
}

func TestImportLeavesOutRowsThatResembleTheLedger(t *testing.T) {
	f := newSharesFixture(t)
	ctx := context.Background()
	f.group.Timezone = "Asia/Taipei"
	if err := f.stores.Groups.Update(ctx, f.group); err != nil {
		t.Fatal(err)
	}
	// One manual expense and settlement, late enough to fall on the next day in
	// the group's timezone, and one imported expense.
	late := time.Date(2026, 8, 1, 20, 0, 0, 0, time.UTC)
	if _, err := f.service.CreateExpense(ctx, f.payer, domain.Expense{GroupID: f.group.ID, Title: "Manual", AmountMinor: 1000, Currency: domain.CurrencyTWD, PaidBy: f.other, IncurredOn: late}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.CreateSettlement(ctx, f.payer, domain.Settlement{GroupID: f.group.ID, FromUserID: f.payer, ToUserID: f.other, AmountMinor: 500, SettledOn: late}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.commit(t, f.payer, genericHeader+"2026-08-03,Imported,30,TWD,,,,,,\n", genericOptions()); err != nil {
		t.Fatal(err)
	}
	exported, _, err := f.service.ExportLedger(ctx, f.payer, f.group.ID, "en")
	if err != nil {
		t.Fatal(err)
	}
	preview := f.preview(t, string(exported), application.ImportOptions{})
	if preview.CanCommit || preview.Counts.PossibleDuplicates != 3 || preview.Counts.Expenses+preview.Counts.Settlements != 0 || preview.Counts.NewMembers != 0 {
		t.Fatalf("re-import of own export = %+v %+v", preview.Counts, preview.Rows)
	}
	result, err := f.commit(t, f.payer, string(exported), application.ImportOptions{})
	if err != nil || result.Expenses+result.Settlements != 0 || result.PossibleDuplicates != 3 {
		t.Fatalf("default commit = %+v, %v", result, err)
	}
	if len(f.expenses(t)) != 2 || f.count(t, "settlements", "") != 1 {
		t.Fatal("the ledger was duplicated")
	}

	// The user may include a row anyway, and only that row is added.
	options := application.ImportOptions{IncludeRows: []int{preview.Rows[0].Line}}
	result, err = f.commit(t, f.payer, string(exported), options)
	if err != nil || result.Expenses+result.Settlements != 1 || result.PossibleDuplicates != 2 {
		t.Fatalf("commit with a chosen row = %+v, %v", result, err)
	}
	if len(f.expenses(t))+f.count(t, "settlements", "") != 4 {
		t.Fatal("the chosen row was not added")
	}
}

func TestImportMatchesEachRecordOnce(t *testing.T) {
	f := newSharesFixture(t)
	if _, err := f.service.CreateExpense(context.Background(), f.payer, domain.Expense{GroupID: f.group.ID, Title: "Coffee", AmountMinor: 6000, Currency: domain.CurrencyTWD, PaidBy: f.payer, IncurredOn: f.service.Now()}); err != nil {
		t.Fatal(err)
	}
	row := "2026-08-11,Coffee,60,TWD,,,,,,\n"
	preview := f.preview(t, genericHeader+row+row+"2026-08-11,Coffee,60,TWD,"+otherName+",,,,,\n", genericOptions())
	statuses := []string{preview.Rows[0].Status, preview.Rows[1].Status, preview.Rows[2].Status}
	want := []string{application.ImportStatusPossibleDuplicate, application.ImportStatusReady, application.ImportStatusReady}
	if !slices.Equal(statuses, want) {
		t.Fatalf("statuses = %v", statuses)
	}
}

func TestImportRequiresReadPermissionPerRowKind(t *testing.T) {
	f := newSharesFixture(t)
	ctx := context.Background()
	role, err := f.service.CreateGroupRole(ctx, f.payer, domain.Role{GroupID: f.group.ID, Name: "Write only", Permissions: []string{"group.view", "ledger.expenses.write", "ledger.settlements.create"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.AssignGroupRole(ctx, f.payer, f.group.ID, f.other, role.ID); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"expense":    genericHeader + "2026-08-01,A,10,TWD," + otherName + "," + otherName + ",equal,,,\n",
		"settlement": subflowSettlements("Settlement,2026-08-01,,50.00,TWD,," + otherName + " → " + payerName + ",,,"),
	} {
		options := genericOptions()
		if name == "settlement" {
			options = application.ImportOptions{}
		}
		preview, err := f.service.PreviewImport(ctx, f.other, f.group.ID, []byte(data), options)
		if err != nil {
			t.Fatal(err)
		}
		if preview.CanCommit || !slices.Contains(preview.Rows[0].Errors, "forbidden") {
			t.Errorf("%s preview = %+v", name, preview.Rows[0])
		}
	}
}
