package httpapi_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"subflow/internal/application"
)

func TestResendInvitationHTTPAuditsSuccessAndFailure(t *testing.T) {
	f := newAPITestApp(t)
	owner := f.createUser(t, "invite-owner@example.com")
	member := f.createUser(t, "invite-member@example.com")
	group := f.seedGroup(t, owner.Id, member.Id)
	collab := &application.CollaborationService{Base: f.service, Environment: "development", AppURL: "https://localhost:8080"}
	inv, err := collab.CreateInvitation(context.Background(), owner.Id, group.ID, "guest@example.com")
	if err != nil {
		t.Fatal(err)
	}
	url := "/api/subflow/v1/invitations/" + inv.ID + "/resend"
	(&tests.ApiScenario{
		Name: "member without member management cannot resend", Method: http.MethodPost, URL: url,
		Headers:        map[string]string{"Authorization": f.token(t, member)},
		TestAppFactory: f.factory(), BeforeTestFunc: f.beforeTest(), DisableTestAppCleanup: true,
		ExpectedStatus: http.StatusForbidden, ExpectedContent: []string{`"code":"forbidden"`},
	}).Test(t)
	apiAuditRow(t, f, "invitation.resent", "failure", `"reason":"forbidden"`)
	(&tests.ApiScenario{
		Name: "owner resends the invitation", Method: http.MethodPost, URL: url,
		Headers:        map[string]string{"Authorization": f.token(t, owner)},
		TestAppFactory: f.factory(), BeforeTestFunc: f.beforeTest(), DisableTestAppCleanup: true,
		ExpectedStatus: http.StatusOK, ExpectedContent: []string{`"email":"guest@example.com"`},
	}).Test(t)
	row := apiAuditRow(t, f, "invitation.resent", "success", `"email":"guest@example.com"`)
	if strings.Contains(row.Summary, "/invite/") || strings.Contains(row.Summary, "token") {
		t.Fatalf("resend audit leaked invitation link data: %#v", row)
	}
}
