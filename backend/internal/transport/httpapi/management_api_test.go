package httpapi_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"subflow/internal/domain"
	"subflow/internal/ports"
)

func apiAuditRows(t *testing.T, f *apiFixture, action, outcome string) []domain.AuditLog {
	t.Helper()
	logs, err := f.stores.Audits.List(context.Background(), "", ports.AuditQuery{PageRequest: ports.PageRequest{Page: 1, PerPage: 100}, Action: action, Outcome: outcome})
	if err != nil {
		t.Fatal(err)
	}
	return logs.Items
}

// call drives one request through the real router as user and checks the
// status and that the body contains content.
func (f *apiFixture) call(t *testing.T, user *core.Record, method, url, body string, status int, content ...string) {
	t.Helper()
	headers := map[string]string{"Content-Type": "application/json"}
	if user != nil {
		headers["Authorization"] = f.token(t, user)
	}
	scenario := &tests.ApiScenario{
		Name: method + " " + url, Method: method, URL: url, Headers: headers,
		TestAppFactory: f.factory(), BeforeTestFunc: f.beforeTest(), DisableTestAppCleanup: true,
		ExpectedStatus: status, ExpectedContent: content,
	}
	if body != "" {
		scenario.Body = strings.NewReader(body)
	}
	if len(content) == 0 {
		scenario.NotExpectedContent = []string{`"error"`}
	}
	scenario.Test(t)
}

func (f *apiFixture) addMember(t *testing.T, groupID, userID string) {
	t.Helper()
	if err := f.stores.Memberships.Create(context.Background(), &domain.Membership{GroupID: groupID, UserID: userID, Role: domain.RoleMember}); err != nil {
		t.Fatal(err)
	}
}

func (f *apiFixture) roleID(t *testing.T, scope, groupID, name string) string {
	t.Helper()
	roles, err := f.stores.Roles.List(context.Background(), scope, groupID)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range roles {
		if role.Name == name || role.Key == name {
			return role.ID
		}
	}
	t.Fatalf("role %q not found in %#v", name, roles)
	return ""
}

func TestGroupRoleEndpointsAuditOutcomes(t *testing.T) {
	f := newAPITestApp(t)
	owner := f.createUser(t, "roles-owner@example.com")
	member := f.createUser(t, "roles-member@example.com")
	group := f.seedGroup(t, owner.Id, member.Id)
	roles := "/api/subflow/v1/groups/" + group.ID + "/roles"

	f.call(t, member, http.MethodPost, roles, `{"name":"Billing"}`, http.StatusForbidden, `"code":"forbidden"`)
	apiAuditRow(t, f, "role.created", "failure", `"reason":"missing_manage_permission"`)
	f.call(t, owner, http.MethodPost, roles, `{"name":"  "}`, http.StatusBadRequest, `"code":"invalid_request"`)
	apiAuditRow(t, f, "role.created", "failure", `"reason":"invalid_input"`)
	f.call(t, owner, http.MethodPost, roles, `{"name":"Owner copy","key":"owner"}`, http.StatusConflict, `"code":"conflict"`)
	apiAuditRow(t, f, "role.created", "failure", `"reason":"conflict"`)
	f.call(t, owner, http.MethodPost, roles, `{"name":"Billing","permissions":["ledger.expenses.read"]}`, http.StatusCreated, `"name":"Billing"`)
	apiAuditRow(t, f, "role.created", "success", `"name":"Billing"`)
	billing := f.roleID(t, "group", group.ID, "Billing")

	f.call(t, owner, http.MethodPatch, roles+"/"+billing, `{"name":"Billing team","permissions":["ledger.expenses.read"]}`, http.StatusOK, `"name":"Billing team"`)
	apiAuditRow(t, f, "role.updated", "success", "Billing team")
	f.call(t, owner, http.MethodPut, "/api/subflow/v1/groups/"+group.ID+"/members/"+member.Id+"/role", `{"roleId":"`+billing+`"}`, http.StatusOK, `"deleted":true`)
	apiAuditRow(t, f, "role.assigned", "success", "Billing team")
	f.call(t, owner, http.MethodDelete, roles+"/"+billing, "", http.StatusConflict, `"code":"conflict"`)

	f.call(t, owner, http.MethodPost, roles, `{"name":"Temporary","permissions":["ledger.expenses.read"]}`, http.StatusCreated)
	f.call(t, owner, http.MethodDelete, roles+"/"+f.roleID(t, "group", group.ID, "Temporary"), "", http.StatusOK, `"deleted":true`)
	apiAuditRow(t, f, "role.deleted", "success", `"name":"Temporary"`)
}

func TestSystemRoleEndpointsAuditOutcomes(t *testing.T) {
	f := newAPITestApp(t)
	admin := f.createUser(t, "system-admin@example.com")
	user := f.createUser(t, "system-user@example.com")
	f.assignSystemAdmin(t, admin)
	roles := "/api/subflow/v1/system/roles"

	f.call(t, user, http.MethodPost, roles, `{"name":"Support"}`, http.StatusForbidden, `"code":"forbidden"`)
	apiAuditRow(t, f, "system_role.created", "failure", `"reason":"missing_manage_permission"`)
	f.call(t, admin, http.MethodPost, roles, `{"name":"Wildcard","permissions":["*"]}`, http.StatusBadRequest, `"code":"invalid_request"`)
	apiAuditRow(t, f, "system_role.created", "failure", `"reason":"invalid_input"`)
	f.call(t, admin, http.MethodPost, roles, `{"name":"Support","permissions":["system.audit.read"]}`, http.StatusCreated, `"name":"Support"`)
	apiAuditRow(t, f, "system_role.created", "success", `"name":"Support"`)
	support := f.roleID(t, "system", "", "Support")

	f.call(t, admin, http.MethodPatch, roles+"/"+f.roleID(t, "system", "", "admin"), `{"name":"Renamed"}`, http.StatusForbidden, `"code":"forbidden"`)
	apiAuditRow(t, f, "system_role.updated", "failure", `"reason":"protected_role"`)
	f.call(t, admin, http.MethodPatch, roles+"/"+support, `{"name":" ","permissions":["system.audit.read"]}`, http.StatusBadRequest, `"code":"invalid_request"`)
	apiAuditRow(t, f, "system_role.updated", "failure", `"reason":"invalid_input"`)
	f.call(t, admin, http.MethodPatch, roles+"/"+support, `{"name":"Support desk","permissions":["system.audit.read"]}`, http.StatusOK, `"name":"Support desk"`)
	apiAuditRow(t, f, "system_role.updated", "success", "Support desk")

	f.call(t, admin, http.MethodPut, "/api/subflow/v1/system/users/"+user.Id+"/role", `{"roleId":"`+support+`"}`, http.StatusOK, `"deleted":true`)
	apiAuditRow(t, f, "system_role.assigned", "success", "Support desk")
	f.call(t, admin, http.MethodPost, roles, `{"name":"Temporary","permissions":["system.audit.read"]}`, http.StatusCreated)
	f.call(t, admin, http.MethodDelete, roles+"/"+f.roleID(t, "system", "", "Temporary"), "", http.StatusOK, `"deleted":true`)
	apiAuditRow(t, f, "system_role.deleted", "success", `"name":"Temporary"`)
}

func TestTransferEndpointsAuditOutcomes(t *testing.T) {
	f := newAPITestApp(t)
	ctx := context.Background()
	owner := f.createUser(t, "transfer-owner@example.com")
	from := f.createUser(t, "transfer-from@example.com")
	to := f.createUser(t, "transfer-to@example.com")
	group := f.seedGroup(t, owner.Id, from.Id)
	f.addMember(t, group.ID, to.Id)
	g := "/api/subflow/v1/groups/" + group.ID

	f.call(t, owner, http.MethodPost, g+"/member-transfers", `{"fromUserId":"`+from.Id+`","toUserId":"`+from.Id+`"}`, http.StatusBadRequest, `"code":"invalid_request"`)
	apiAuditRow(t, f, "member_transfer.created", "failure", `"reason":"invalid_input"`)
	f.call(t, owner, http.MethodPost, g+"/member-transfers", `{"fromUserId":"`+from.Id+`","toUserId":"`+to.Id+`"}`, http.StatusCreated)
	apiAuditRow(t, f, "member_transfer.created", "success", to.Id)
	f.call(t, owner, http.MethodPost, g+"/member-transfers", `{"fromUserId":"`+from.Id+`","toUserId":"`+to.Id+`"}`, http.StatusConflict, `"code":"conflict"`)
	apiAuditRow(t, f, "member_transfer.created", "failure", `"reason":"conflict"`)
	memberTransfer, err := f.stores.MemberTransfers.FindPendingByFromUser(ctx, group.ID, from.Id)
	if err != nil {
		t.Fatal(err)
	}
	f.call(t, owner, http.MethodDelete, "/api/subflow/v1/member-transfers/"+memberTransfer.ID, "", http.StatusOK, `"deleted":true`)
	if rows := apiAuditRows(t, f, "member_transfer.cancelled", "success"); len(rows) != 1 {
		t.Fatalf("member transfer cancel audit = %#v", rows)
	}

	f.call(t, owner, http.MethodPost, g+"/ownership-transfer", `{"toUserId":"`+owner.Id+`"}`, http.StatusBadRequest, `"code":"invalid_request"`)
	apiAuditRow(t, f, "ownership_transfer.created", "failure", `"reason":"invalid_input"`)
	f.call(t, from, http.MethodPost, g+"/ownership-transfer", `{"toUserId":"`+to.Id+`"}`, http.StatusForbidden, `"code":"forbidden"`)
	apiAuditRow(t, f, "ownership_transfer.created", "failure", `"reason":"forbidden"`)
	f.call(t, owner, http.MethodPost, g+"/ownership-transfer", `{"toUserId":"`+to.Id+`"}`, http.StatusCreated)
	apiAuditRow(t, f, "ownership_transfer.created", "success", to.Id)
	f.call(t, owner, http.MethodGet, g+"/ownership-transfer", "", http.StatusOK, to.Id)
	ownershipTransfer, err := f.stores.OwnershipTransfers.FindPending(ctx, group.ID)
	if err != nil {
		t.Fatal(err)
	}
	f.call(t, owner, http.MethodDelete, "/api/subflow/v1/ownership-transfers/"+ownershipTransfer.ID, "", http.StatusOK, `"deleted":true`)
	if rows := apiAuditRows(t, f, "ownership_transfer.cancelled", "success"); len(rows) != 1 {
		t.Fatalf("ownership transfer cancel audit = %#v", rows)
	}
}

func TestInvitationEndpointsAuditOutcomes(t *testing.T) {
	f := newAPITestApp(t)
	ctx := context.Background()
	owner := f.createUser(t, "invites-owner@example.com")
	member := f.createUser(t, "invites-member@example.com")
	guest := f.createUser(t, "guest@example.com")
	group := f.seedGroup(t, owner.Id, member.Id)
	invitations := "/api/subflow/v1/groups/" + group.ID + "/invitations"

	f.call(t, owner, http.MethodPost, invitations, `{"email":"not-an-email"}`, http.StatusBadRequest, `"code":"invalid_request"`)
	if row := apiAuditRow(t, f, "invitation.created", "failure", `"reason":"invalid_input"`); strings.Contains(row.Summary, "not-an-email") {
		t.Fatalf("invitation failure row kept the submitted email: %#v", row)
	}
	f.call(t, member, http.MethodPost, invitations, `{"email":"guest@example.com"}`, http.StatusForbidden, `"code":"forbidden"`)
	apiAuditRow(t, f, "invitation.created", "failure", `"reason":"forbidden"`)
	f.call(t, owner, http.MethodPost, invitations, `{"email":"guest@example.com"}`, http.StatusCreated, `"email":"guest@example.com"`)
	apiAuditRow(t, f, "invitation.created", "success", `"email":"guest@example.com"`)
	f.call(t, owner, http.MethodPost, invitations, `{"email":"guest@example.com"}`, http.StatusConflict, `"code":"conflict"`)
	apiAuditRow(t, f, "invitation.created", "failure", `"reason":"conflict"`)
	pending, err := f.stores.Invitations.FindPending(ctx, group.ID, "guest@example.com")
	if err != nil {
		t.Fatal(err)
	}
	f.call(t, guest, http.MethodPost, "/api/subflow/v1/invitations/"+pending.ID+"/decline", "", http.StatusOK)
	if rows := apiAuditRows(t, f, "invitation.declined", "success"); len(rows) != 1 {
		t.Fatalf("invitation decline audit = %#v", rows)
	}

	f.call(t, owner, http.MethodPost, invitations, `{"email":"second@example.com"}`, http.StatusCreated)
	second, err := f.stores.Invitations.FindPending(ctx, group.ID, "second@example.com")
	if err != nil {
		t.Fatal(err)
	}
	f.call(t, owner, http.MethodPost, "/api/subflow/v1/invitations/"+second.ID+"/revoke", "", http.StatusOK, `"revoked":true`)
	if rows := apiAuditRows(t, f, "invitation.revoked", "success"); len(rows) != 1 {
		t.Fatalf("invitation revoke audit = %#v", rows)
	}
}

func TestContactAndMemberEndpointsAuditOutcomes(t *testing.T) {
	f := newAPITestApp(t)
	ctx := context.Background()
	owner := f.createUser(t, "contacts-owner@example.com")
	member := f.createUser(t, "contacts-member@example.com")
	group := f.seedGroup(t, owner.Id, member.Id)
	contacts := "/api/subflow/v1/personal/contacts"

	f.call(t, owner, http.MethodPost, contacts, `{"name":"","email":"bad"}`, http.StatusBadRequest, `"code":"invalid_request"`)
	apiAuditRow(t, f, "contact.created", "failure", `"reason":"invalid_input"`)
	f.call(t, owner, http.MethodPost, contacts, `{"name":"Friend","email":"friend@example.com"}`, http.StatusCreated, `"name":"Friend"`)
	apiAuditRow(t, f, "contact.created", "success", `"name":"Friend"`)
	list, err := f.stores.Contacts.List(ctx, owner.Id, ports.PageRequest{Page: 1, PerPage: 10})
	if err != nil || len(list.Items) != 1 {
		t.Fatalf("expected one stored contact, got %#v %v", list, err)
	}
	contact := contacts + "/" + list.Items[0].ID
	f.call(t, member, http.MethodPatch, contact, `{"name":"Stolen","email":"friend@example.com"}`, http.StatusForbidden, `"code":"forbidden"`)
	apiAuditRow(t, f, "contact.updated", "failure", `"reason":"forbidden"`)
	f.call(t, member, http.MethodDelete, contact, "", http.StatusForbidden, `"code":"forbidden"`)
	apiAuditRow(t, f, "contact.deleted", "failure", `"reason":"forbidden"`)
	f.call(t, owner, http.MethodDelete, contacts+"/missing-contact", "", http.StatusNotFound, `"code":"not_found"`)
	apiAuditRow(t, f, "contact.deleted", "failure", `"reason":"not_found"`)
	f.call(t, owner, http.MethodPatch, contact, `{"name":"Best friend","email":"friend@example.com"}`, http.StatusOK, `"name":"Best friend"`)
	apiAuditRow(t, f, "contact.updated", "success", `"name":"Best friend"`)
	f.call(t, owner, http.MethodDelete, contact, "", http.StatusOK, `"deleted":true`)
	if rows := apiAuditRows(t, f, "contact.deleted", "success"); len(rows) != 1 || rows[0].ResourceID != list.Items[0].ID {
		t.Fatalf("contact delete audit = %#v", rows)
	}

	members := "/api/subflow/v1/groups/" + group.ID + "/members/"
	f.call(t, member, http.MethodDelete, members+owner.Id, "", http.StatusForbidden, `"code":"forbidden"`)
	apiAuditRow(t, f, "member.removed", "failure", `"reason":"forbidden"`)
	f.call(t, owner, http.MethodDelete, members+member.Id, "", http.StatusOK, `"deleted":true`)
	if rows := apiAuditRows(t, f, "member.removed", "success"); len(rows) != 1 || rows[0].ResourceID != member.Id {
		t.Fatalf("member removal audit = %#v", rows)
	}
}
