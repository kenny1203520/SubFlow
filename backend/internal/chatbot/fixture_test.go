package chatbot_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"subflow/internal/adapters"
	"subflow/internal/application"
	"subflow/internal/chatbot"
	"subflow/internal/chatbot/fake"
	"subflow/internal/domain"
	"subflow/internal/realtime"
	"subflow/internal/upgrade"
)

const (
	fakeSecret = "fake-webhook-secret-value"
	appURL     = "https://subflow.example"
)

type fixture struct {
	t          *testing.T
	app        *tests.TestApp
	stores     adapters.Stores
	service    *application.Service
	chat       *application.ChatService
	platform   *fake.Platform
	dispatcher *chatbot.Dispatcher
	events     *realtime.Bus
	now        time.Time
	sequence   int
	// users are real accounts: the first is the system administrator.
	users []string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	manager, err := upgrade.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	setupLink := ""
	if err := upgrade.RunMigrations(context.Background(), app, manager, upgrade.Migrations("pocketbase", "https://localhost:8090", &setupLink), upgrade.MigrationAudit("pocketbase", "test-only-root-key")); err != nil {
		t.Fatal(err)
	}
	stores, err := adapters.New("pocketbase", app)
	if err != nil {
		t.Fatal(err)
	}
	// Later tests exceed the anonymous audit cap on purpose.
	stores.AnonymousAudits = nil
	f := &fixture{t: t, app: app, stores: stores, service: application.New(stores, "test-only-root-key"), platform: fake.New(), events: realtime.NewBus(), now: time.Date(2026, 8, 11, 4, 0, 0, 0, time.UTC)}
	f.service.Now = func() time.Time { return f.now }
	registry := chatbot.NewRegistry()
	registry.Register(f.platform.Descriptor())
	f.chat = &application.ChatService{Base: f.service, Platforms: registry, ApplicationURL: func() string { return appURL }}
	f.dispatcher = chatbot.NewDispatcher(f.chat, registry, f.service.Now)
	collection, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Root", "Ann", "Ben"} {
		record := core.NewRecord(collection)
		record.Set("email", strings.ToLower(name)+"@chat.example")
		record.Set("name", name)
		record.Set("timezone", "UTC")
		record.SetPassword("correct-horse-battery-staple")
		if err := app.Save(record); err != nil {
			t.Fatal(err)
		}
		f.users = append(f.users, record.Id)
	}
	encrypted, err := f.service.Cipher.Encrypt(`{"token":"` + fakeSecret + `"}`)
	if err != nil {
		t.Fatal(err)
	}
	if err := stores.Chat.SavePlatform(context.Background(), &domain.ChatPlatformSetting{Platform: fake.Name, Enabled: true, EncryptedSecrets: encrypted}); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) deliver(signature string, body []byte) (chatbot.Response, error) {
	header := http.Header{}
	header.Set(fake.SignatureHeader, signature)
	return f.dispatcher.Handle(context.Background(), fake.Name, chatbot.Inbound{Header: header, Body: body})
}

func (f *fixture) send(events ...chatbot.Event) []chatbot.Reply {
	f.t.Helper()
	body, err := json.Marshal(fake.Body{Events: events})
	if err != nil {
		f.t.Fatal(err)
	}
	response, err := f.deliver(fakeSecret, body)
	if err != nil {
		f.t.Fatal(err)
	}
	var replies []chatbot.Reply
	if err := json.Unmarshal(response.Body, &replies); err != nil {
		f.t.Fatal(err)
	}
	return replies
}

func (f *fixture) event(chat, user, text string) chatbot.Event {
	f.sequence++
	// Balances count records strictly before now, so time has to pass.
	f.now = f.now.Add(time.Second)
	// A chat named after its user is a private one.
	return chatbot.Event{ID: fmt.Sprintf("event-%d", f.sequence), ChatID: chat, UserID: user, UserName: user, Text: text, Private: chat == user}
}

func (f *fixture) say(chat, user, text string) chatbot.Reply {
	f.t.Helper()
	return f.send(f.event(chat, user, text))[0]
}

// expect fails unless the reply contains want.
func (f *fixture) expect(chat, user, text, want string) chatbot.Reply {
	f.t.Helper()
	reply := f.say(chat, user, text)
	if !strings.Contains(reply.Text, want) {
		f.t.Fatalf("%s %q: reply %q does not contain %q", user, text, reply.Text, want)
	}
	return reply
}

func (f *fixture) records(collection, filter string) []*core.Record {
	f.t.Helper()
	records, err := f.app.FindRecordsByFilter(collection, filter, "", 0, 0, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	return records
}

func (f *fixture) count(collection, filter string) int {
	f.t.Helper()
	return len(f.records(collection, filter))
}

func (f *fixture) audits(action, outcome string) int {
	f.t.Helper()
	return f.count("audit_logs", "action='"+action+"' && outcome='"+outcome+"'")
}

func (f *fixture) binding(chat string) *domain.ChatBinding {
	f.t.Helper()
	binding, err := f.chat.Binding(context.Background(), fake.Name, chat)
	if err != nil || binding == nil {
		f.t.Fatalf("chat %s is not bound: %v", chat, err)
	}
	return binding
}

// memberOf is the group member a chat identity acts as.
func (f *fixture) memberOf(chat, user string) string {
	f.t.Helper()
	actor, err := f.chat.Actor(context.Background(), domain.ChatIdentity{Platform: fake.Name, ExternalID: user}, chat, f.binding(chat).GroupID)
	if err != nil {
		f.t.Fatal(err)
	}
	return actor.MemberID
}

func fragment(t *testing.T, reply chatbot.Reply, key string) string {
	t.Helper()
	for _, button := range reply.Buttons {
		if _, value, ok := strings.Cut(button.URL, "#"+key+"="); ok {
			return value
		}
	}
	t.Fatalf("reply %+v has no %s link", reply, key)
	return ""
}

// code makes a linking code for the account, as the web page does.
func (f *fixture) code(account string) string {
	f.t.Helper()
	code, err := f.chat.IssueLinkCode(context.Background(), account)
	if err != nil {
		f.t.Fatal(err)
	}
	return code.Code
}

func (f *fixture) link(user, account string) {
	f.t.Helper()
	code := f.code(account)
	f.expect(user, user, "/link "+code, "To confirm")
	f.expect(user, user, "/link "+code+" confirm", "Linked to")
}

// ref returns the short reference of the expense with the title.
func (f *fixture) ref(title string) string {
	f.t.Helper()
	records := f.records("expenses", "title='"+title+"'")
	if len(records) != 1 {
		f.t.Fatalf("%d expenses titled %s", len(records), title)
	}
	return records[0].Id[len(records[0].Id)-6:]
}
