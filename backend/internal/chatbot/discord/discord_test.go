package discord

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"subflow/internal/application"
	"subflow/internal/chatbot"
	"subflow/internal/chatbot/adapterkit/kittest"
)

const (
	testAppID = "111111111111111111"
	testBot   = "test-bot-token"

	guildCommand = `{"id":"900","application_id":"111111111111111111","type":2,"token":"interaction-token","guild_id":"5","channel_id":"700","channel":{"id":"700","type":0},"context":0,"locale":"zh-TW","member":{"nick":"安","user":{"id":"42","username":"ann","global_name":"Ann"}},"data":{"id":"1","name":"add","type":1,"options":[{"name":"args","type":3,"value":"120 lunch"}]}}`
	directWeb    = `{"id":"901","type":2,"token":"interaction-token","channel_id":"800","channel":{"id":"800","type":1},"context":1,"user":{"id":"42","username":"ann","global_name":"Ann"},"data":{"name":"web"}}`
	guildButton  = `{"id":"902","type":3,"token":"interaction-token","guild_id":"5","channel_id":"700","member":{"user":{"id":"43","username":"ben"}},"data":{"custom_id":"/balance","component_type":2}}`
	groupDM      = `{"id":"903","type":2,"token":"interaction-token","channel_id":"801","channel":{"id":"801","type":3},"context":2,"user":{"id":"42"},"data":{"name":"help"}}`
)

var testKey = ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))

func config() (map[string]string, map[string]string) {
	return map[string]string{TokenKey: testBot},
		map[string]string{PublicKeyKey: hex.EncodeToString(testKey.Public().(ed25519.PublicKey)), AppIDKey: testAppID}
}

func adapter(recorder *kittest.Recorder) *platform {
	secrets, settings := config()
	return newPlatform(chatbot.Config{Secrets: secrets, Settings: settings, HTTPClient: recorder.Client()})
}

func signed(body string) chatbot.Inbound {
	header := http.Header{}
	header.Set(timestampHeader, "1700000000")
	header.Set(signatureHeader, hex.EncodeToString(ed25519.Sign(testKey, []byte("1700000000"+body))))
	return chatbot.Inbound{Header: header, Body: []byte(body)}
}

func receive(t *testing.T, p *platform, body string) chatbot.Delivery {
	t.Helper()
	delivery, err := p.Receive(context.Background(), signed(body))
	if err != nil {
		t.Fatal(err)
	}
	return delivery
}

func respond(t *testing.T, p *platform, delivery chatbot.Delivery, reply chatbot.Reply) chatbot.Response {
	t.Helper()
	response, err := p.Respond(context.Background(), delivery, []chatbot.Outcome{{Event: delivery.Events[0], Reply: reply}})
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func TestRejectsBadSignatures(t *testing.T) {
	recorder := kittest.NewRecorder()
	p := adapter(recorder)
	tampered := signed(guildCommand)
	tampered.Body = []byte(strings.Replace(guildCommand, `"42"`, `"43"`, 1))
	replayedStamp := signed(guildCommand)
	replayedStamp.Header.Set(timestampHeader, "1700000001")
	for name, inbound := range map[string]chatbot.Inbound{
		"tampered body": tampered, "tampered timestamp": replayedStamp,
		"unsigned": {Header: http.Header{}, Body: []byte(guildCommand)},
	} {
		if _, err := p.Receive(context.Background(), inbound); !errors.Is(err, chatbot.ErrUnauthorized) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := newPlatform(chatbot.Config{}).Receive(context.Background(), signed(guildCommand)); !errors.Is(err, chatbot.ErrUnauthorized) {
		t.Error("unconfigured:", err)
	}
	if len(recorder.Calls()) != 0 {
		t.Error("acted on an unverified request")
	}
}

func TestPing(t *testing.T) {
	recorder := kittest.NewRecorder()
	delivery := receive(t, adapter(recorder), `{"id":"1","type":1,"token":"t"}`)
	if delivery.Response == nil || string(delivery.Response.Body) != `{"type":1}` || delivery.Response.ContentType != "application/json" || len(recorder.Calls()) != 0 {
		t.Fatalf("%+v", delivery.Response)
	}
}

func TestParsesInteractions(t *testing.T) {
	recorder := kittest.NewRecorder()
	p := adapter(recorder)
	guild := receive(t, p, guildCommand).Events[0]
	want := chatbot.Event{ID: "900", ChatID: "700", UserID: "42", UserName: "安", Text: "/add 120 lunch", Locale: "zh-TW"}
	if guild != want {
		t.Errorf("guild = %+v", guild)
	}
	if direct := receive(t, p, directWeb).Events[0]; !direct.Private || direct.Text != "/web" || direct.UserName != "Ann" {
		t.Errorf("direct = %+v", direct)
	}
	if button := receive(t, p, guildButton).Events[0]; button.Text != "/balance" || button.UserID != "43" || button.Private {
		t.Errorf("button = %+v", button)
	}
	if group := receive(t, p, groupDM).Events[0]; group.Private {
		t.Errorf("a group DM counted as private: %+v", group)
	}
}

func TestDefersThenEditsTheOriginal(t *testing.T) {
	recorder := kittest.NewRecorder()
	p := adapter(recorder)
	delivery := receive(t, p, guildCommand)
	response := respond(t, p, delivery, chatbot.Reply{Text: "done @everyone", Buttons: []chatbot.Button{
		{Label: "cmd", Command: "/settle"}, {Label: "web", URL: "https://subflow.example/chat-web"},
	}})
	if response.Status != http.StatusAccepted {
		t.Error("status", response.Status)
	}
	calls := recorder.Calls()
	if len(calls) != 2 || calls[0].URL != "https://discord.com/api/v10/interactions/900/interaction-token/callback" || calls[0].Body != `{"data":{},"type":5}` {
		t.Fatalf("defer = %+v", calls)
	}
	if calls[1].Method != http.MethodPatch || calls[1].URL != "https://discord.com/api/v10/webhooks/"+testAppID+"/interaction-token/messages/@original" {
		t.Fatalf("edit = %+v", calls[1])
	}
	want := `{"allowed_mentions":{"parse":[]},"components":[{"components":[{"custom_id":"/settle","label":"cmd","style":2,"type":2},{"label":"web","style":5,"type":2,"url":"https://subflow.example/chat-web"}],"type":1}],"content":"done @everyone"}`
	if calls[1].Body != want {
		t.Errorf("body = %s", calls[1].Body)
	}
}

func TestLinkCommandsDeferEphemerally(t *testing.T) {
	recorder := kittest.NewRecorder()
	receive(t, adapter(recorder), directWeb)
	if body := recorder.Calls()[0].Body; body != `{"data":{"flags":64},"type":5}` {
		t.Error(body)
	}
}

// A reply that turns out private after a public defer must not be edited into
// the public placeholder.
func TestPrivateReplyAfterPublicDefer(t *testing.T) {
	recorder := kittest.NewRecorder()
	p := adapter(recorder)
	respond(t, p, receive(t, p, guildCommand), chatbot.Reply{Text: "secret", Private: true})
	calls := recorder.Calls()
	if len(calls) != 3 || strings.Contains(calls[1].Body, "secret") || calls[2].Method != http.MethodPost ||
		calls[2].JSON(t)["flags"] != float64(64) || calls[2].JSON(t)["content"] != "secret" {
		t.Fatalf("%+v", calls)
	}
}

func TestEmptyReplyRemovesThePlaceholder(t *testing.T) {
	recorder := kittest.NewRecorder()
	p := adapter(recorder)
	respond(t, p, receive(t, p, guildCommand), chatbot.Reply{})
	if last := recorder.Calls()[1]; last.Method != http.MethodDelete || !strings.HasSuffix(last.URL, "/messages/@original") {
		t.Fatalf("%+v", last)
	}
}

func TestAnswersInlineWhenDeferringFails(t *testing.T) {
	recorder := kittest.NewRecorder()
	recorder.Fail("/callback", 0)
	p := adapter(recorder)
	response := respond(t, p, receive(t, p, guildCommand), chatbot.Reply{Text: "secret", Private: true})
	var body struct {
		Type int
		Data struct {
			Content string
			Flags   int
		}
	}
	if err := json.Unmarshal(response.Body, &body); err != nil || response.Status != http.StatusOK || body.Type != 4 || body.Data.Flags != 64 || body.Data.Content != "secret" {
		t.Fatalf("%s %v", response.Body, err)
	}
}

func TestPush(t *testing.T) {
	recorder := kittest.NewRecorder()
	p := adapter(recorder)
	if err := p.Push(context.Background(), "700", chatbot.Reply{Text: "new expense"}); err != nil {
		t.Fatal(err)
	}
	call := recorder.Calls()[0]
	if call.URL != "https://discord.com/api/v10/channels/700/messages" || call.Header.Get("Authorization") != "Bot "+testBot {
		t.Fatalf("%+v", call)
	}
	if err := p.Push(context.Background(), "../x", chatbot.Reply{Text: "x"}); err == nil {
		t.Error("pushed to an invalid channel id")
	}
}

func TestDispatchRunsAnInteractionOnce(t *testing.T) {
	recorder := kittest.NewRecorder()
	secrets, settings := config()
	facade := &kittest.Facade{Config: application.ChatPlatformConfig{Enabled: true, Secrets: secrets, Settings: settings}}
	dispatcher := kittest.Dispatcher(facade, recorder, Descriptor())
	help := strings.Replace(guildCommand, `"name":"add"`, `"name":"help"`, 1)
	for range 2 {
		if _, err := dispatcher.Handle(context.Background(), Name, signed(help)); err != nil {
			t.Fatal(err)
		}
	}
	var methods []string
	for _, call := range recorder.Calls() {
		methods = append(methods, call.Method)
	}
	if !slices.Equal(methods, []string{"POST", "PATCH", "POST", "DELETE"}) {
		t.Fatal(methods)
	}
}

// The documented registration file must offer exactly the router's commands.
func TestSlashCommandFile(t *testing.T) {
	raw, err := os.ReadFile("../../../../docs/chat-bot-discord-commands.json")
	if err != nil {
		t.Fatal(err)
	}
	var registered []struct {
		Name        string
		Description string
		Options     []struct{ Name string }
	}
	if err := json.Unmarshal(raw, &registered); err != nil {
		t.Fatal(err)
	}
	var got, want []string
	for _, command := range registered {
		got = append(got, command.Name)
		if command.Description == "" || len([]rune(command.Description)) > 100 {
			t.Error("description of", command.Name)
		}
	}
	for _, command := range chatbot.Commands(nil) {
		want = append(want, command.Name())
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("registered %v, router has %v", got, want)
	}
}

func TestFailureAfterDeferringReplacesThePlaceholder(t *testing.T) {
	recorder := kittest.NewRecorder()
	secrets, settings := config()
	facade := &kittest.Facade{Config: application.ChatPlatformConfig{Enabled: true, Secrets: secrets, Settings: settings}, ClaimError: errors.New("database is locked")}
	dispatcher := kittest.Dispatcher(facade, recorder, Descriptor())
	if _, err := dispatcher.Handle(context.Background(), Name, signed(strings.Replace(guildCommand, `"name":"add"`, `"name":"help"`, 1))); err == nil {
		t.Fatal("the failure was hidden")
	}
	calls := recorder.Calls()
	if len(calls) != 2 || calls[1].Method != http.MethodPatch || !strings.HasSuffix(calls[1].URL, "/messages/@original") || strings.Contains(calls[1].Body, "database") || !strings.Contains(calls[1].Body, `"content":"`) {
		t.Fatalf("calls = %+v", calls)
	}
}
