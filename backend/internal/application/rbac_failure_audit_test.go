package application_test

import (
	"context"
	"errors"
	"testing"

	"subflow/internal/domain"
)

type auditedCase struct {
	name, action, reason string
	want                 error
	run                  func() error
}

// runAuditedCases checks that every rejected call writes one failure row with
// its reason, and that the call fails closed when that row cannot be written.
func runAuditedCases(t *testing.T, f *historicalFixture, groupID string, cases []auditedCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f.service.Stores.Audits = f.stores.Audits
			if err := tc.run(); !errors.Is(err, tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, err)
			}
			row := requireAuditRow(t, f.stores, tc.action, "failure", `"reason":"`+tc.reason+`"`)
			if row.GroupID != groupID {
				t.Fatalf("failure row group = %q, want %q: %#v", row.GroupID, groupID, row)
			}
			f.service.Stores.Audits = unavailableIncomeAudit{f.stores.Audits}
			requireAuditUnavailable(t, tc.run())
		})
	}
	f.service.Stores.Audits = f.stores.Audits
}

func groupRoleIDByKey(t *testing.T, f *historicalFixture, key string) string {
	t.Helper()
	roles, err := f.stores.Roles.List(context.Background(), "group", f.group.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range roles {
		if role.Key == key {
			return role.ID
		}
	}
	t.Fatalf("missing seeded group role %q", key)
	return ""
}

func TestGroupRoleMutationFailuresAreAudited(t *testing.T) {
	f := newHistoricalFixture(t)
	ctx := context.Background()
	ownerRole := groupRoleIDByKey(t, f, "owner")
	memberRole := groupRoleIDByKey(t, f, "member")
	billing, err := f.service.CreateGroupRole(ctx, f.owner, domain.Role{GroupID: f.group.ID, Name: "Billing", Permissions: []string{"ledger.expenses.read"}})
	if err != nil {
		t.Fatal(err)
	}
	update := func(actor string, role domain.Role) func() error {
		return func() error { _, err := f.service.UpdateGroupRole(ctx, actor, role); return err }
	}
	runAuditedCases(t, f, f.group.ID, []auditedCase{
		{"update by member", "role.updated", "missing_manage_permission", domain.ErrForbidden, update(f.member, domain.Role{ID: billing.ID, Name: "Billing"})},
		{"update protected", "role.updated", "protected_role", domain.ErrForbidden, update(f.owner, domain.Role{ID: ownerRole, Name: "Boss"})},
		{"update wildcard", "role.updated", "invalid_input", domain.ErrInvalid, update(f.owner, domain.Role{ID: billing.ID, Name: "Billing", Permissions: []string{"*"}})},
		{"update blank name", "role.updated", "invalid_input", domain.ErrInvalid, update(f.owner, domain.Role{ID: billing.ID, Name: " "})},
		{"assign by member", "role.assigned", "missing_manage_permission", domain.ErrForbidden, func() error { return f.service.AssignGroupRole(ctx, f.member, f.group.ID, f.member, billing.ID) }},
		{"assign owner role", "role.assigned", "owner_role_reserved", domain.ErrForbidden, func() error { return f.service.AssignGroupRole(ctx, f.owner, f.group.ID, f.member, ownerRole) }},
		{"assign to owner", "role.assigned", "target_is_owner", domain.ErrForbidden, func() error { return f.service.AssignGroupRole(ctx, f.owner, f.group.ID, f.owner, billing.ID) }},
		{"assign missing role", "role.assigned", "not_found", domain.ErrNotFound, func() error { return f.service.AssignGroupRole(ctx, f.owner, f.group.ID, f.member, "missing-role") }},
		{"delete by member", "role.deleted", "missing_manage_permission", domain.ErrForbidden, func() error { return f.service.DeleteGroupRole(ctx, f.member, billing.ID) }},
		{"delete protected", "role.deleted", "protected_role", domain.ErrForbidden, func() error { return f.service.DeleteGroupRole(ctx, f.owner, memberRole) }},
	})
	runAuditedCases(t, f, "", []auditedCase{
		{"update missing", "role.updated", "not_found", domain.ErrNotFound, update(f.owner, domain.Role{ID: "missing-role", Name: "Ghost"})},
		{"delete missing", "role.deleted", "not_found", domain.ErrNotFound, func() error { return f.service.DeleteGroupRole(ctx, f.owner, "missing-role") }},
	})

	if err = f.service.AssignGroupRole(ctx, f.owner, f.group.ID, f.member, billing.ID); err != nil {
		t.Fatal(err)
	}
	requireAuditRow(t, f.stores, "role.assigned", "success", `"role":"Billing"`)
	runAuditedCases(t, f, f.group.ID, []auditedCase{
		{"delete in use", "role.deleted", "role_in_use", domain.ErrConflict, func() error { return f.service.DeleteGroupRole(ctx, f.owner, billing.ID) }},
	})
	if err = f.service.AssignGroupRole(ctx, f.owner, f.group.ID, f.member, memberRole); err != nil {
		t.Fatal(err)
	}

	f.service.Stores.Audits = successAuditsDown{f.stores.Audits}
	requireAuditUnavailable(t, f.service.DeleteGroupRole(ctx, f.owner, billing.ID))
	if _, err = f.stores.Roles.Get(ctx, "group", billing.ID); err != nil {
		t.Fatalf("role was deleted although its success audit failed: %v", err)
	}
	requireAuditRow(t, f.stores, "role.deleted", "failure", `"reason":"audit_unavailable"`)
	f.service.Stores.Audits = f.stores.Audits
	if err = f.service.DeleteGroupRole(ctx, f.owner, billing.ID); err != nil {
		t.Fatal(err)
	}
	requireAuditRow(t, f.stores, "role.deleted", "success", `"name":"Billing"`)
}

func TestSystemRoleDeleteAndAssignFailuresAreAudited(t *testing.T) {
	f := newHistoricalFixture(t)
	ctx := context.Background()
	adminID := adminSystemRoleID(t, f)
	runAuditedCases(t, f, "", []auditedCase{
		{"delete without permission", "system_role.deleted", "missing_manage_permission", domain.ErrForbidden, func() error { return f.service.DeleteSystemRole(ctx, f.owner, adminID) }},
		{"assign without permission", "system_role.assigned", "missing_assign_permission", domain.ErrForbidden, func() error { return f.service.AssignSystemRole(ctx, f.owner, f.member, adminID) }},
	})
	if err := f.stores.Users.SetSystemRole(ctx, f.owner, adminID); err != nil {
		t.Fatal(err)
	}
	support, err := f.service.CreateSystemRole(ctx, f.owner, domain.Role{Name: "Support", Permissions: []string{"system.audit.read"}})
	if err != nil {
		t.Fatal(err)
	}
	runAuditedCases(t, f, "", []auditedCase{
		{"delete protected", "system_role.deleted", "protected_role", domain.ErrForbidden, func() error { return f.service.DeleteSystemRole(ctx, f.owner, adminID) }},
		{"delete missing", "system_role.deleted", "not_found", domain.ErrNotFound, func() error { return f.service.DeleteSystemRole(ctx, f.owner, "missing-role") }},
		{"assign missing role", "system_role.assigned", "not_found", domain.ErrNotFound, func() error { return f.service.AssignSystemRole(ctx, f.owner, f.member, "missing-role") }},
		{"assign missing user", "system_role.assigned", "not_found", domain.ErrNotFound, func() error { return f.service.AssignSystemRole(ctx, f.owner, "missing-user", support.ID) }},
	})

	f.service.Stores.Audits = successAuditsDown{f.stores.Audits}
	requireAuditUnavailable(t, f.service.AssignSystemRole(ctx, f.owner, f.member, support.ID))
	if member, getErr := f.stores.Users.Get(ctx, f.member); getErr != nil || member.SystemRoleID == support.ID {
		t.Fatalf("role was assigned although its success audit failed: %#v %v", member, getErr)
	}
	requireAuditRow(t, f.stores, "system_role.assigned", "failure", `"reason":"audit_unavailable"`)
	f.service.Stores.Audits = f.stores.Audits
	if err = f.service.AssignSystemRole(ctx, f.owner, f.member, support.ID); err != nil {
		t.Fatal(err)
	}
	requireAuditRow(t, f.stores, "system_role.assigned", "success", `"role":"Support"`)
	if err = f.service.AssignSystemRole(ctx, f.owner, f.member, adminID); err != nil {
		t.Fatal(err)
	}
	if err = f.service.DeleteSystemRole(ctx, f.owner, support.ID); err != nil {
		t.Fatal(err)
	}
	requireAuditRow(t, f.stores, "system_role.deleted", "success", `"name":"Support"`)
}
