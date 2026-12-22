package telegram

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"subflow/internal/application"
	"subflow/internal/chatbot"
	"subflow/internal/chatbot/adapterkit/kittest"
)

const (
	testToken  = "123456:test-token"
	testSecret = "test-webhook-secret"

	groupMessage = `{"update_id":9001,"message":{"message_id":5,"from":{"id":42,"is_bot":false,"first_name":"Ann","last_name":"Lee","language_code":"en"},"chat":{"id":-100123,"type":"supergroup","title":"Trip"},"date":1,"text":"/add@SubFlowBot 120 lunch"}}`
	privateText  = `{"update_id":9002,"message":{"message_id":6,"from":{"id":42,"is_bot":false,"first_name":"Ann"},"chat":{"id":42,"type":"private"},"date":1,"text":"/help"}}`
	callback     = `{"update_id":9003,"callback_query":{"id":"cb-1","from":{"id":42,"is_bot":false,"first_name":"Ann"},"data":"/balance","message":{"message_id":7,"from":{"id":1,"is_bot":true},"chat":{"id":-100123,"type":"group"},"date":1,"text":"menu"}}}`
)

func config() map[string]map[string]string {
	return map[string]map[string]string{
		"secrets":  {TokenKey: testToken, SecretKey: testSecret},
		"settings": {BotNameKey: "@SubFlowBot", AppNameKey: "ledger"},
	}
}

func adapter(recorder *kittest.Recorder) *platform {
	c := config()
	return newPlatform(chatbot.Config{Secrets: c["secrets"], Settings: c["settings"], HTTPClient: recorder.Client()})
}

func inbound(secret, body string) chatbot.Inbound {
	header := http.Header{}
	header.Set(secretHeader, secret)
	return chatbot.Inbound{Header: header, Body: []byte(body)}
}

func receive(t *testing.T, p *platform, body string) chatbot.Delivery {
	t.Helper()
	delivery, err := p.Receive(context.Background(), inbound(testSecret, body))
	if err != nil {
		t.Fatal(err)
	}
	return delivery
}

func TestRejectsWrongSecret(t *testing.T) {
	p := adapter(kittest.NewRecorder())
	for _, secret := range []string{"", "wrong", testSecret + "x"} {
		if _, err := p.Receive(context.Background(), inbound(secret, privateText)); !errors.Is(err, chatbot.ErrUnauthorized) {
			t.Errorf("secret %q: %v", secret, err)
		}
	}
	unconfigured := newPlatform(chatbot.Config{})
	if _, err := unconfigured.Receive(context.Background(), inbound("", privateText)); !errors.Is(err, chatbot.ErrUnauthorized) {
		t.Errorf("unconfigured: %v", err)
	}
}

func TestParsesUpdates(t *testing.T) {
	p := adapter(kittest.NewRecorder())
	group := receive(t, p, groupMessage).Events[0]
	want := chatbot.Event{ID: "9001", ChatID: "-100123", UserID: "42", UserName: "Ann Lee", Locale: "en", Text: "/add 120 lunch"}
	if group != want {
		t.Errorf("group = %+v", group)
	}
	if private := receive(t, p, privateText).Events[0]; !private.Private || private.Text != "/help" {
		t.Errorf("private = %+v", private)
	}
	button := receive(t, p, callback).Events[0]
	if button.Text != "/balance" || button.UserID != "42" || button.ChatID != "-100123" || button.Private {
		t.Errorf("button = %+v", button)
	}
}

// Text that is nobody's command still reaches the dispatcher without a sender,
// so an exposed linking code in it is revoked.
func TestUnactionableTextHasNoSender(t *testing.T) {
	p := adapter(kittest.NewRecorder())
	for name, body := range map[string]string{
		"other bot": `{"update_id":1,"message":{"from":{"id":42},"chat":{"id":-1,"type":"group"},"text":"/link@OtherBot CODE"}}`,
		"caption":   `{"update_id":2,"message":{"from":{"id":42},"chat":{"id":-1,"type":"group"},"caption":"CODE"}}`,
		"edit":      `{"update_id":3,"edited_message":{"from":{"id":42},"chat":{"id":-1,"type":"group"},"text":"CODE"}}`,
		"anonymous": `{"update_id":4,"message":{"from":{"id":1087968824,"is_bot":true},"sender_chat":{"id":-1},"chat":{"id":-1,"type":"group"},"text":"/add 1 x"}}`,
	} {
		events := receive(t, p, body).Events
		if len(events) != 1 || events[0].UserID != "" || events[0].Text == "" {
			t.Errorf("%s: %+v", name, events)
		}
	}
	if events := receive(t, p, `{"update_id":5,"message":{"from":{"id":42},"chat":{"id":1,"type":"private"}}}`).Events; len(events) != 0 {
		t.Errorf("a message without text: %+v", events)
	}
}

func TestRepliesWithButtons(t *testing.T) {
	recorder := kittest.NewRecorder()
	p := adapter(recorder)
	delivery := receive(t, p, callback)
	reply := chatbot.Reply{Text: "hi", Buttons: []chatbot.Button{
		{Label: "cmd", Command: "/settle"},
		{Label: "app", URL: "https://t.me/SubFlowBot/ledger?startapp=b1", WebApp: true},
		{Label: "too long", Command: "/" + strings.Repeat("x", 64)},
	}}
	response, err := p.Respond(context.Background(), delivery, []chatbot.Outcome{{Event: delivery.Events[0], Reply: reply}})
	if err != nil || response.Status != http.StatusOK {
		t.Fatal(response, err)
	}
	calls := recorder.Calls()
	if len(calls) != 2 || calls[0].URL != "https://api.telegram.org/bot"+testToken+"/answerCallbackQuery" || !strings.HasSuffix(calls[1].URL, "/sendMessage") {
		t.Fatalf("calls = %+v", calls)
	}
	want := `"reply_markup":{"inline_keyboard":[[{"callback_data":"/settle","text":"cmd"}],[{"text":"app","url":"https://t.me/SubFlowBot/ledger?startapp=b1"}]]}`
	if !strings.Contains(calls[1].Body, want) || calls[1].JSON(t)["chat_id"] != "-100123" {
		t.Errorf("body = %s", calls[1].Body)
	}
}

func TestWebAppButtonOnlyInPrivateChats(t *testing.T) {
	recorder := kittest.NewRecorder()
	p := adapter(recorder)
	reply := chatbot.Reply{Text: "x", Buttons: []chatbot.Button{{Label: "open", URL: "https://subflow.example/chat-web", WebApp: true}}}
	for _, chatID := range []string{"42", "-100123"} {
		if err := p.Push(context.Background(), chatID, reply); err != nil {
			t.Fatal(err)
		}
	}
	calls := recorder.Calls()
	if !strings.Contains(calls[0].Body, `"web_app":{"url":"https://subflow.example/chat-web"}`) || strings.Contains(calls[1].Body, "web_app") {
		t.Errorf("bodies = %s / %s", calls[0].Body, calls[1].Body)
	}
}

func TestPrivateReplyNeverGoesToAGroup(t *testing.T) {
	recorder := kittest.NewRecorder()
	p := adapter(recorder)
	delivery := receive(t, p, groupMessage)
	if _, err := p.Respond(context.Background(), delivery, []chatbot.Outcome{{Event: delivery.Events[0], Reply: chatbot.Reply{Text: "secret", Private: true}}}); err != nil {
		t.Fatal(err)
	}
	if got := recorder.Calls()[0].JSON(t)["chat_id"]; got != "42" {
		t.Errorf("sent to %v", got)
	}
}

func TestFailuresDoNotQuoteTheToken(t *testing.T) {
	for _, status := range []int{0, http.StatusForbidden} {
		recorder := kittest.NewRecorder()
		recorder.Fail("sendMessage", status)
		err := adapter(recorder).Push(context.Background(), "1", chatbot.Reply{Text: "x"})
		if err == nil || strings.Contains(err.Error(), "test-token") {
			t.Errorf("status %d: %v", status, err)
		}
	}
}

func TestMiniAppAddress(t *testing.T) {
	p := adapter(kittest.NewRecorder())
	if address, ok := p.MiniAppAddress("https://subflow.example/chat-web?binding=abc", "abc"); !ok || address != "https://t.me/SubFlowBot/ledger?startapp=abc" {
		t.Error(address, ok)
	}
	p.appName = ""
	if _, ok := p.MiniAppAddress("x", "abc"); ok {
		t.Error("linked a mini app that is not set up")
	}
}

func initData(token string, signed time.Time, sender string) url.Values {
	values := url.Values{"auth_date": {strconv.FormatInt(signed.Unix(), 10)}, "query_id": {"q1"}, "signature": {"sig"}, "user": {sender}}
	lines := []string{}
	for key := range values {
		lines = append(lines, key+"="+values.Get(key))
	}
	slices.Sort(lines)
	values.Set("hash", hex.EncodeToString(initDataMAC(token, strings.Join(lines, "\n"))))
	return values
}

func TestVerifiesInitData(t *testing.T) {
	p := adapter(kittest.NewRecorder())
	sender := `{"id":42,"first_name":"Ann","last_name":"Lee"}`
	identity, err := p.VerifyCredential(context.Background(), initData(testToken, time.Now(), sender).Encode())
	if err != nil || identity.ExternalID != "42" || identity.DisplayName != "Ann Lee" || identity.Platform != Name {
		t.Fatal(identity, err)
	}
	tampered := initData(testToken, time.Now(), sender)
	tampered.Set("user", `{"id":43,"first_name":"Eve"}`)
	unsigned := initData(testToken, time.Now(), sender)
	unsigned.Del("hash")
	for name, values := range map[string]url.Values{
		"tampered":    tampered,
		"unsigned":    unsigned,
		"other bot":   initData("999:other", time.Now(), sender),
		"expired":     initData(testToken, time.Now().Add(-2*time.Hour), sender),
		"from future": initData(testToken, time.Now().Add(time.Hour), sender),
		"a bot":       initData(testToken, time.Now(), `{"id":1,"is_bot":true}`),
		"nobody":      initData(testToken, time.Now(), ``),
	} {
		if _, err := p.VerifyCredential(context.Background(), values.Encode()); !errors.Is(err, chatbot.ErrUnauthorized) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestDispatch(t *testing.T) {
	recorder := kittest.NewRecorder()
	c := config()
	facade := &kittest.Facade{Exposed: "CODE", Config: application.ChatPlatformConfig{Enabled: true, Secrets: c["secrets"], Settings: c["settings"]}}
	dispatcher := kittest.Dispatcher(facade, recorder, Descriptor())
	for range 2 {
		if _, err := dispatcher.Handle(context.Background(), Name, inbound(testSecret, privateText)); err != nil {
			t.Fatal(err)
		}
	}
	if calls := recorder.Calls(); len(calls) != 1 {
		t.Fatalf("a redelivery answered again: %+v", calls)
	}
	exposed := `{"update_id":10,"message":{"from":{"id":42},"chat":{"id":-1,"type":"group"},"caption":"CODE"}}`
	if _, err := dispatcher.Handle(context.Background(), Name, inbound(testSecret, exposed)); err != nil {
		t.Fatal(err)
	}
	if calls := recorder.Calls(); len(calls) != 2 || calls[1].JSON(t)["chat_id"] != "-1" {
		t.Fatalf("an exposed code was not answered: %+v", calls)
	}
	if _, err := dispatcher.Handle(context.Background(), Name, inbound("wrong", privateText)); !errors.Is(err, chatbot.ErrUnauthorized) {
		t.Fatal(err)
	}
	if last := facade.Audits[len(facade.Audits)-1]; last != application.AuditChatWebhookRefused+":failure" {
		t.Error("refusal was not audited:", facade.Audits)
	}
}

func TestSupergroupUpgradeMovesTheChat(t *testing.T) {
	p := adapter(kittest.NewRecorder())
	for _, body := range []string{
		`{"update_id":1,"message":{"message_id":1,"chat":{"id":-4001,"type":"group"},"date":1,"migrate_to_chat_id":-1005002}}`,
		`{"update_id":2,"message":{"message_id":1,"sender_chat":{"id":-1005002},"chat":{"id":-1005002,"type":"supergroup"},"date":1,"migrate_from_chat_id":-4001}}`,
	} {
		events := receive(t, p, body).Events
		if len(events) != 1 || events[0].ChatID != "-4001" || events[0].MovedTo != "-1005002" || events[0].Text != "" {
			t.Errorf("events = %+v", events)
		}
	}
}
