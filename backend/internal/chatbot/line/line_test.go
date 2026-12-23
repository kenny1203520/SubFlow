package line

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"subflow/internal/application"
	"subflow/internal/chatbot"
	"subflow/internal/chatbot/adapterkit/kittest"
)

const (
	testSecret = "test-channel-secret"
	testToken  = "test-access-token"

	batch = `{"destination":"Ubot","events":[
{"type":"message","mode":"active","webhookEventId":"01A","deliveryContext":{"isRedelivery":false},"replyToken":"r1","source":{"type":"group","groupId":"C1","userId":"U1"},"message":{"id":"1","type":"text","text":"記帳 120 午餐"}},
{"type":"postback","mode":"active","webhookEventId":"01B","replyToken":"r2","source":{"type":"room","roomId":"R1","userId":"U2"},"postback":{"data":"/balance"}},
{"type":"message","mode":"active","webhookEventId":"01C","replyToken":"r3","source":{"type":"user","userId":"U1"},"message":{"id":"2","type":"text","text":"/help"}},
{"type":"message","mode":"active","webhookEventId":"01D","replyToken":"r4","source":{"type":"group","groupId":"C1","userId":"U1"},"message":{"id":"3","type":"sticker"}},
{"type":"message","mode":"standby","webhookEventId":"01E","source":{"type":"group","groupId":"C1","userId":"U1"},"message":{"id":"4","type":"text","text":"/help"}},
{"type":"follow","webhookEventId":"01F","source":{"type":"user","userId":"U1"}}]}`
	help = `{"events":[{"type":"message","mode":"active","webhookEventId":"01H","deliveryContext":{"isRedelivery":%t},"replyToken":"r9","source":{"type":"user","userId":"U1"},"message":{"type":"text","text":"/help"}}]}`
)

func config() (map[string]string, map[string]string) {
	return map[string]string{SecretKey: testSecret, TokenKey: testToken},
		map[string]string{LIFFKey: "1234567890-AbCdEfGh", LoginChannelKey: "1234567890"}
}

func adapter(recorder *kittest.Recorder) *platform {
	secrets, settings := config()
	return newPlatform(chatbot.Config{Secrets: secrets, Settings: settings, HTTPClient: recorder.Client()})
}

func signed(body string) chatbot.Inbound {
	mac := hmac.New(sha256.New, []byte(testSecret))
	mac.Write([]byte(body))
	header := http.Header{}
	header.Set(signatureHeader, base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	return chatbot.Inbound{Header: header, Body: []byte(body)}
}

func TestRejectsBadSignatures(t *testing.T) {
	recorder := kittest.NewRecorder()
	p := adapter(recorder)
	tampered := signed(batch)
	tampered.Body = []byte(strings.Replace(batch, "120", "999", 1))
	for name, inbound := range map[string]chatbot.Inbound{"tampered": tampered, "unsigned": {Header: http.Header{}, Body: []byte(batch)}} {
		if _, err := p.Receive(context.Background(), inbound); !errors.Is(err, chatbot.ErrUnauthorized) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := newPlatform(chatbot.Config{}).Receive(context.Background(), signed(batch)); !errors.Is(err, chatbot.ErrUnauthorized) {
		t.Error("unconfigured:", err)
	}
	if len(recorder.Calls()) != 0 {
		t.Error("acted on an unverified request")
	}
}

func TestParsesBatchedEvents(t *testing.T) {
	recorder := kittest.NewRecorder()
	recorder.Answer("/v2/bot/", http.StatusOK, `{"displayName":"安"}`)
	delivery, err := adapter(recorder).Receive(context.Background(), signed(batch))
	if err != nil {
		t.Fatal(err)
	}
	want := []chatbot.Event{
		{ID: "01A", ChatID: "C1", UserID: "U1", UserName: "安", Text: "記帳 120 午餐", ReplyToken: "r1"},
		{ID: "01B", ChatID: "R1", UserID: "U2", UserName: "安", Text: "/balance", ReplyToken: "r2"},
		{ID: "01C", ChatID: "U1", UserID: "U1", UserName: "安", Text: "/help", Private: true, ReplyToken: "r3"},
		{ID: "01E", ChatID: "C1", Text: "/help"},
	}
	if fmt.Sprint(delivery.Events) != fmt.Sprint(want) {
		t.Errorf("events = %+v", delivery.Events)
	}
	var paths []string
	for _, call := range recorder.Calls() {
		paths = append(paths, strings.TrimPrefix(call.URL, apiHost))
	}
	if got := strings.Join(paths, " "); got != "/v2/bot/group/C1/member/U1 /v2/bot/room/R1/member/U2 /v2/bot/profile/U1" {
		t.Error(got)
	}
}

func TestOrdinaryTalkLooksNothingUp(t *testing.T) {
	recorder := kittest.NewRecorder()
	body := `{"events":[{"type":"message","mode":"active","webhookEventId":"1","source":{"type":"group","groupId":"C1","userId":"U1"},"message":{"type":"text","text":"see you tomorrow"}}]}`
	if _, err := adapter(recorder).Receive(context.Background(), signed(body)); err != nil || len(recorder.Calls()) != 0 {
		t.Fatal(err, recorder.Calls())
	}
}

func outcome(reply chatbot.Reply) []chatbot.Outcome {
	return []chatbot.Outcome{{Event: chatbot.Event{ChatID: "C1", UserID: "U1", ReplyToken: "r1"}, Reply: reply}}
}

func TestRepliesWithButtons(t *testing.T) {
	recorder := kittest.NewRecorder()
	p := adapter(recorder)
	reply := chatbot.Reply{Text: "hi", Buttons: []chatbot.Button{{Label: "cmd", Command: "/settle"}, {Label: "web", URL: "https://subflow.example/x"}}}
	if _, err := p.Respond(context.Background(), chatbot.Delivery{}, outcome(reply)); err != nil {
		t.Fatal(err)
	}
	calls := recorder.Calls()
	if len(calls) != 1 || calls[0].URL != apiHost+"/v2/bot/message/reply" || calls[0].Header.Get("Authorization") != "Bearer "+testToken {
		t.Fatalf("%+v", calls)
	}
	for _, want := range []string{`"replyToken":"r1"`, `{"text":"hi","type":"text"}`, `{"data":"/settle","label":"cmd","type":"postback"}`, `{"label":"web","type":"uri","uri":"https://subflow.example/x"}`, `"altText":"hi"`} {
		if !strings.Contains(calls[0].Body, want) {
			t.Errorf("missing %s in %s", want, calls[0].Body)
		}
	}
}

func TestPushesOnlyWhenTheReplyTokenIsRefused(t *testing.T) {
	for status, pushes := range map[int]int{http.StatusBadRequest: 1, http.StatusInternalServerError: 0, 0: 0} {
		recorder := kittest.NewRecorder()
		recorder.Fail("/message/reply", status)
		_, err := adapter(recorder).Respond(context.Background(), chatbot.Delivery{}, outcome(chatbot.Reply{Text: "x"}))
		if got := len(recorder.Calls()) - 1; got != pushes {
			t.Errorf("status %d pushed %d times", status, got)
		}
		if (err == nil) != (pushes == 1) || err != nil && strings.Contains(err.Error(), testToken) {
			t.Errorf("status %d: %v", status, err)
		}
	}
}

func TestPrivateReplyNeverGoesToAGroup(t *testing.T) {
	recorder := kittest.NewRecorder()
	if _, err := adapter(recorder).Respond(context.Background(), chatbot.Delivery{}, outcome(chatbot.Reply{Text: "x", Private: true})); err != nil {
		t.Fatal(err)
	}
	if calls := recorder.Calls(); len(calls) != 1 || calls[0].JSON(t)["to"] != "U1" {
		t.Fatalf("%+v", calls)
	}
}

func TestPushKeepsToFiveMessages(t *testing.T) {
	recorder := kittest.NewRecorder()
	reply := chatbot.Reply{Text: strings.Repeat("a", 6*maxText), Buttons: []chatbot.Button{{Label: "b", Command: "/x"}}}
	if err := adapter(recorder).Push(context.Background(), "C1", reply); err != nil {
		t.Fatal(err)
	}
	if got := recorder.Calls()[0].JSON(t)["messages"].([]any); len(got) != maxMessages {
		t.Error(len(got))
	}
}

func TestMiniAppAddress(t *testing.T) {
	p := adapter(kittest.NewRecorder())
	if address, ok := p.MiniAppAddress("https://subflow.example/chat-web#binding=b1", "b1"); !ok || address != "https://liff.line.me/1234567890-AbCdEfGh?binding=b1&liffId=1234567890-AbCdEfGh&platform=line" {
		t.Error(address, ok)
	}
	p.loginAppID = ""
	if _, ok := p.MiniAppAddress("https://subflow.example/chat-web#binding=b1", "b1"); ok {
		t.Error("linked a LIFF app that cannot verify anyone")
	}
}

func claims(issuerName, audience string, expires time.Time) string {
	return fmt.Sprintf(`{"iss":%q,"sub":"U1","aud":%q,"exp":%d,"name":"Ann"}`, issuerName, audience, expires.Unix())
}

func TestVerifiesIDTokens(t *testing.T) {
	later := time.Now().Add(time.Hour)
	recorder := kittest.NewRecorder()
	recorder.Answer("/oauth2/v2.1/verify", http.StatusOK, claims(issuer, "1234567890", later))
	p := adapter(recorder)
	identity, err := p.VerifyCredential(context.Background(), "header.payload.signature")
	if err != nil || identity.ExternalID != "U1" || identity.DisplayName != "Ann" || identity.Platform != Name {
		t.Fatal(identity, err)
	}
	call := recorder.Calls()[0]
	if call.URL != "https://api.line.me/oauth2/v2.1/verify" || call.Body != "client_id=1234567890&id_token=header.payload.signature" {
		t.Errorf("%+v", call)
	}
	for name, answer := range map[string]struct {
		status int
		body   string
	}{
		"tampered":       {http.StatusBadRequest, `{"error":"invalid_request","error_description":"Invalid IdToken."}`},
		"expired":        {http.StatusOK, claims(issuer, "1234567890", time.Now().Add(-time.Minute))},
		"other audience": {http.StatusOK, claims(issuer, "999", later)},
		"other issuer":   {http.StatusOK, claims("https://evil.example", "1234567890", later)},
		"no answer":      {0, ``},
	} {
		recorder.Answer("/oauth2/v2.1/verify", answer.status, answer.body)
		if _, err := p.VerifyCredential(context.Background(), "a.b.c"); !errors.Is(err, chatbot.ErrUnauthorized) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestDispatchIgnoresRedeliveries(t *testing.T) {
	recorder := kittest.NewRecorder()
	secrets, settings := config()
	facade := &kittest.Facade{Config: application.ChatPlatformConfig{Enabled: true, Secrets: secrets, Settings: settings}}
	dispatcher := kittest.Dispatcher(facade, recorder, Descriptor())
	for _, redelivery := range []bool{false, true} {
		response, err := dispatcher.Handle(context.Background(), Name, signed(fmt.Sprintf(help, redelivery)))
		if err != nil || response.Status != http.StatusOK {
			t.Fatal(response, err)
		}
	}
	replies := 0
	for _, call := range recorder.Calls() {
		if strings.Contains(call.URL, "/message/") {
			replies++
		}
	}
	if replies != 1 {
		t.Error("replies:", replies)
	}
	// The console's "verify" button sends no events.
	if response, err := dispatcher.Handle(context.Background(), Name, signed(`{"destination":"U","events":[]}`)); err != nil || response.Status != http.StatusOK {
		t.Fatal(response, err)
	}
}
