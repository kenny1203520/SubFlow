package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"subflow/internal/domain"
	"subflow/internal/ports"
)

func ledgerSubscription(f memberTransferFixture) domain.Subscription {
	return domain.Subscription{
		GroupID: f.groupID, Name: "Shared Netflix", AmountMinor: 39900, Currency: domain.CurrencyTWD, BaseCurrency: domain.CurrencyTWD,
		BillingCycle: domain.BillingMonthly, StartsOn: time.Now().UTC().AddDate(0, 1, 0).Truncate(24 * time.Hour),
		Status: domain.SubscriptionActive, PaidBy: f.ownerID,
	}
}

func ledgerExpense(f memberTransferFixture) domain.Expense {
	return domain.Expense{GroupID: f.groupID, Title: "Groceries", AmountMinor: 10000, Currency: domain.CurrencyTWD, PaidBy: f.ownerID, IncurredOn: time.Now().UTC()}
}

func subscriptionCount(t *testing.T, f memberTransferFixture) int {
	t.Helper()
	page, err := f.stores.Subscriptions.List(context.Background(), f.groupID, ports.PageRequest{Page: 1, PerPage: 100})
	if err != nil {
		t.Fatal(err)
	}
	return len(page.Items)
}

func expenseCount(t *testing.T, f memberTransferFixture) int {
	t.Helper()
	page, err := f.stores.Expenses.List(context.Background(), f.groupID, ports.PageRequest{Page: 1, PerPage: 100})
	if err != nil {
		t.Fatal(err)
	}
	return len(page.Items)
}

func TestCreateSubscriptionSuccessAuditsCommitWithWrite(t *testing.T) {
	f := newMemberTransferFixture(t)
	created, err := f.service.CreateSubscription(context.Background(), f.ownerID, ledgerSubscription(f))
	if err != nil {
		t.Fatal(err)
	}
	if row := requireAuditRow(t, f.stores, "subscription.created", "success", `"name":"Shared Netflix"`); row.ResourceID != created.ID {
		t.Fatalf("unexpected row %#v", row)
	}
	requireAuditRow(t, f.stores, "subscription.version_created", "success", `"scope":"future"`)
}

func TestCreateSubscriptionFailureIsAuditedAndRollsBackWhenSuccessAuditUnavailable(t *testing.T) {
	f := newMemberTransferFixture(t)
	ctx := context.Background()
	if _, err := f.service.CreateSubscription(ctx, f.outsiderID, ledgerSubscription(f)); err == nil {
		t.Fatal("outsider created a group subscription")
	}
	requireAuditRow(t, f.stores, "subscription.created", "failure", `"reason":"`)
	f.service.Stores.Audits = successAuditsDown{f.stores.Audits}
	_, err := f.service.CreateSubscription(ctx, f.ownerID, ledgerSubscription(f))
	requireAuditUnavailable(t, err)
	if subscriptionCount(t, f) != 0 {
		t.Fatal("subscription was kept although its audit failed")
	}
	requireAuditRow(t, f.stores, "subscription.created", "failure", `"reason":"audit_unavailable"`)
	f.service.Stores.Audits = unavailableIncomeAudit{f.stores.Audits}
	_, err = f.service.CreateSubscription(ctx, f.outsiderID, ledgerSubscription(f))
	requireAuditUnavailable(t, err)
}

func TestStopAndResumeSubscriptionAuditsCommitWithWriteAndFailuresAreAudited(t *testing.T) {
	f := newMemberTransferFixture(t)
	ctx := context.Background()
	created, err := f.service.CreateSubscription(ctx, f.ownerID, ledgerSubscription(f))
	if err != nil {
		t.Fatal(err)
	}
	endsOn := created.NextBilling.Format("2006-01-02")
	f.service.Stores.Audits = successAuditsDown{f.stores.Audits}
	_, err = f.service.StopSubscription(ctx, f.ownerID, created.ID, endsOn)
	requireAuditUnavailable(t, err)
	stored, err := f.stores.Subscriptions.Get(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.EndsOn != nil {
		t.Fatal("stop was kept although its audit failed")
	}
	f.service.Stores.Audits = f.stores.Audits
	if _, err = f.service.StopSubscription(ctx, f.ownerID, created.ID, endsOn); err != nil {
		t.Fatal(err)
	}
	requireAuditRow(t, f.stores, "subscription.stop_scheduled", "success", `"ends_on":"`+endsOn+`"`)

	if _, err = f.service.ResumeSubscription(ctx, f.outsiderID, created.ID); err == nil {
		t.Fatal("outsider resumed a group subscription")
	}
	requireAuditRow(t, f.stores, "subscription.stop_cancelled", "failure", `"reason":"`)
	f.service.Stores.Audits = successAuditsDown{f.stores.Audits}
	_, err = f.service.ResumeSubscription(ctx, f.ownerID, created.ID)
	requireAuditUnavailable(t, err)
	if stored, err = f.stores.Subscriptions.Get(ctx, created.ID); err != nil || stored.EndsOn == nil {
		t.Fatalf("resume was kept although its audit failed: %v", err)
	}
	f.service.Stores.Audits = f.stores.Audits
	if _, err = f.service.ResumeSubscription(ctx, f.ownerID, created.ID); err != nil {
		t.Fatal(err)
	}
	requireAuditRow(t, f.stores, "subscription.stop_cancelled", "success", `"name":"Shared Netflix"`)
}

func TestUpdateSubscriptionRollsBackWhenSuccessAuditUnavailable(t *testing.T) {
	f := newMemberTransferFixture(t)
	ctx := context.Background()
	created, err := f.service.CreateSubscription(ctx, f.ownerID, ledgerSubscription(f))
	if err != nil {
		t.Fatal(err)
	}
	changed := *created
	changed.Name = "Renamed"
	changed.Splits = nil
	f.service.Stores.Audits = successAuditsDown{f.stores.Audits}
	_, err = f.service.UpdateSubscription(ctx, f.ownerID, changed)
	requireAuditUnavailable(t, err)
	stored, err := f.stores.Subscriptions.Get(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Name != "Shared Netflix" {
		t.Fatal("subscription update was kept although its audit failed")
	}
	requireAuditRow(t, f.stores, "subscription.updated", "failure", `"reason":"audit_unavailable"`)
}

func TestCreateExpenseSuccessAuditCommitsWithWriteAndFailureIsAudited(t *testing.T) {
	f := newMemberTransferFixture(t)
	ctx := context.Background()
	invalid := ledgerExpense(f)
	invalid.Title = " "
	if _, err := f.service.CreateExpense(ctx, f.ownerID, invalid); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("expected invalid, got %v", err)
	}
	requireAuditRow(t, f.stores, "expense.created", "failure", `"reason":"invalid_input"`)
	f.service.Stores.Audits = successAuditsDown{f.stores.Audits}
	_, err := f.service.CreateExpense(ctx, f.ownerID, ledgerExpense(f))
	requireAuditUnavailable(t, err)
	if expenseCount(t, f) != 0 {
		t.Fatal("expense was kept although its audit failed")
	}
	f.service.Stores.Audits = f.stores.Audits
	created, err := f.service.CreateExpense(ctx, f.ownerID, ledgerExpense(f))
	if err != nil {
		t.Fatal(err)
	}
	if row := requireAuditRow(t, f.stores, "expense.created", "success", `"title":"Groceries"`); row.ResourceID != created.ID {
		t.Fatalf("unexpected row %#v", row)
	}
}

func TestUpdateExpenseRollsBackWhenSuccessAuditUnavailable(t *testing.T) {
	f := newMemberTransferFixture(t)
	ctx := context.Background()
	created, err := f.service.CreateExpense(ctx, f.ownerID, ledgerExpense(f))
	if err != nil {
		t.Fatal(err)
	}
	changed := *created
	changed.Title = "Renamed"
	f.service.Stores.Audits = successAuditsDown{f.stores.Audits}
	_, err = f.service.UpdateExpense(ctx, f.ownerID, changed)
	requireAuditUnavailable(t, err)
	stored, err := f.stores.Expenses.Get(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Title != "Groceries" {
		t.Fatal("expense update was kept although its audit failed")
	}
	requireAuditRow(t, f.stores, "expense.updated", "failure", `"reason":"audit_unavailable"`)
}
