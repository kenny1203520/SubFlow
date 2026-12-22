package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"subflow/internal/adapters"
	"subflow/internal/adapters/pocketbase"
	"subflow/internal/application"
	"subflow/internal/domain"
	"subflow/internal/ports"
)

type sharesFixture struct {
	app     *tests.TestApp
	service *application.Service
	stores  adapters.Stores
	group   *domain.Group
	payer   string
	other   string
}

func newSharesFixture(t *testing.T) sharesFixture {
	t.Helper()
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	if err = pocketbase.EnsureSchema(app); err != nil {
		t.Fatal(err)
	}
	applyLatestTestMigrations(t, app)
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, 2)
	for _, email := range []string{"shares-payer@example.com", "shares-other@example.com"} {
		record := core.NewRecord(users)
		record.Set("email", email)
		record.Set("name", email)
		record.Set("timezone", "UTC")
		record.SetPassword("correct-horse-battery-staple")
		if err = app.Save(record); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, record.Id)
	}
	stores, err := adapters.New("pocketbase", app)
	if err != nil {
		t.Fatal(err)
	}
	service := application.New(stores, "test-only-root-key")
	now := time.Date(2026, time.August, 11, 0, 0, 0, 0, time.UTC)
	service.Now = func() time.Time { return now }
	ctx := context.Background()
	group := &domain.Group{Name: "Shares", Currency: domain.CurrencyTWD, Color: "#7057e8", OwnerID: ids[0], Timezone: "UTC"}
	if err = stores.Groups.Create(ctx, group); err != nil {
		t.Fatal(err)
	}
	for i, role := range []domain.MemberRole{domain.RoleOwner, domain.RoleMember} {
		if err = stores.Memberships.Create(ctx, &domain.Membership{GroupID: group.ID, UserID: ids[i], Role: role}); err != nil {
			t.Fatal(err)
		}
	}
	return sharesFixture{app: app, service: service, stores: stores, group: group, payer: ids[0], other: ids[1]}
}

func (f sharesFixture) expense(payerShares, otherShares int) domain.Expense {
	return domain.Expense{
		GroupID: f.group.ID, Title: "Dinner", AmountMinor: 1000, Currency: domain.CurrencyUSD, PaidBy: f.payer,
		RateMode: domain.RateManual, ExchangeRate: "31.5", IncurredOn: f.service.Now(), SplitMode: domain.SplitShares,
		Splits: []*domain.ExpenseSplit{
			{BaseSplit: domain.BaseSplit{UserID: f.payer, Shares: payerShares}},
			{BaseSplit: domain.BaseSplit{UserID: f.other, Shares: otherShares}},
		},
	}
}

func (f sharesFixture) auditResults(t *testing.T, action string) map[string]int {
	t.Helper()
	records, err := f.app.FindRecordsByFilter(pocketbase.CollectionAuditLogs, "action='"+action+"'", "", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	result := map[string]int{}
	for _, record := range records {
		result[record.GetString("outcome")]++
	}
	return result
}

func assertShares[T domain.Split](t *testing.T, splits []T, want map[string][2]int64) {
	t.Helper()
	if len(splits) != len(want) {
		t.Fatalf("splits = %d, want %d", len(splits), len(want))
	}
	for _, split := range splits {
		base := split.GetBaseSplit()
		if got := [2]int64{int64(base.Shares), base.AmountMinor}; got != want[base.UserID] {
			t.Fatalf("split for %s = shares/amount %v, want %v", base.UserID, got, want[base.UserID])
		}
	}
}

func TestExpenseAndIncomeSharesSplitPersistAndAudit(t *testing.T) {
	f := newSharesFixture(t)
	ctx := context.Background()

	created, err := f.service.CreateExpense(ctx, f.payer, f.expense(1, 2))
	if err != nil {
		t.Fatal(err)
	}
	stored, err := f.stores.Expenses.ListSplits(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertShares(t, stored, map[string][2]int64{f.payer: {1, 334}, f.other: {2, 666}})
	var baseTotal int64
	for _, split := range stored {
		baseTotal += split.BaseAmountMinor
	}
	if baseTotal != created.BaseAmountMinor {
		t.Fatalf("base split total = %d, want %d", baseTotal, created.BaseAmountMinor)
	}
	reloaded, err := f.stores.Expenses.Get(ctx, created.ID)
	if err != nil || reloaded.SplitMode != domain.SplitShares {
		t.Fatalf("reloaded mode = %v err=%v", reloaded, err)
	}

	if _, err = f.service.CreateExpense(ctx, f.payer, f.expense(1, 0)); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("zero shares error = %v", err)
	}
	if results := f.auditResults(t, "expense.created"); results["success"] != 1 || results["failure"] != 1 {
		t.Fatalf("expense audit results = %v", results)
	}

	income, err := f.service.CreateGroupIncome(ctx, f.payer, domain.Income{
		GroupID: f.group.ID, Title: "Refund", AmountMinor: 500, Currency: domain.CurrencyTWD, EarnedBy: f.payer,
		ReceivedOn: f.service.Now(), SplitMode: domain.SplitShares,
		Splits: []*domain.IncomeSplit{
			{BaseSplit: domain.BaseSplit{UserID: f.payer, Shares: 3}},
			{BaseSplit: domain.BaseSplit{UserID: f.other, Shares: 1}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	incomeSplits, err := f.stores.Incomes.ListSplits(ctx, income.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertShares(t, incomeSplits, map[string][2]int64{f.payer: {3, 375}, f.other: {1, 125}})
}

func TestSubscriptionSharesSplitSurvivesStorageAndExport(t *testing.T) {
	f := newSharesFixture(t)
	ctx := context.Background()
	input := f.expense(1, 3)
	created, err := f.service.CreateSubscription(ctx, f.payer, domain.Subscription{
		GroupID: f.group.ID, Name: "Video", AmountMinor: 1000, Currency: domain.CurrencyTWD, PaidBy: f.payer,
		SplitMode: domain.SplitShares, Splits: input.Splits, BillingCycle: domain.BillingMonthly,
		StartsOn: f.service.Now(), NextBilling: f.service.Now(), Status: domain.SubscriptionActive,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]int64{f.payer: {1, 250}, f.other: {3, 750}}
	stored, err := f.stores.Subscriptions.Get(ctx, created.ID)
	if err != nil || stored.SplitMode != domain.SplitShares {
		t.Fatalf("stored subscription = %v err=%v", stored, err)
	}
	assertShares(t, stored.Splits, want)
	revisions, err := f.stores.Subscriptions.ListRevisions(ctx, created.ID)
	if err != nil || len(revisions) == 0 || revisions[0].SplitMode != domain.SplitShares {
		t.Fatalf("revisions = %v err=%v", revisions, err)
	}
	assertShares(t, revisions[0].Splits, want)

	if _, err = f.service.CreateExpense(ctx, f.payer, f.expense(1, 3)); err != nil {
		t.Fatal(err)
	}
	data, _, err := f.service.ExportLedger(ctx, f.payer, f.group.ID, "en")
	if err != nil {
		t.Fatal(err)
	}
	for _, amount := range []string{"2.50", "7.50"} {
		if !strings.Contains(string(data), "shares-payer@example.com:"+amount) && !strings.Contains(string(data), "shares-other@example.com:"+amount) {
			t.Fatalf("export is missing shares allocation %s:\n%s", amount, data)
		}
	}
}

func TestZeroAllocationFailsCleanlyAndIsAudited(t *testing.T) {
	f := newSharesFixture(t)
	ctx := context.Background()
	poisoned := f.expense(100, 1)
	poisoned.AmountMinor, poisoned.Currency = 50, domain.CurrencyTWD

	if _, err := f.service.CreateExpense(ctx, f.payer, poisoned); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("create expense error = %v", err)
	}
	created, err := f.service.CreateExpense(ctx, f.payer, f.expense(1, 1))
	if err != nil {
		t.Fatal(err)
	}
	poisoned.ID = created.ID
	if _, err = f.service.UpdateExpense(ctx, f.payer, poisoned); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("update expense error = %v", err)
	}
	subscription := domain.Subscription{
		GroupID: f.group.ID, Name: "Tiny", AmountMinor: 50, Currency: domain.CurrencyTWD, PaidBy: f.payer,
		SplitMode: domain.SplitShares, Splits: poisoned.Splits, BillingCycle: domain.BillingMonthly,
		StartsOn: f.service.Now(), NextBilling: f.service.Now(), Status: domain.SubscriptionActive,
	}
	if _, err = f.service.CreateSubscription(ctx, f.payer, subscription); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("create subscription error = %v", err)
	}
	subscription.AmountMinor = 5000
	saved, err := f.service.CreateSubscription(ctx, f.payer, subscription)
	if err != nil {
		t.Fatal(err)
	}
	subscription.ID, subscription.AmountMinor = saved.ID, 50
	if _, err = f.service.UpdateSubscription(ctx, f.payer, subscription); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("update subscription error = %v", err)
	}
	for _, action := range []string{"expense.created", "expense.updated", "subscription.created", "subscription.updated"} {
		if results := f.auditResults(t, action); results["failure"] != 1 {
			t.Fatalf("%s audit results = %v", action, results)
		}
	}
}

type failingExpenseSplits struct {
	ports.ExpenseRepository
	title string
}

func (f failingExpenseSplits) ReplaceSplits(ctx context.Context, id string, splits []*domain.ExpenseSplit) error {
	expense, err := f.ExpenseRepository.Get(ctx, id)
	if err != nil {
		return err
	}
	if expense.Title == f.title {
		return errors.New("poisoned split write")
	}
	return f.ExpenseRepository.ReplaceSplits(ctx, id, splits)
}

func TestPostDueSubscriptionsContinuesPastAFailure(t *testing.T) {
	f := newSharesFixture(t)
	ctx := context.Background()
	var ids []string
	for i, name := range []string{"Poisoned", "Healthy"} {
		created, err := f.service.CreateSubscription(ctx, f.payer, domain.Subscription{
			GroupID: f.group.ID, Name: name, AmountMinor: 1000, Currency: domain.CurrencyTWD, PaidBy: f.payer,
			SplitMode: domain.SplitShares, Splits: f.expense(1, 1).Splits, BillingCycle: domain.BillingMonthly,
			StartsOn: f.service.Now().AddDate(0, 0, i), Status: domain.SubscriptionActive,
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, created.ID)
	}
	later := f.service.Now().AddDate(0, 0, 3)
	f.service.Now = func() time.Time { return later }
	f.service.Stores.Expenses = failingExpenseSplits{ExpenseRepository: f.stores.Expenses, title: "Poisoned"}

	if err := f.service.PostDueSubscriptions(ctx); err == nil || !strings.Contains(err.Error(), ids[0]) {
		t.Fatalf("posting error = %v", err)
	}
	for id, want := range map[string]string{ids[0]: "failed", ids[1]: "posted"} {
		occurrences, err := f.stores.Subscriptions.ListOccurrences(ctx, id)
		if err != nil || len(occurrences) != 1 || occurrences[0].Status != want {
			t.Fatalf("occurrences of %s = %+v err=%v, want %s", id, occurrences, err, want)
		}
	}
	if results := f.auditResults(t, "subscription.occurrence_failed"); results["failure"] != 1 {
		t.Fatalf("occurrence failure audit = %v", results)
	}
}

func TestZeroRowsAreDroppedFromStoredSplits(t *testing.T) {
	f := newSharesFixture(t)
	ctx := context.Background()
	income, err := f.service.CreateGroupIncome(ctx, f.payer, domain.Income{
		GroupID: f.group.ID, Title: "Refund", AmountMinor: 500, Currency: domain.CurrencyTWD, EarnedBy: f.payer,
		ReceivedOn: f.service.Now(), SplitMode: domain.SplitPercentage,
		Splits: []*domain.IncomeSplit{
			{BaseSplit: domain.BaseSplit{UserID: f.payer, PercentageBasisPoints: 10_000}},
			{BaseSplit: domain.BaseSplit{UserID: f.other}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := f.stores.Incomes.ListSplits(ctx, income.ID)
	if err != nil || len(stored) != 1 || stored[0].UserID != f.payer {
		t.Fatalf("stored splits = %v err=%v", stored, err)
	}
}

func TestEveryRejectedUpdateIsAuditedOnce(t *testing.T) {
	f := newSharesFixture(t)
	ctx := context.Background()
	expense, err := f.service.CreateExpense(ctx, f.payer, f.expense(1, 1))
	if err != nil {
		t.Fatal(err)
	}
	subscription, err := f.service.CreateSubscription(ctx, f.payer, domain.Subscription{
		GroupID: f.group.ID, Name: "Video", AmountMinor: 900, Currency: domain.CurrencyTWD, PaidBy: f.payer,
		SplitMode: domain.SplitShares, Splits: f.expense(1, 1).Splits, BillingCycle: domain.BillingMonthly,
		StartsOn: f.service.Now(), Status: domain.SubscriptionActive,
	})
	if err != nil {
		t.Fatal(err)
	}
	users, err := f.app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	record := core.NewRecord(users)
	record.Set("email", "shares-outsider@example.com")
	record.SetPassword("correct-horse-battery-staple")
	if err = f.app.Save(record); err != nil {
		t.Fatal(err)
	}
	outsider := record.Id
	failures := map[string]int{}
	expect := func(action string, err error) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s: expected a failure", action)
		}
		failures[action]++
		if got := f.auditResults(t, action)["failure"]; got != failures[action] {
			t.Fatalf("%s after %v: failure rows = %d, want %d", action, err, got, failures[action])
		}
	}
	updateExpense := func(actor string, change func(*domain.Expense)) {
		t.Helper()
		v := f.expense(1, 1)
		v.ID = expense.ID
		change(&v)
		_, err := f.service.UpdateExpense(ctx, actor, v)
		expect("expense.updated", err)
	}
	updateExpense(f.payer, func(v *domain.Expense) { v.ID = "missing00000000" })
	updateExpense(outsider, func(*domain.Expense) {})
	updateExpense(f.payer, func(v *domain.Expense) { v.CategoryID = "missing00000000" })
	updateExpense(f.payer, func(v *domain.Expense) { v.ExchangeRate = "not a rate" })
	updateExpense(f.payer, func(v *domain.Expense) { v.Title = "" })

	updateSubscription := func(actor string, change func(*domain.Subscription)) {
		t.Helper()
		v := *subscription
		v.Splits = f.expense(1, 1).Splits
		change(&v)
		_, err := f.service.UpdateSubscription(ctx, actor, v)
		expect("subscription.updated", err)
	}
	updateSubscription(f.payer, func(v *domain.Subscription) { v.ID = "missing00000000" })
	updateSubscription(outsider, func(*domain.Subscription) {})
	updateSubscription(f.payer, func(v *domain.Subscription) { v.BillingCycle = "fortnightly" })
	updateSubscription(f.payer, func(v *domain.Subscription) { v.CategoryID = "missing00000000" })
	updateSubscription(f.payer, func(v *domain.Subscription) { v.Name = "" })
	updateSubscription(f.payer, func(v *domain.Subscription) { v.EffectiveBillingAt = v.NextBilling.AddDate(0, 0, 3) })
}
