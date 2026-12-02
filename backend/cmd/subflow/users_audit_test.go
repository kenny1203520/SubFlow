package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pbapis "ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/auth"
	"golang.org/x/oauth2"

	"subflow/internal/adapters"
	pbadapter "subflow/internal/adapters/pocketbase"
	"subflow/internal/application"
	"subflow/internal/domain"
	"subflow/internal/ports"
	"subflow/internal/upgrade"
)

const usersAuditTestKey = "test-users-audit-key"

type usersAuditHarness struct {
	app     *tests.TestApp
	handler http.Handler
	user    *core.Record
	token   string
}

func newUsersAuditHarness(t *testing.T) *usersAuditHarness {
	t.Helper()
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	if err := pbadapter.EnsureSchema(app); err != nil {
		t.Fatal(err)
	}
	setupLink := ""
	for _, migration := range upgrade.Migrations("pocketbase", "https://subflow.example.test", &setupLink)[1:] {
		if err := migration.Up(app); err != nil {
			t.Fatal(err)
		}
	}
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	users.PasswordAuth = core.PasswordAuthConfig{Enabled: true, IdentityFields: []string{"email"}}
	// The PocketBase test fixture enables MFA; SubFlow does not.
	users.MFA.Enabled = false
	users.OAuth2.Enabled = true
	users.OAuth2.Providers = []core.OAuth2ProviderConfig{{Name: fakeOAuthProviderName, ClientId: "client", ClientSecret: "client-secret"}}
	if err := app.Save(users); err != nil {
		t.Fatal(err)
	}
	stores, err := adapters.New("pocketbase", app)
	if err != nil {
		t.Fatal(err)
	}
	service := application.New(stores, usersAuditTestKey)
	registerUsersRecordAudit(app, usersAuditTestKey)
	registerAccountSecurityMailerAudit(app, service)
	router, err := pbapis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	serve := &core.ServeEvent{App: app, Router: router}
	if err := app.OnServe().Trigger(serve, func(*core.ServeEvent) error { return nil }); err != nil {
		t.Fatal(err)
	}
	registerAccountSecurityRoutes(serve, service)
	handler, err := router.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	user := createAccountSecurityUser(t, app, "profile-owner@example.test")
	token, err := user.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	return &usersAuditHarness{app: app, handler: handler, user: user, token: token}
}

func (h *usersAuditHarness) do(method, path string, body any, token string) *httptest.ResponseRecorder {
	encoded, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}
	request := httptest.NewRequest(method, path, bytes.NewReader(encoded))
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", token)
	}
	response := httptest.NewRecorder()
	h.handler.ServeHTTP(response, request)
	return response
}

func (h *usersAuditHarness) audits(t *testing.T, action string) []domain.AuditLog {
	t.Helper()
	stores, err := adapters.New("pocketbase", h.app)
	if err != nil {
		t.Fatal(err)
	}
	page, err := stores.Audits.List(context.Background(), "", ports.AuditQuery{PageRequest: ports.PageRequest{Page: 1, PerPage: 50}, Action: action})
	if err != nil {
		t.Fatal(err)
	}
	return page.Items
}

func TestUsersProfileUpdateAllowsProfileFieldsAndAuditsFieldNames(t *testing.T) {
	h := newUsersAuditHarness(t)
	// Mirrors frontend/src/stores/auth.ts updateProfile, the only native users write the SPA makes.
	response := h.do(http.MethodPatch, "/api/collections/users/records/"+h.user.Id, map[string]any{"name": "Renamed Owner", "timezone": "Asia/Taipei", "default_currency": "USD"}, h.token)
	if response.Code != http.StatusOK {
		t.Fatalf("profile update = %d %s", response.Code, response.Body.String())
	}
	stored, err := h.app.FindRecordById("users", h.user.Id)
	if err != nil || stored.GetString("name") != "Renamed Owner" || stored.GetString("default_currency") != "USD" {
		t.Fatalf("profile update was not persisted: %v %v", stored, err)
	}
	logs := h.audits(t, auditActionProfileUpdated)
	if len(logs) != 1 || logs[0].Outcome != "success" || logs[0].ActorID != h.user.Id || logs[0].ResourceID != h.user.Id {
		t.Fatalf("profile update audit = %#v", logs)
	}
	if !strings.Contains(logs[0].Summary, `"changedFields":["default_currency","name","timezone"]`) || strings.Contains(logs[0].Summary, "Renamed Owner") {
		t.Fatalf("profile audit summary must list field names only: %s", logs[0].Summary)
	}
}

func TestUsersProfileUpdateRejectsPrivilegedFieldsWithFailureAudit(t *testing.T) {
	h := newUsersAuditHarness(t)
	cases := map[string]map[string]any{
		"system_role":    {"system_role": "administrator"},
		"placeholder":    {"placeholder": true},
		"linked_user_id": {"linked_user_id": h.user.Id},
		"password":       {"password": "new-secret-password", "passwordConfirm": "new-secret-password", "oldPassword": "original-local-password"},
	}
	attempts := 0
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			response := h.do(http.MethodPatch, "/api/collections/users/records/"+h.user.Id, body, h.token)
			attempts++
			if response.Code < http.StatusBadRequest {
				t.Fatalf("privileged update %s was accepted: %d %s", name, response.Code, response.Body.String())
			}
			stored, err := h.app.FindRecordById("users", h.user.Id)
			if err != nil {
				t.Fatal(err)
			}
			if stored.GetString("system_role") != "" || stored.GetBool("placeholder") || stored.GetString("linked_user_id") != "" || !stored.ValidatePassword("original-local-password") {
				t.Fatalf("privileged field %s changed", name)
			}
			logs := h.audits(t, auditActionProfileUpdated)
			if len(logs) != attempts || logs[0].Outcome != "failure" || logs[0].ActorID != h.user.Id {
				t.Fatalf("privileged update audit = %#v", logs)
			}
			for _, secret := range []string{"new-secret-password", "original-local-password", h.token} {
				if strings.Contains(logs[0].Summary, secret) {
					t.Fatalf("audit summary leaked a secret: %s", logs[0].Summary)
				}
			}
		})
	}
}

func TestUsersRecordRejectsOtherAccountsAndSelfDeletion(t *testing.T) {
	h := newUsersAuditHarness(t)
	other := createAccountSecurityUser(t, h.app, "someone-else@example.test")
	if response := h.do(http.MethodPatch, "/api/collections/users/records/"+other.Id, map[string]any{"name": "Hijacked"}, h.token); response.Code != http.StatusNotFound {
		t.Fatalf("cross-account update = %d %s", response.Code, response.Body.String())
	}
	if response := h.do(http.MethodDelete, "/api/collections/users/records/"+h.user.Id, nil, h.token); response.Code != http.StatusForbidden {
		t.Fatalf("self delete = %d %s", response.Code, response.Body.String())
	}
	if _, err := h.app.FindRecordById("users", h.user.Id); err != nil {
		t.Fatalf("self delete removed the account: %v", err)
	}
	updates := h.audits(t, auditActionProfileUpdated)
	if len(updates) != 1 || updates[0].Outcome != "failure" || updates[0].ResourceID != other.Id {
		t.Fatalf("cross-account update audit = %#v", updates)
	}
	deletes := h.audits(t, auditActionAccountDeleted)
	if len(deletes) != 1 || deletes[0].Outcome != "failure" || !strings.Contains(deletes[0].Summary, `"failureClass":"forbidden"`) {
		t.Fatalf("self delete audit = %#v", deletes)
	}
}

func TestUsersRecordSuperuserDeleteIsAudited(t *testing.T) {
	h := newUsersAuditHarness(t)
	admin := createSettingsAuditAuthRecord(t, h.app, core.CollectionNameSuperusers, "users-admin@example.test")
	adminToken, err := admin.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	if response := h.do(http.MethodDelete, "/api/collections/users/records/"+h.user.Id, nil, adminToken); response.Code != http.StatusNoContent {
		t.Fatalf("superuser delete = %d %s", response.Code, response.Body.String())
	}
	logs := h.audits(t, auditActionAccountDeleted)
	if len(logs) != 1 || logs[0].Outcome != "success" || logs[0].ResourceID != h.user.Id || !strings.Contains(logs[0].Summary, "pocketbase_superuser") {
		t.Fatalf("superuser delete audit = %#v", logs)
	}
}

func TestUsersProfileUpdateRollsBackWhenAuditCannotBeWritten(t *testing.T) {
	h := newUsersAuditHarness(t)
	h.app.OnRecordCreateExecute(pbadapter.CollectionAuditLogs).BindFunc(func(event *core.RecordEvent) error {
		return errors.New("audit store unavailable")
	})
	response := h.do(http.MethodPatch, "/api/collections/users/records/"+h.user.Id, map[string]any{"name": "Unaudited"}, h.token)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("unaudited update = %d %s", response.Code, response.Body.String())
	}
	stored, err := h.app.FindRecordById("users", h.user.Id)
	if err != nil || stored.GetString("name") == "Unaudited" {
		t.Fatalf("update was kept without an audit row: %v %v", stored, err)
	}
}

func TestUsersNativeCreateIsRejectedAndAudited(t *testing.T) {
	h := newUsersAuditHarness(t)
	response := h.do(http.MethodPost, "/api/collections/users/records", map[string]any{"email": "direct@example.test", "password": "direct-password-1234", "passwordConfirm": "direct-password-1234", "system_role": "administrator"}, "")
	if response.Code < http.StatusBadRequest {
		t.Fatalf("direct create = %d %s", response.Code, response.Body.String())
	}
	if _, err := h.app.FindAuthRecordByEmail("users", "direct@example.test"); err == nil {
		t.Fatal("direct create stored a user")
	}
	logs := h.audits(t, auditActionNativeCreate)
	if len(logs) != 1 || logs[0].Outcome != "failure" || strings.Contains(logs[0].Summary, "direct-password-1234") {
		t.Fatalf("direct create audit = %#v", logs)
	}
}

const fakeOAuthProviderName = "subflowtest"

type fakeOAuthProvider struct{ auth.BaseProvider }

func (p *fakeOAuthProvider) FetchToken(string, ...oauth2.AuthCodeOption) (*oauth2.Token, error) {
	return &oauth2.Token{AccessToken: "provider-access-token"}, nil
}

func (p *fakeOAuthProvider) FetchAuthUser(*oauth2.Token) (*auth.AuthUser, error) {
	return &auth.AuthUser{Id: "external-oauth-id", Name: "OAuth Member", Email: "oauth-member@example.test"}, nil
}

func init() {
	auth.Providers[fakeOAuthProviderName] = func() auth.Provider { return &fakeOAuthProvider{} }
}

func TestUsersOAuthSignUpStillCreatesAccountsUnderRestrictedCreateRule(t *testing.T) {
	h := newUsersAuditHarness(t)
	signUp := func(createData map[string]any) *httptest.ResponseRecorder {
		// Mirrors frontend/src/stores/auth.ts loginOAuth createData.
		return h.do(http.MethodPost, "/api/collections/users/auth-with-oauth2", map[string]any{"provider": fakeOAuthProviderName, "code": "code", "codeVerifier": "verifier", "redirectURL": "https://subflow.example.test/oauth", "createData": createData}, "")
	}
	rejected := signUp(map[string]any{"timezone": "Asia/Taipei", "default_currency": "TWD", "system_role": "administrator"})
	if rejected.Code < http.StatusBadRequest {
		t.Fatalf("OAuth sign-up accepted a privileged field: %d %s", rejected.Code, rejected.Body.String())
	}
	if _, err := h.app.FindAuthRecordByEmail("users", "oauth-member@example.test"); err == nil {
		t.Fatal("OAuth sign-up with a privileged field stored a user")
	}
	accepted := signUp(map[string]any{"timezone": "Asia/Taipei", "default_currency": "TWD"})
	if accepted.Code != http.StatusOK {
		t.Fatalf("OAuth sign-up = %d %s", accepted.Code, accepted.Body.String())
	}
	created, err := h.app.FindAuthRecordByEmail("users", "oauth-member@example.test")
	if err != nil || created.GetString("timezone") != "Asia/Taipei" || created.GetString("system_role") != "" || !created.Verified() {
		t.Fatalf("OAuth sign-up record = %v err=%v", created, err)
	}
}

func TestUsersVerificationRequestIsAudited(t *testing.T) {
	h := newUsersAuditHarness(t)
	response := h.do(http.MethodPost, "/api/collections/users/request-verification", map[string]any{"email": h.user.Email()}, "")
	if response.Code != http.StatusNoContent {
		t.Fatalf("verification request = %d %s", response.Code, response.Body.String())
	}
	logs := h.audits(t, "account.verification.request")
	outcomes := map[string]bool{}
	for _, log := range logs {
		outcomes[log.Outcome] = true
		if strings.Contains(log.Summary, h.user.Email()) {
			t.Fatalf("verification audit stored the address: %s", log.Summary)
		}
	}
	if !outcomes["attempt"] || !outcomes["accepted"] {
		t.Fatalf("verification request audits = %#v", logs)
	}
}

func superuserToken(t *testing.T, h *usersAuditHarness) string {
	t.Helper()
	admin := createSettingsAuditAuthRecord(t, h.app, core.CollectionNameSuperusers, "users-create-admin@example.test")
	token, err := admin.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func requireNativeCreateSuccess(t *testing.T, h *usersAuditHarness, email, password string) {
	t.Helper()
	created, err := h.app.FindAuthRecordByEmail("users", email)
	if err != nil {
		t.Fatalf("native create stored no user: %v", err)
	}
	logs := h.audits(t, auditActionNativeCreate)
	if len(logs) != 1 || logs[0].Outcome != "success" || logs[0].ResourceID != created.Id || !strings.Contains(logs[0].Summary, "pocketbase_superuser") || !strings.Contains(logs[0].Summary, `"passwordSubmitted":true`) {
		t.Fatalf("native create audit = %#v", logs)
	}
	for _, secret := range []string{password, email} {
		if strings.Contains(logs[0].Summary, secret) {
			t.Fatalf("native create audit leaked %q: %s", secret, logs[0].Summary)
		}
	}
}

func TestUsersSuperuserNativeCreateIsAudited(t *testing.T) {
	h := newUsersAuditHarness(t)
	body := map[string]any{"email": "created@example.test", "password": "created-password-1234", "passwordConfirm": "created-password-1234", "name": "Created"}
	if response := h.do(http.MethodPost, "/api/collections/users/records", body, superuserToken(t, h)); response.Code != http.StatusOK {
		t.Fatalf("superuser create = %d %s", response.Code, response.Body.String())
	}
	requireNativeCreateSuccess(t, h, "created@example.test", "created-password-1234")
}

func TestUsersBatchNativeCreateIsAudited(t *testing.T) {
	h := newUsersAuditHarness(t)
	enableBatch(t, h)
	create := map[string]any{"method": http.MethodPost, "url": "/api/collections/users/records", "body": map[string]any{"email": "batched@example.test", "password": "batched-password-1234", "passwordConfirm": "batched-password-1234"}}
	if response := h.do(http.MethodPost, "/api/batch", batchBody(create), superuserToken(t, h)); response.Code != http.StatusOK {
		t.Fatalf("batch create = %d %s", response.Code, response.Body.String())
	}
	requireNativeCreateSuccess(t, h, "batched@example.test", "batched-password-1234")
}

func TestUsersNativeCreateRollsBackWhenAuditCannotBeWritten(t *testing.T) {
	h := newUsersAuditHarness(t)
	token := superuserToken(t, h)
	h.app.OnRecordCreateExecute(pbadapter.CollectionAuditLogs).BindFunc(func(*core.RecordEvent) error {
		return errors.New("audit store unavailable")
	})
	body := map[string]any{"email": "unaudited@example.test", "password": "unaudited-password-1234", "passwordConfirm": "unaudited-password-1234"}
	if response := h.do(http.MethodPost, "/api/collections/users/records", body, token); response.Code != http.StatusInternalServerError {
		t.Fatalf("unaudited create = %d %s", response.Code, response.Body.String())
	}
	if _, err := h.app.FindAuthRecordByEmail("users", "unaudited@example.test"); err == nil {
		t.Fatal("create was kept without an audit row")
	}
}
