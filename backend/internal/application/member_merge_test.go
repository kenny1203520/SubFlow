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
