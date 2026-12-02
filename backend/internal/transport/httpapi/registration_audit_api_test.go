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

func apiAuditRow(t *testing.T, f *apiFixture, action, outcome, summary string) domain.AuditLog {
	t.Helper()
	logs, err := f.stores.Audits.List(context.Background(), "", ports.AuditQuery{PageRequest: ports.PageRequest{Page: 1, PerPage: 100}, Action: action, Outcome: outcome})
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range logs.Items {
		if strings.Contains(entry.Summary, summary) {
			return entry
		}
	}
	t.Fatalf("missing %s/%s audit containing %q: %#v", action, outcome, summary, logs.Items)
	return domain.AuditLog{}
}

func (f *apiFixture) openRegistration(t *testing.T, captchaRequired bool) {
	t.Helper()
	settings := domain.SystemSettings{Initialized: true, SiteName: "Test", DefaultTimezone: "UTC", DefaultCurrency: domain.CurrencyTWD, AllowRegistration: true, AllowPasswordRegistration: true}
	if captchaRequired {
		settings.CaptchaEnabled = true
		settings.CaptchaProvider = "altcha_community"
		settings.CaptchaSecretCiphertext = "plain:test-secret"
		settings.CaptchaFlows.Register = domain.CaptchaFlowConfig{Enabled: true, Trigger: "load", Mode: "interactive"}
	}
	if err := f.stores.Settings.Save(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterHTTPAuditsSuccessAndCaptchaFailure(t *testing.T) {
	f := newAPITestApp(t)
	f.openRegistration(t, false)
	body := `{"adminName":"New User","email":"newuser@example.com","password":"correct-horse-battery-staple"}`
	(&tests.ApiScenario{
		Name: "register records user.registered success", Method: http.MethodPost, URL: "/api/subflow/v1/auth/register", Body: strings.NewReader(body),
		TestAppFactory: f.factory(), BeforeTestFunc: f.beforeTest(), DisableTestAppCleanup: true,
		ExpectedStatus: http.StatusCreated, ExpectedContent: []string{`"id":`},
	}).Test(t)
	apiAuditRow(t, f, "user.registered", "success", `"email":"newuser@example.com"`)

	f.openRegistration(t, true)
	captchaBody := `{"adminName":"Bot","email":"bot@example.com","password":"correct-horse-battery-staple","captchaToken":"bogus"}`
	(&tests.ApiScenario{
		Name: "register records captcha rejection", Method: http.MethodPost, URL: "/api/subflow/v1/auth/register", Body: strings.NewReader(captchaBody),
		TestAppFactory: f.factory(), BeforeTestFunc: f.beforeTest(), DisableTestAppCleanup: true,
		ExpectedStatus: http.StatusForbidden, ExpectedContent: []string{`"code":"forbidden"`},
	}).Test(t)
	row := apiAuditRow(t, f, "user.registered", "failure", `"reason":"captcha_failed"`)
	if strings.Contains(row.Summary, "correct-horse") || strings.Contains(row.Summary, "bogus") {
		t.Fatalf("registration failure audit leaked request secrets: %#v", row)
	}
}

func TestRecoverSystemAdminHTTPRecordsSuperuser(t *testing.T) {
	f := newAPITestApp(t)
	f.openRegistration(t, false)
	target := f.createUser(t, "recover-target@example.com")
	superusers, err := f.app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatal(err)
	}
	superuser := core.NewRecord(superusers)
	superuser.Set("email", "root@example.com")
	superuser.SetPassword("correct-horse-battery-staple")
	if err = f.app.Save(superuser); err != nil {
		t.Fatal(err)
	}
	(&tests.ApiScenario{
		Name: "superuser recovery records the superuser id", Method: http.MethodPost, URL: "/api/subflow/v1/system/recover-admin",
		Body: strings.NewReader(`{"userId":"` + target.Id + `"}`), Headers: map[string]string{"Authorization": f.token(t, superuser)},
		TestAppFactory: f.factory(), BeforeTestFunc: f.beforeTest(), DisableTestAppCleanup: true,
		ExpectedStatus: http.StatusOK, ExpectedContent: []string{`"deleted":true`},
	}).Test(t)
	row := apiAuditRow(t, f, "system_role.recovered", "success", `"superuser_id":"`+superuser.Id+`"`)
	if row.ActorID != "" || row.ResourceID != target.Id {
		t.Fatalf("unexpected recovery row %#v", row)
	}
}
