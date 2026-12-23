package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"subflow/internal/domain"
	"subflow/internal/ports"
)

type requestFailureAuditsDown struct{ ports.AuditRepository }

func (requestFailureAuditsDown) Create(context.Context, *domain.AuditLog) error {
	return errors.New("audit store offline")
}

func invalidRequestRows(t *testing.T, f *apiFixture, action string) []domain.AuditLog {
	t.Helper()
	logs, err := f.stores.Audits.List(context.Background(), "", ports.AuditQuery{PageRequest: ports.PageRequest{Page: 1, PerPage: 100}, Action: action, Outcome: "failure"})
	if err != nil {
		t.Fatal(err)
	}
	rows := make([]domain.AuditLog, 0, len(logs.Items))
	for _, entry := range logs.Items {
		if strings.Contains(entry.Summary, `"reason":"invalid_request"`) {
			rows = append(rows, entry)
		}
	}
	return rows
}

func malformedBodyScenario(f *apiFixture, token, method, url string, status int, content string) *tests.ApiScenario {
	headers := map[string]string{"Content-Type": "application/json"}
	if token != "" {
		headers["Authorization"] = token
	}
	return &tests.ApiScenario{
		Name: method + " " + url + " with a malformed body", Method: method, URL: url, Body: strings.NewReader("{"), Headers: headers,
		TestAppFactory: f.factory(), BeforeTestFunc: f.beforeTest(), DisableTestAppCleanup: true,
		ExpectedStatus: status, ExpectedContent: []string{content},
	}
}

func TestMalformedBodiesAreAuditedOnEveryWriteEndpoint(t *testing.T) {
	f := newAPITestApp(t)
	owner := f.createUser(t, "body-owner@example.com")
	group := f.seedGroup(t, owner.Id, "")
	token := f.token(t, owner)
	g := "/api/subflow/v1/groups/" + group.ID
	cases := []struct{ method, url, action string }{
		{http.MethodPost, "/api/subflow/v1/personal/shares", "share.created"},
		{http.MethodPost, g + "/shares", "share.created"},
		{http.MethodPatch, "/api/subflow/v1/personal/shares/s1", "share.updated"},
		{http.MethodPost, "/api/subflow/v1/personal/shares/s1/remember", "share.url_remembered"},
		{http.MethodPost, "/api/subflow/v1/personal/contacts", "contact.created"},
		{http.MethodPatch, "/api/subflow/v1/personal/contacts/c1", "contact.updated"},
		{http.MethodPost, "/api/subflow/v1/groups", "group.created"},
		{http.MethodPatch, g, "group.updated"},
		{http.MethodPost, "/api/subflow/v1/setup/initialize", "setup.initialize"},
		{http.MethodPost, "/api/subflow/v1/auth/register", "user.registered"},
		{http.MethodPost, g + "/roles", "role.created"},
		{http.MethodPatch, g + "/roles/r1", "role.updated"},
		{http.MethodPut, g + "/members/" + owner.Id + "/role", "role.assigned"},
		{http.MethodPost, g + "/ownership-transfer", "ownership_transfer.created"},
		{http.MethodPost, "/api/subflow/v1/ownership-transfers/o1/respond", "ownership_transfer.responded"},
		{http.MethodPost, g + "/member-transfers", "member_transfer.created"},
		{http.MethodPost, "/api/subflow/v1/member-transfers/m1/respond", "member_transfer.responded"},
		{http.MethodPost, "/api/subflow/v1/subscriptions", "subscription.created"},
		{http.MethodPost, g + "/subscriptions", "subscription.created"},
		{http.MethodPatch, "/api/subflow/v1/subscriptions/sub1", "subscription.updated"},
		{http.MethodPost, "/api/subflow/v1/subscriptions/sub1/stop", "subscription.stop_scheduled"},
		{http.MethodPost, "/api/subflow/v1/expenses", "expense.created"},
		{http.MethodPost, g + "/expenses", "expense.created"},
		{http.MethodPatch, "/api/subflow/v1/expenses/e1", "expense.updated"},
		{http.MethodPost, "/api/subflow/v1/settlements/st1/void-request", "settlement.void_requested"},
		{http.MethodPost, "/api/subflow/v1/settlement-reviews/sr1/respond", "settlement.review.respond"},
		{http.MethodPost, g + "/settlements", "settlement.created"},
		{http.MethodPatch, "/api/subflow/v1/settlements/st1", "settlement.updated"},
		{http.MethodPost, "/api/subflow/v1/system/roles", "system_role.created"},
		{http.MethodPatch, "/api/subflow/v1/system/roles/sr1", "system_role.updated"},
		{http.MethodPut, "/api/subflow/v1/system/users/" + owner.Id + "/role", "system_role.assigned"},
		{http.MethodPatch, "/api/subflow/v1/system/settings", "system.settings.updated"},
		{http.MethodPost, g + "/invitations", "invitation.created"},
		{http.MethodPost, g + "/temp-members", "temp_member.created"},
		{http.MethodPost, "/api/subflow/v1/invitations/accept", "invitation.accepted"},
		{http.MethodPatch, "/api/subflow/v1/notifications/preferences", "notification.preferences.updated"},
		{http.MethodPost, "/api/subflow/v1/notifications/viewed", "notification.viewed"},
	}
	for _, tc := range cases {
		before := len(invalidRequestRows(t, f, tc.action))
		malformedBodyScenario(f, token, tc.method, tc.url, http.StatusBadRequest, `"code":"invalid_request"`).Test(t)
		if after := len(invalidRequestRows(t, f, tc.action)); after != before+1 {
			t.Fatalf("%s %s: expected one new %s invalid_request failure row, got %d -> %d", tc.method, tc.url, tc.action, before, after)
		}
	}
}

func TestMalformedBodyForUnknownGroupIsSystemScoped(t *testing.T) {
	f := newAPITestApp(t)
	owner := f.createUser(t, "body-unknown@example.com")
	malformedBodyScenario(f, f.token(t, owner), http.MethodPost, "/api/subflow/v1/groups/nosuchgroup/expenses", http.StatusBadRequest, `"code":"invalid_request"`).Test(t)
	rows := invalidRequestRows(t, f, "expense.created")
	if len(rows) != 1 || rows[0].GroupID != "" || !strings.Contains(rows[0].Summary, `"group_id":"nosuchgroup"`) {
		t.Fatalf("unexpected rows %#v", rows)
	}
}

func TestMalformedBodyReturnsAuditUnavailableWhenFailureAuditUnavailable(t *testing.T) {
	f := newAPITestApp(t)
	owner := f.createUser(t, "body-offline@example.com")
	f.service.Stores.Audits = requestFailureAuditsDown{f.stores.Audits}
	malformedBodyScenario(f, f.token(t, owner), http.MethodPost, "/api/subflow/v1/groups", http.StatusServiceUnavailable, `"code":"audit_unavailable"`).Test(t)
}
