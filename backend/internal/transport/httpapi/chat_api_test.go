package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"subflow/internal/application"
	"subflow/internal/chatbot"
	"subflow/internal/chatbot/fake"
	"subflow/internal/domain"
	"subflow/internal/transport/httpapi"
)

const chatSecret = "http-webhook-secret"

type chatHTTP struct {
	*apiFixture
	t     *testing.T
	chat  *application.ChatService
	mux   http.Handler
	owner *core.Record
}

func newChatHTTP(t *testing.T) *chatHTTP {
	t.Helper()
	f := newAPITestApp(t)
	registry := chatbot.NewRegistry()
	registry.Register(fake.New().Descriptor())
	chat := &application.ChatService{Base: f.service, Platforms: registry, ApplicationURL: func() string { return "https://subflow.example" }}
	router, err := apis.NewRouter(f.app)
	if err != nil {
		t.Fatal(err)
	}
	event := &core.ServeEvent{App: f.app, Router: router}
	(&httpapi.API{Service: f.service}).RegisterRoutes(event)
	(&httpapi.ChatAPI{Chat: chat, Dispatcher: chatbot.NewDispatcher(chat, registry, nil)}).RegisterRoutes(event)
	mux, err := router.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	owner := f.createUser(t, "chat-admin@example.com")
	f.assignSystemAdmin(t, owner)
	return &chatHTTP{apiFixture: f, t: t, chat: chat, mux: mux, owner: owner}
}

// call sends a request and checks the status, returning the response body.
func (c *chatHTTP) call(method, url, body string, headers map[string]string, status int) string {
	c.t.Helper()
	request := httptest.NewRequest(method, url, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	response := httptest.NewRecorder()
	c.mux.ServeHTTP(response, request)
	if response.Code != status {
		c.t.Fatalf("%s %s = %d %s, want %d", method, url, response.Code, response.Body, status)
	}
	return response.Body.String()
}

func (c *chatHTTP) webhook(secret, id, user, text string, status int) string {
	c.t.Helper()
	body, err := json.Marshal(fake.Body{Events: []chatbot.Event{{ID: id, ChatID: "room-" + user, UserID: user, UserName: user, Text: text, Private: true}}})
	if err != nil {
		c.t.Fatal(err)
	}
	return c.call(http.MethodPost, "/api/subflow/v1/chat/webhooks/fake", string(body), map[string]string{fake.SignatureHeader: secret}, status)
}

func data[T any](t *testing.T, body string) T {
	t.Helper()
	var envelope struct{ Data T }
	if err := json.Unmarshal([]byte(body), &envelope); err != nil {
		t.Fatal(err)
	}
	return envelope.Data
}

func TestChatEndpoints(t *testing.T) {
	c := newChatHTTP(t)
	auth := map[string]string{"Authorization": c.token(t, c.owner)}
	outsider := c.createUser(t, "chat-outsider@example.com")
	outsiderAuth := map[string]string{"Authorization": c.token(t, outsider)}
	platforms := "/api/subflow/v1/system/chatbot/platforms"

	c.webhook(chatSecret, "0", "ann", "/new before", http.StatusNotFound)
	c.call(http.MethodGet, platforms, "", outsiderAuth, http.StatusForbidden)
	c.call(http.MethodPut, platforms+"/fake", `{"enabled":true,"secrets":{"token":"x"}}`, outsiderAuth, http.StatusForbidden)
	saved := c.call(http.MethodPut, platforms+"/fake", `{"enabled":true,"secrets":{"token":"`+chatSecret+`"}}`, auth, http.StatusOK)
	listed := c.call(http.MethodGet, platforms, "", auth, http.StatusOK)
	if strings.Contains(saved+listed, chatSecret) || !strings.Contains(listed, `"secretsSet":{"token":true}`) || !strings.Contains(listed, `"webhookPath":"/api/subflow/v1/chat/webhooks/fake"`) || !strings.Contains(listed, `"webhookUrl":"https://subflow.example/api/subflow/v1/chat/webhooks/fake"`) {
		t.Fatalf("platform responses: %s / %s", saved, listed)
	}

	c.webhook("wrong", "1", "ann", "/new trip", http.StatusUnauthorized)
	if c.auditCount(t, "chatbot.webhook_rejected", "failure") != 1 {
		t.Fatal("the bad signature is not audited")
	}
	c.webhook(chatSecret, "2", "ann", "/new trip", http.StatusOK)
	c.webhook(chatSecret, "3", "bob", "/new other", http.StatusOK)
	c.webhook(chatSecret, "4", "bob", "/add 70 theirs", http.StatusOK)

	code := func(id string) string {
		replies := []chatbot.Reply{}
		if err := json.Unmarshal([]byte(c.webhook(chatSecret, id, "ann", "/web", http.StatusOK)), &replies); err != nil {
			t.Fatal(err)
		}
		_, value, _ := strings.Cut(replies[0].Buttons[0].URL, "#code=")
		return value
	}
	first := code("5")
	session := data[application.ChatWebSession](t, c.call(http.MethodPost, "/api/subflow/v1/chat-web/sessions", `{"code":"`+first+`"}`, nil, http.StatusOK))
	c.call(http.MethodPost, "/api/subflow/v1/chat-web/sessions", `{"code":"`+first+`"}`, nil, http.StatusConflict)
	web := map[string]string{httpapi.ChatTokenHeader: session.Token}
	base := "/api/subflow/v1/chat-web/"
	refusals := c.auditCount(t, "chatbot.web_session_issued", "failure")
	c.call(http.MethodGet, base+"group", "", nil, http.StatusUnauthorized)
	c.call(http.MethodGet, base+"group", "", map[string]string{httpapi.ChatTokenHeader: session.Token + "x"}, http.StatusUnauthorized)
	c.call(http.MethodPost, "/api/subflow/v1/chat-web/sessions", `{"code":"bogus.code"}`, nil, http.StatusForbidden)
	c.call(http.MethodPost, "/api/subflow/v1/chat-web/sessions", `{`, nil, http.StatusBadRequest)
	c.call(http.MethodPost, "/api/subflow/v1/chat-web/sessions/platform", `{`, nil, http.StatusBadRequest)
	c.call(http.MethodPost, "/api/subflow/v1/chat-web/sessions/platform", `{"platform":"nothing","binding":"x","credential":"y"}`, nil, http.StatusNotFound)
	if added := c.auditCount(t, "chatbot.web_session_issued", "failure") - refusals; added != 6 {
		t.Fatalf("%d of 6 refusals audited", added)
	}
	// A chat session is not an application login.
	c.call(http.MethodGet, "/api/subflow/v1/groups/"+session.GroupID, "", web, http.StatusUnauthorized)

	group := c.call(http.MethodGet, base+"group", "", web, http.StatusOK)
	created := data[domain.Expense](t, c.call(http.MethodPost, base+"expenses", `{"title":"web lunch","amountMinor":9000,"incurredOn":"2026-01-02"}`, web, http.StatusCreated))
	if !strings.Contains(group, `"name":"trip"`) || created.GroupID != session.GroupID || created.IncurredOn.Format("2006-01-02") != "2026-01-02" {
		t.Fatalf("group %s, expense %+v", group, created)
	}
	c.call(http.MethodPatch, base+"expenses/"+created.ID, `{"amountMinor":12000}`, web, http.StatusOK)
	listedExpenses := c.call(http.MethodGet, base+"expenses", "", web, http.StatusOK)
	balances := c.call(http.MethodGet, base+"balances", "", web, http.StatusOK)
	if !strings.Contains(listedExpenses, `"amountMinor":12000`) || !strings.Contains(listedExpenses, `"editable":true`) || strings.Contains(listedExpenses, "theirs") || !strings.Contains(balances, `"balances"`) {
		t.Fatalf("expenses %s, balances %s", listedExpenses, balances)
	}

	// Another group stays out of reach, by id or by naming its members.
	records, err := c.app.FindRecordsByFilter("expenses", "title='theirs'", "", 0, 0, nil)
	if err != nil || len(records) != 1 {
		t.Fatalf("other expense: %v", err)
	}
	c.call(http.MethodPatch, base+"expenses/"+records[0].Id, `{"amountMinor":1}`, web, http.StatusNotFound)
	c.call(http.MethodPost, base+"expenses", `{"title":"x","amountMinor":100,"paidBy":"`+records[0].GetString("paid_by")+`"}`, web, http.StatusBadRequest)
	c.call(http.MethodPost, base+"expenses", `{"title":"x","amountMinor":100,"participants":["`+records[0].GetString("paid_by")+`"]}`, web, http.StatusBadRequest)
	c.call(http.MethodPost, base+"expenses", `{"title":"x","amountMinor":100,"groupId":"nope"}`, web, http.StatusBadRequest)
	// There is no delete or settlement on the chat page.
	c.call(http.MethodDelete, base+"expenses/"+created.ID, "", web, http.StatusNotFound)

	// Platform-verified login needs a participant of the bound chat.
	bindings, err := c.stores.Chat.BindingsByGroup(context.Background(), session.GroupID)
	if err != nil || len(bindings) != 1 {
		t.Fatalf("bindings: %v", err)
	}
	platformURL := base + "sessions/platform"
	exchange := func(credential string) string {
		return `{"platform":"fake","binding":"` + bindings[0].ID + `","credential":"` + credential + `"}`
	}
	c.call(http.MethodPost, platformURL, exchange("wrong:ann:ann"), nil, http.StatusUnauthorized)
	c.call(http.MethodPost, platformURL, exchange(chatSecret+":bob:bob"), nil, http.StatusForbidden)
	c.call(http.MethodPost, platformURL, exchange(chatSecret+":ann:ann"), nil, http.StatusOK)
	if c.auditCount(t, "chatbot.web_session_issued", "success") != 2 || c.auditCount(t, "chatbot.web_session_issued", "failure")-refusals != 6+2 {
		t.Fatalf("session audits = %d / %d", c.auditCount(t, "chatbot.web_session_issued", "success"), c.auditCount(t, "chatbot.web_session_issued", "failure"))
	}

	// Linking, then managing the binding from the application.
	codes := "/api/subflow/v1/chat/link/codes"
	c.call(http.MethodPost, codes, "", nil, http.StatusUnauthorized)
	issued := data[application.ChatLinkCode](t, c.call(http.MethodPost, codes, "", auth, http.StatusCreated))
	if !strings.HasPrefix(issued.Code, "SF-") || issued.Command != "/link "+issued.Code {
		t.Fatalf("code = %+v", issued)
	}
	c.webhook(chatSecret, "6", "ann", issued.Command, http.StatusOK)
	c.webhook(chatSecret, "7", "ann", issued.Command+" confirm", http.StatusOK)
	for range 4 {
		c.call(http.MethodPost, codes, "", auth, http.StatusCreated)
	}
	for range 3 {
		c.call(http.MethodPost, codes, "", auth, http.StatusTooManyRequests)
	}
	if c.auditCount(t, "chatbot.link_code_issued", "failure") != 1 {
		t.Fatal("a rate limit window is audited once")
	}

	groupBindings := "/api/subflow/v1/groups/" + session.GroupID + "/chat-bindings"
	c.call(http.MethodGet, groupBindings, "", outsiderAuth, http.StatusForbidden)
	c.call(http.MethodDelete, groupBindings+"/"+bindings[0].ID, "", outsiderAuth, http.StatusForbidden)
	if listed := c.call(http.MethodGet, groupBindings, "", auth, http.StatusOK); strings.Contains(listed, "room-ann") || !strings.Contains(listed, `"pushEnabled":false`) {
		t.Fatalf("bindings = %s", listed)
	}
	c.call(http.MethodPatch, groupBindings+"/"+bindings[0].ID, `{"pushEnabled":true}`, auth, http.StatusOK)
	identities := data[[]domain.ChatAccount](t, c.call(http.MethodGet, "/api/subflow/v1/chat/identities", "", auth, http.StatusOK))
	if len(identities) != 1 {
		t.Fatalf("identities = %+v", identities)
	}
	c.call(http.MethodDelete, "/api/subflow/v1/chat/identities/"+identities[0].ID, "", outsiderAuth, http.StatusNotFound)
	c.call(http.MethodDelete, groupBindings+"/"+bindings[0].ID, "", auth, http.StatusOK)
	// Unbinding ends the chat page sessions at once, and says so in the log.
	before := c.auditCount(t, "chatbot.web_session_issued", "failure")
	c.call(http.MethodGet, base+"group", "", web, http.StatusUnauthorized)
	if c.auditCount(t, "chatbot.web_session_issued", "failure") != before+1 {
		t.Fatal("a refused chat page request is not audited")
	}
	// Session exchanges are limited per address; a window is audited once.
	for range 20 {
		request := httptest.NewRequest(http.MethodPost, "/api/subflow/v1/chat-web/sessions", strings.NewReader(`{"code":"bogus.code"}`))
		c.mux.ServeHTTP(httptest.NewRecorder(), request)
	}
	limited := c.auditCount(t, "chatbot.web_session_issued", "failure")
	for range 3 {
		c.call(http.MethodPost, "/api/subflow/v1/chat-web/sessions", `{"code":"bogus.code"}`, nil, http.StatusTooManyRequests)
	}
	if c.auditCount(t, "chatbot.web_session_issued", "failure") != limited {
		t.Fatal("requests past the limit grow the log")
	}
	c.call(http.MethodDelete, "/api/subflow/v1/chat/identities/"+identities[0].ID, "", auth, http.StatusOK)
}
