package application_test

import (
	"context"
	"errors"
	"testing"

	"subflow/internal/domain"
)

func TestExpensePayerMustBeAGroupMember(t *testing.T) {
	f := newSharesFixture(t)
	ctx := context.Background()
	input := domain.Expense{GroupID: f.group.ID, Title: "x", AmountMinor: 100, Currency: domain.CurrencyTWD, IncurredOn: f.service.Now(), SplitMode: domain.SplitEqual, Splits: []*domain.ExpenseSplit{{BaseSplit: domain.BaseSplit{UserID: f.payer}}}}
	bad := input
	bad.PaidBy = "doesnotexist000"
	if _, err := f.service.CreateExpense(ctx, f.payer, bad); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("create with a non-member payer = %v", err)
	}
	created, err := f.service.CreateExpense(ctx, f.payer, input)
	if err != nil {
		t.Fatal(err)
	}
	changed := *created
	changed.PaidBy = "doesnotexist000"
	if _, err := f.service.UpdateExpense(ctx, f.payer, changed); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("update to a non-member payer = %v", err)
	}
	// A payer who has since left the group stays editable.
	theirs := input
	theirs.PaidBy = f.other
	created, err = f.service.CreateExpense(ctx, f.payer, theirs)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.RemoveMember(ctx, f.payer, f.group.ID, f.other); err != nil {
		t.Fatal(err)
	}
	created.Title = "renamed"
	if _, err := f.service.UpdateExpense(ctx, f.payer, *created); err != nil {
		t.Fatalf("update keeping a former payer = %v", err)
	}
	if len(f.audits(t, "expense.created", "failure")) == 0 || len(f.audits(t, "expense.updated", "failure")) == 0 {
		t.Fatal("the refusals are not audited")
	}
}
