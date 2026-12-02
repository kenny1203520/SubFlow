package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"subflow/internal/domain"
)

func TestCreateInvitationFailuresAreAuditedWithoutEmail(t *testing.T) {
	collab, stores, ownerID, groupID := newTempMemberFixture(t)
	ctx := context.Background()
	if _, err := collab.CreateInvitation(ctx, ownerID, groupID, "not-an-email"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("expected invalid, got %v", err)
	}
	row := requireAuditRow(t, stores, "invitation.created", "failure", `"reason":"invalid_input"`)
	if row.GroupID != groupID || strings.Contains(row.Summary, "not-an-email") {
		t.Fatalf("unexpected invalid-email failure row %#v", row)
	}
	if _, err := collab.CreateInvitationBinding(ctx, ownerID, groupID, "bind@example.com", ownerID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected conflict binding a real user, got %v", err)
	}
	requireAuditRow(t, stores, "invitation.created", "failure", `"reason":"conflict"`)
	outsider := newRealUser(t, stores, "outsider@example.com")
	if _, err := collab.CreateInvitation(ctx, outsider, groupID, "guest@example.com"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected forbidden, got %v", err)
	}
	requireAuditRow(t, stores, "invitation.created", "failure", `"reason":"forbidden"`)
	if _, err := collab.CreateInvitation(ctx, ownerID, groupID, "guest@example.com"); err != nil {
		t.Fatal(err)
	}
	requireAuditRow(t, stores, "invitation.created", "success", `"email":"guest@example.com"`)
	if _, err := collab.CreateInvitation(ctx, ownerID, groupID, "guest@example.com"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected conflict for a duplicate pending invitation, got %v", err)
	}

	collab.Base.Stores.Audits = successAuditsDown{stores.Audits}
	_, err := collab.CreateInvitation(ctx, ownerID, groupID, "late@example.com")
	requireAuditUnavailable(t, err)
	if _, findErr := stores.Invitations.FindPending(ctx, groupID, "late@example.com"); findErr == nil {
		t.Fatal("invitation was kept although its success audit failed")
	}
	requireAuditRow(t, stores, "invitation.created", "failure", `"reason":"audit_unavailable"`)
	collab.Base.Stores.Audits = unavailableIncomeAudit{stores.Audits}
	_, err = collab.CreateInvitation(ctx, ownerID, groupID, "not-an-email")
	requireAuditUnavailable(t, err)
}

func TestCreateGroupRoleValidationFailuresAreAudited(t *testing.T) {
	f := newHistoricalFixture(t)
	ctx := context.Background()
	cases := []struct {
		name, reason string
		role         domain.Role
		want         error
	}{
		{"blank name", "invalid_input", domain.Role{GroupID: f.group.ID, Name: "  "}, domain.ErrInvalid},
		{"unknown permission", "invalid_input", domain.Role{GroupID: f.group.ID, Name: "Bad", Permissions: []string{"*"}}, domain.ErrInvalid},
		{"duplicate key", "conflict", domain.Role{GroupID: f.group.ID, Name: "Owner copy", Key: "owner"}, domain.ErrConflict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f.service.Stores.Audits = f.stores.Audits
			if _, err := f.service.CreateGroupRole(ctx, f.owner, tc.role); !errors.Is(err, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}
			if row := requireAuditRow(t, f.stores, "role.created", "failure", `"reason":"`+tc.reason+`"`); row.GroupID != f.group.ID {
				t.Fatalf("failure row lost its group: %#v", row)
			}
			f.service.Stores.Audits = unavailableIncomeAudit{f.stores.Audits}
			_, err := f.service.CreateGroupRole(ctx, f.owner, tc.role)
			requireAuditUnavailable(t, err)
		})
	}
	f.service.Stores.Audits = f.stores.Audits
	if _, err := f.service.CreateGroupRole(ctx, f.member, domain.Role{GroupID: f.group.ID, Name: "Billing"}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected forbidden, got %v", err)
	}
	requireAuditRow(t, f.stores, "role.created", "failure", `"reason":"missing_manage_permission"`)
	if _, err := f.service.CreateGroupRole(ctx, f.owner, domain.Role{GroupID: f.group.ID, Name: "Billing", Permissions: []string{"ledger.expenses.read"}}); err != nil {
		t.Fatal(err)
	}
	requireAuditRow(t, f.stores, "role.created", "success", `"name":"Billing"`)
}

func TestSystemRoleValidationFailuresAreAudited(t *testing.T) {
	f := newHistoricalFixture(t)
	ctx := context.Background()
	if _, err := f.service.CreateSystemRole(ctx, f.owner, domain.Role{Name: "Support"}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected forbidden, got %v", err)
	}
	requireAuditRow(t, f.stores, "system_role.created", "failure", `"reason":"missing_manage_permission"`)
	adminID := adminSystemRoleID(t, f)
	if err := f.stores.Users.SetSystemRole(ctx, f.owner, adminID); err != nil {
		t.Fatal(err)
	}
	support, err := f.service.CreateSystemRole(ctx, f.owner, domain.Role{Name: "Support", Permissions: []string{"system.audit.read"}})
	if err != nil {
		t.Fatal(err)
	}
	requireAuditRow(t, f.stores, "system_role.created", "success", `"name":"Support"`)

	createCases := []struct {
		reason string
		role   domain.Role
		want   error
	}{
		{"invalid_input", domain.Role{Name: ""}, domain.ErrInvalid},
		{"invalid_input", domain.Role{Name: "Wildcard", Permissions: []string{"*"}}, domain.ErrInvalid},
		{"conflict", domain.Role{Name: "Admin copy", Key: "admin"}, domain.ErrConflict},
	}
	for _, tc := range createCases {
		f.service.Stores.Audits = f.stores.Audits
		if _, err = f.service.CreateSystemRole(ctx, f.owner, tc.role); !errors.Is(err, tc.want) {
			t.Fatalf("expected %v for %#v, got %v", tc.want, tc.role, err)
		}
		requireAuditRow(t, f.stores, "system_role.created", "failure", `"reason":"`+tc.reason+`"`)
		f.service.Stores.Audits = unavailableIncomeAudit{f.stores.Audits}
		_, err = f.service.CreateSystemRole(ctx, f.owner, tc.role)
		requireAuditUnavailable(t, err)
	}

	updateCases := []struct {
		reason string
		role   domain.Role
		want   error
	}{
		{"invalid_input", domain.Role{ID: support.ID, Name: " ", Permissions: support.Permissions}, domain.ErrInvalid},
		{"invalid_input", domain.Role{ID: support.ID, Name: "Support", Permissions: []string{"*"}}, domain.ErrInvalid},
		{"protected_role", domain.Role{ID: adminID, Name: "Renamed"}, domain.ErrForbidden},
		{"not_found", domain.Role{ID: "missing-role", Name: "Ghost"}, domain.ErrNotFound},
	}
	for _, tc := range updateCases {
		f.service.Stores.Audits = f.stores.Audits
		if _, err = f.service.UpdateSystemRole(ctx, f.owner, tc.role); !errors.Is(err, tc.want) {
			t.Fatalf("expected %v for %#v, got %v", tc.want, tc.role, err)
		}
		if row := requireAuditRow(t, f.stores, "system_role.updated", "failure", `"reason":"`+tc.reason+`"`); row.ResourceID == "" {
			t.Fatalf("update failure row has no role id: %#v", row)
		}
		f.service.Stores.Audits = unavailableIncomeAudit{f.stores.Audits}
		_, err = f.service.UpdateSystemRole(ctx, f.owner, tc.role)
		requireAuditUnavailable(t, err)
	}
	f.service.Stores.Audits = f.stores.Audits
	if _, err = f.service.UpdateSystemRole(ctx, f.owner, domain.Role{ID: support.ID, Name: "Support desk", Permissions: support.Permissions}); err != nil {
		t.Fatal(err)
	}
	requireAuditRow(t, f.stores, "system_role.updated", "success", `Support desk`)
}

func TestTransferCreateValidationFailuresAreAudited(t *testing.T) {
	f := newMemberTransferFixture(t)
	ctx := context.Background()
	cases := []struct {
		action, reason string
		want           error
		run            func() error
	}{
		{"member_transfer.created", "invalid_input", domain.ErrInvalid, func() error {
			_, err := f.service.CreateMemberTransfer(ctx, f.ownerID, f.groupID, f.fromID, f.fromID)
			return err
		}},
		{"member_transfer.created", "invalid_input", domain.ErrInvalid, func() error {
			_, err := f.service.CreateMemberTransfer(ctx, f.ownerID, f.groupID, f.fromID, f.outsiderID)
			return err
		}},
		{"member_transfer.created", "forbidden", domain.ErrForbidden, func() error {
			_, err := f.service.CreateMemberTransfer(ctx, f.ownerID, f.groupID, f.ownerID, f.toID)
			return err
		}},
		{"ownership_transfer.created", "invalid_input", domain.ErrInvalid, func() error {
			_, err := f.service.CreateOwnershipTransfer(ctx, f.ownerID, f.groupID, f.ownerID)
			return err
		}},
		{"ownership_transfer.created", "invalid_input", domain.ErrInvalid, func() error {
			_, err := f.service.CreateOwnershipTransfer(ctx, f.ownerID, f.groupID, f.outsiderID)
			return err
		}},
		{"ownership_transfer.created", "not_found", domain.ErrNotFound, func() error {
			_, err := f.service.CreateOwnershipTransfer(ctx, f.ownerID, "missing-group", f.toID)
			return err
		}},
	}
	for _, tc := range cases {
		f.service.Stores.Audits = f.stores.Audits
		if err := tc.run(); !errors.Is(err, tc.want) {
			t.Fatalf("%s: expected %v, got %v", tc.action, tc.want, err)
		}
		requireAuditRow(t, f.stores, tc.action, "failure", `"reason":"`+tc.reason+`"`)
		f.service.Stores.Audits = unavailableIncomeAudit{f.stores.Audits}
		requireAuditUnavailable(t, tc.run())
	}

	f.service.Stores.Audits = f.stores.Audits
	if _, err := f.service.CreateMemberTransfer(ctx, f.ownerID, f.groupID, f.fromID, f.toID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.CreateMemberTransfer(ctx, f.ownerID, f.groupID, f.fromID, f.toID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected conflict for a second pending member transfer, got %v", err)
	}
	requireAuditRow(t, f.stores, "member_transfer.created", "failure", `"reason":"conflict"`)
	f.service.Stores.Audits = successAuditsDown{f.stores.Audits}
	_, err := f.service.CreateOwnershipTransfer(ctx, f.ownerID, f.groupID, f.toID)
	requireAuditUnavailable(t, err)
	if pending, findErr := f.stores.OwnershipTransfers.FindPending(ctx, f.groupID); findErr == nil && pending != nil {
		t.Fatal("ownership transfer was kept although its success audit failed")
	}
	requireAuditRow(t, f.stores, "ownership_transfer.created", "failure", `"reason":"audit_unavailable"`)
}
