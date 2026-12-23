package application_test

import (
	"context"
	"errors"
	"testing"

	"subflow/internal/domain"
	"subflow/internal/ports"
)

func memberCount(t *testing.T, f memberTransferFixture) int {
	t.Helper()
	page, err := f.stores.Memberships.List(context.Background(), f.groupID, ports.PageRequest{Page: 1, PerPage: 100})
	if err != nil {
		t.Fatal(err)
	}
	return len(page.Items)
}

func groupCount(t *testing.T, f memberTransferFixture, userID string) int {
	t.Helper()
	page, err := f.stores.Groups.ListForUser(context.Background(), userID, ports.PageRequest{Page: 1, PerPage: 100})
	if err != nil {
		t.Fatal(err)
	}
	return len(page.Items)
}

func TestRequestFailureForUnknownGroupIsSystemScoped(t *testing.T) {
	f := newMemberTransferFixture(t)
	ctx := context.Background()
	if err := f.service.RecordRequestFailure(ctx, f.ownerID, "missing-group", "expense.created", "expense", ""); !errors.Is(err, domain.ErrInvalid) || errors.Is(err, domain.ErrAuditUnavailable) {
		t.Fatalf("expected plain invalid, got %v", err)
	}
	row := requireAuditRow(t, f.stores, "expense.created", "failure", `"group_id":"missing-group"`)
	if row.GroupID != "" {
		t.Fatalf("unknown group leaked into group scope: %#v", row)
	}
	if err := f.service.RecordRequestFailure(ctx, f.ownerID, f.groupID, "expense.created", "expense", ""); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal(err)
	}
	for _, row := range auditRows(t, f.stores, "expense.created", "failure") {
		if row.GroupID == f.groupID {
			return
		}
	}
	t.Fatal("known group failure was not group scoped")
}

func TestCreateGroupSuccessAuditCommitsWithWrite(t *testing.T) {
	f := newMemberTransferFixture(t)
	created, err := f.service.CreateGroup(context.Background(), f.outsiderID, domain.Group{Name: "Trip", Currency: domain.CurrencyTWD})
	if err != nil {
		t.Fatal(err)
	}
	row := requireAuditRow(t, f.stores, "group.created", "success", `"name":"Trip"`)
	if row.GroupID != created.ID || row.ActorID != f.outsiderID {
		t.Fatalf("unexpected success row %#v", row)
	}
}

func TestCreateGroupFailureIsAudited(t *testing.T) {
	f := newMemberTransferFixture(t)
	if _, err := f.service.CreateGroup(context.Background(), f.outsiderID, domain.Group{Name: " ", Currency: domain.CurrencyTWD}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("expected invalid, got %v", err)
	}
	requireAuditRow(t, f.stores, "group.created", "failure", `"reason":"invalid_input"`)
}

func TestCreateGroupRollsBackWhenSuccessAuditUnavailable(t *testing.T) {
	f := newMemberTransferFixture(t)
	f.service.Stores.Audits = successAuditsDown{f.stores.Audits}
	_, err := f.service.CreateGroup(context.Background(), f.outsiderID, domain.Group{Name: "Trip", Currency: domain.CurrencyTWD})
	requireAuditUnavailable(t, err)
	if groupCount(t, f, f.outsiderID) != 0 {
		t.Fatal("group was kept although its audit failed")
	}
	requireAuditRow(t, f.stores, "group.created", "failure", `"reason":"audit_unavailable"`)
}

func TestCreateGroupReturnsAuditUnavailableWhenFailureAuditUnavailable(t *testing.T) {
	f := newMemberTransferFixture(t)
	f.service.Stores.Audits = unavailableIncomeAudit{f.stores.Audits}
	_, err := f.service.CreateGroup(context.Background(), f.outsiderID, domain.Group{Name: "", Currency: domain.CurrencyTWD})
	requireAuditUnavailable(t, err)
	if !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("original cause lost: %v", err)
	}
}

func TestUpdateGroupFailureIsAuditedAndSuccessRollsBackWithoutAudit(t *testing.T) {
	f := newMemberTransferFixture(t)
	ctx := context.Background()
	if _, err := f.service.UpdateGroup(ctx, f.outsiderID, domain.Group{ID: f.groupID, Name: "Hijack", Currency: domain.CurrencyTWD}); err == nil {
		t.Fatal("outsider updated the group")
	}
	requireAuditRow(t, f.stores, "group.updated", "failure", `"reason":"`)
	if _, err := f.service.UpdateGroup(ctx, f.ownerID, domain.Group{ID: f.groupID, Name: "", Currency: domain.CurrencyTWD}); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("expected invalid, got %v", err)
	}
	requireAuditRow(t, f.stores, "group.updated", "failure", `"reason":"invalid_input"`)
	f.service.Stores.Audits = successAuditsDown{f.stores.Audits}
	_, err := f.service.UpdateGroup(ctx, f.ownerID, domain.Group{ID: f.groupID, Name: "Renamed", Currency: domain.CurrencyTWD})
	requireAuditUnavailable(t, err)
	group, err := f.stores.Groups.Get(ctx, f.groupID)
	if err != nil {
		t.Fatal(err)
	}
	if group.Name == "Renamed" {
		t.Fatal("group rename was kept although its audit failed")
	}
}

func TestDeleteGroupSuccessAuditCommitsWithWriteInSystemScope(t *testing.T) {
	f := newMemberTransferFixture(t)
	if err := f.service.DeleteGroup(context.Background(), f.ownerID, f.groupID); err != nil {
		t.Fatal(err)
	}
	row := requireAuditRow(t, f.stores, "group.deleted", "success", `"name":"Member Transfer Group"`)
	if row.GroupID != "" || row.ResourceID != f.groupID {
		t.Fatalf("unexpected success row %#v", row)
	}
}

func TestDeleteGroupFailureIsAuditedAndRollsBackWhenSuccessAuditUnavailable(t *testing.T) {
	f := newMemberTransferFixture(t)
	ctx := context.Background()
	if err := f.service.DeleteGroup(ctx, f.fromID, f.groupID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected forbidden, got %v", err)
	}
	requireAuditRow(t, f.stores, "group.deleted", "failure", `"reason":"forbidden"`)
	f.service.Stores.Audits = successAuditsDown{f.stores.Audits}
	requireAuditUnavailable(t, f.service.DeleteGroup(ctx, f.ownerID, f.groupID))
	if _, err := f.stores.Groups.Get(ctx, f.groupID); err != nil {
		t.Fatalf("group deletion was kept although its audit failed: %v", err)
	}
}

func TestRemoveMemberAuditsSuccessFailureAndRollsBackWithoutAudit(t *testing.T) {
	f := newMemberTransferFixture(t)
	ctx := context.Background()
	if err := f.service.RemoveMember(ctx, f.outsiderID, f.groupID, f.fromID); err == nil {
		t.Fatal("outsider removed a member")
	}
	requireAuditRow(t, f.stores, "member.removed", "failure", `"reason":"`)
	before := memberCount(t, f)
	f.service.Stores.Audits = successAuditsDown{f.stores.Audits}
	requireAuditUnavailable(t, f.service.RemoveMember(ctx, f.ownerID, f.groupID, f.fromID))
	if memberCount(t, f) != before {
		t.Fatal("member removal was kept although its audit failed")
	}
	f.service.Stores.Audits = f.stores.Audits
	if err := f.service.RemoveMember(ctx, f.ownerID, f.groupID, f.fromID); err != nil {
		t.Fatal(err)
	}
	requireAuditRow(t, f.stores, "member.removed", "success", `"role":"member"`)
}

func TestCreateTempMemberAuditsSuccessFailureAndRollsBackWithoutAudit(t *testing.T) {
	f := newMemberTransferFixture(t)
	ctx := context.Background()
	if _, err := f.service.CreateTempMember(ctx, f.ownerID, f.groupID, "  "); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("expected invalid, got %v", err)
	}
	requireAuditRow(t, f.stores, "temp_member.created", "failure", `"reason":"invalid_input"`)
	before := memberCount(t, f)
	f.service.Stores.Audits = successAuditsDown{f.stores.Audits}
	_, err := f.service.CreateTempMember(ctx, f.ownerID, f.groupID, "Guest")
	requireAuditUnavailable(t, err)
	if memberCount(t, f) != before {
		t.Fatal("temp member was kept although its audit failed")
	}
	f.service.Stores.Audits = f.stores.Audits
	if _, err = f.service.CreateTempMember(ctx, f.ownerID, f.groupID, "Guest"); err != nil {
		t.Fatal(err)
	}
	requireAuditRow(t, f.stores, "temp_member.created", "success", `"name":"Guest"`)
}
