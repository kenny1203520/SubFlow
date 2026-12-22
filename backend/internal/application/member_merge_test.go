package application_test

import (
	"context"
	"testing"

	"subflow/internal/domain"
)

// transferOtherToPayer hands the second member's history to the first, the
// same repointing a temporary-member bind performs.
func (f sharesFixture) transferOtherToPayer(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	transfer, err := f.service.CreateMemberTransfer(ctx, f.payer, f.group.ID, f.other, f.payer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.service.RespondMemberTransfer(ctx, f.payer, transfer.ID, true); err != nil {
		t.Fatal(err)
	}
}

func TestMemberTransferMergesSubscriptionSplits(t *testing.T) {
	f := newSharesFixture(t)
	ctx := context.Background()
	created, err := f.service.CreateSubscription(ctx, f.payer, domain.Subscription{
		GroupID: f.group.ID, Name: "Video", AmountMinor: 900, Currency: domain.CurrencyTWD, PaidBy: f.payer,
		SplitMode: domain.SplitShares, Splits: f.expense(1, 2).Splits, BillingCycle: domain.BillingMonthly,
		StartsOn: f.service.Now().AddDate(0, 0, 1), Status: domain.SubscriptionActive,
	})
	if err != nil {
		t.Fatal(err)
	}

	f.transferOtherToPayer(t)

	want := map[string][2]int64{f.payer: {3, 900}}
	stored, err := f.stores.Subscriptions.Get(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertShares(t, stored.Splits, want)
	if stored.Splits[0].BaseAmountMinor != 900 {
		t.Fatalf("base amount = %d", stored.Splits[0].BaseAmountMinor)
	}
	revisions, err := f.stores.Subscriptions.ListRevisions(ctx, created.ID)
	if err != nil || len(revisions) == 0 {
		t.Fatalf("revisions = %v err=%v", revisions, err)
	}
	for _, revision := range revisions {
		assertShares(t, revision.Splits, want)
	}
}

func TestMemberTransferRepointsRecurringIncome(t *testing.T) {
	f := newSharesFixture(t)
	ctx := context.Background()
	start := f.service.Now()
	series, err := f.service.CreateRecurringIncome(ctx, f.payer, domain.RecurringIncome{
		GroupID: f.group.ID, Cycle: domain.BillingMonthly, Interval: 1, StartsOn: start, NextOn: start, PostingMode: "manual", Timezone: "UTC",
		Template: domain.Income{
			Title: "Rent", AmountMinor: 900, Currency: domain.CurrencyTWD, EarnedBy: f.other, SplitMode: domain.SplitShares,
			Splits: []*domain.IncomeSplit{
				{BaseSplit: domain.BaseSplit{UserID: f.payer, Shares: 1}},
				{BaseSplit: domain.BaseSplit{UserID: f.other, Shares: 2}},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = f.service.PostDueRecurringIncomes(ctx); err != nil {
		t.Fatal(err)
	}

	f.transferOtherToPayer(t)

	want := map[string][2]int64{f.payer: {3, 900}}
	check := func(label string, template domain.Income) {
		t.Helper()
		if template.EarnedBy != f.payer {
			t.Fatalf("%s earner = %s", label, template.EarnedBy)
		}
		assertShares(t, template.Splits, want)
	}
	stored, err := f.stores.RecurringIncomes.Get(ctx, series.ID)
	if err != nil {
		t.Fatal(err)
	}
	check("template", stored.Template)
	revisions, err := f.stores.RecurringIncomes.ListRevisions(ctx, series.ID)
	if err != nil || len(revisions) != 1 {
		t.Fatalf("revisions = %v err=%v", revisions, err)
	}
	check("revision", revisions[0].Template)
	occurrence, err := f.stores.RecurringIncomes.GetOccurrence(ctx, series.ID, start)
	if err != nil || occurrence.Status != "pending" {
		t.Fatalf("occurrence = %+v err=%v", occurrence, err)
	}
	check("occurrence", occurrence.Template)
	if _, err = f.service.ConfirmIncomeOccurrence(ctx, f.payer, series.ID, start, domain.Income{}); err != nil {
		t.Fatalf("confirm after transfer: %v", err)
	}
}

func TestMemberTransferLeavesOversizedSharesEditable(t *testing.T) {
	f := newSharesFixture(t)
	ctx := context.Background()
	expense, err := f.service.CreateExpense(ctx, f.payer, f.expense(domain.MaxSplitShares, domain.MaxSplitShares))
	if err != nil {
		t.Fatal(err)
	}
	income, err := f.service.CreateGroupIncome(ctx, f.payer, domain.Income{
		GroupID: f.group.ID, Title: "Refund", AmountMinor: 500, Currency: domain.CurrencyTWD, EarnedBy: f.payer,
		ReceivedOn: f.service.Now(), SplitMode: domain.SplitShares,
		Splits: []*domain.IncomeSplit{
			{BaseSplit: domain.BaseSplit{UserID: f.payer, Shares: domain.MaxSplitShares}},
			{BaseSplit: domain.BaseSplit{UserID: f.other, Shares: domain.MaxSplitShares}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	f.transferOtherToPayer(t)

	storedExpense, err := f.stores.Expenses.ListSplits(ctx, expense.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertShares(t, storedExpense, map[string][2]int64{f.payer: {1, 1000}})
	storedIncome, err := f.stores.Incomes.ListSplits(ctx, income.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertShares(t, storedIncome, map[string][2]int64{f.payer: {1, 500}})

	update := *expense
	update.Title, update.RateMode, update.ExchangeRate, update.Splits = "Renamed", domain.RateManual, "31.5", storedExpense
	if _, err = f.service.UpdateExpense(ctx, f.payer, update); err != nil {
		t.Fatalf("expense is no longer editable: %v", err)
	}
}
