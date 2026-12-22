// Package line adapts the LINE Messaging API and LIFF to the chat bot.
package line

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"subflow/internal/chatbot"
	"subflow/internal/chatbot/adapterkit"
	"subflow/internal/domain"
)

const (
	Name = "line"

	SecretKey       = "channel_secret"
	TokenKey        = "channel_access_token"
	LIFFKey         = "liff_id"
	LoginChannelKey = "login_channel_id"

	signatureHeader = "X-Line-Signature"
	apiHost         = "https://api.line.me"

	maxText     = 5000
	maxMessages = 5
	maxButtons  = 20
	maxLabel    = 40
	maxData     = 300
	maxURI      = 1000
	maxAltText  = 400

	profileTimeout = 2 * time.Second
)

var (
	liffShape = regexp.MustCompile(`^[0-9]+-[A-Za-z0-9]+$`)
	// Ids become parts of API paths.
	idShape = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

	errBody = errors.New("unreadable line webhook")
)

func init() { chatbot.Register(Descriptor()) }

// Descriptor describes the settings the adapter needs. LIFF is optional.
func Descriptor() chatbot.Descriptor {
	return chatbot.Descriptor{
		Spec: domain.ChatPlatformSpec{Name: Name, Fields: []domain.ChatPlatformField{
			{Key: SecretKey, Secret: true, Required: true},
			{Key: TokenKey, Secret: true, Required: true},
			{Key: LIFFKey},
			{Key: LoginChannelKey},
			// Read by the command that opens a group.
			{Key: "timezone"},
		}},
		New: func(config chatbot.Config) (chatbot.Platform, error) { return newPlatform(config), nil },
	}
}

type platform struct {
	secret, token      string
	liffID, loginAppID string
	api                adapterkit.Client
	// commands tells which messages are worth a profile lookup.
	commands *chatbot.Router
}

func newPlatform(config chatbot.Config) *platform {
	p := &platform{
		secret: config.Secrets[SecretKey], token: config.Secrets[TokenKey],
		liffID: config.Settings[LIFFKey], loginAppID: config.Settings[LoginChannelKey],
		api:      adapterkit.NewClient(config.HTTPClient),
		commands: chatbot.NewRouter(chatbot.Commands(nil)...),
	}
	if !liffShape.MatchString(p.liffID) {
		p.liffID = ""
	}
	return p
}

func (p *platform) Name() string { return Name }

// Capabilities: LINE has no message only one member of a group can see, and a
// LINE Login user id matches the bot's only under the same provider.
func (p *platform) Capabilities() chatbot.Capabilities { return chatbot.Capabilities{} }

type source struct {
	Type    string `json:"type"`
	UserID  string `json:"userId"`
	GroupID string `json:"groupId"`
	RoomID  string `json:"roomId"`
}

func (s source) chatID() string {
	switch s.Type {
	case "group":
		return s.GroupID
	case "room":
		return s.RoomID
	}
	return s.UserID
}

type webhook struct {
	Events []struct {
		Type       string `json:"type"`
		ID         string `json:"webhookEventId"`
		ReplyToken string `json:"replyToken"`
		// Mode "standby" means another module owns the chat.
		Mode    string `json:"mode"`
		Source  source `json:"source"`
		Message struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"message"`
		Postback struct {
			Data string `json:"data"`
		} `json:"postback"`
	} `json:"events"`
}

func (p *platform) signed(inbound chatbot.Inbound) bool {
	got, err := base64.StdEncoding.DecodeString(inbound.Header.Get(signatureHeader))
	if err != nil || p.secret == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(p.secret))
	_, _ = mac.Write(inbound.Body)
	return hmac.Equal(got, mac.Sum(nil))
}

func (p *platform) Receive(ctx context.Context, inbound chatbot.Inbound) (chatbot.Delivery, error) {
	if !p.signed(inbound) {
		return chatbot.Delivery{}, chatbot.ErrUnauthorized
	}
	var body webhook
	if err := json.Unmarshal(inbound.Body, &body); err != nil {
		return chatbot.Delivery{}, errBody
	}
	var events []chatbot.Event
	names := map[string]string{}
	// One deadline for all lookups, so a large batch cannot stall the webhook.
	lookups, cancel := context.WithTimeout(ctx, profileTimeout)
	defer cancel()
	for _, value := range body.Events {
		var text string
		switch {
		case value.Type == "message" && value.Message.Type == "text":
			text = value.Message.Text
		case value.Type == "postback":
			text = value.Postback.Data
		default:
			continue
		}
		event := chatbot.Event{ID: value.ID, ChatID: value.Source.chatID(), UserID: value.Source.UserID, Text: text,
			Private: value.Source.Type == "user", ReplyToken: value.ReplyToken}
		if value.Mode == "standby" {
			// Nothing may be run or answered, but an exposed code is revoked.
			event.UserID, event.ReplyToken = "", ""
		}
		if _, _, _, ok := p.commands.Match(event.Text, "", event.Private); ok && event.UserID != "" {
			event.UserName = p.displayName(lookups, value.Source, names)
		}
		events = append(events, event)
	}
	return chatbot.Delivery{Events: events}, nil
}

// displayName reads the sender's profile, which webhooks leave out. Without
// it the member is named generically.
func (p *platform) displayName(ctx context.Context, from source, known map[string]string) string {
	path := "/v2/bot/profile/"
	switch from.Type {
	case "group":
		path = "/v2/bot/group/" + from.GroupID + "/member/"
	case "room":
		path = "/v2/bot/room/" + from.RoomID + "/member/"
	}
	if !idShape.MatchString(from.UserID) || !idShape.MatchString(from.chatID()) {
		return ""
	}
	key := path + from.UserID
	if name, ok := known[key]; ok {
		return name
	}
	var profile struct {
		DisplayName string `json:"displayName"`
	}
	if err := p.api.JSON(ctx, http.MethodGet, apiHost+key, p.authorization(), nil, &profile); err != nil {
		return ""
	}
	known[key] = profile.DisplayName
	return profile.DisplayName
}

func (p *platform) authorization() http.Header {
	return http.Header{"Authorization": {"Bearer " + p.token}}
}

func (p *platform) Respond(ctx context.Context, _ chatbot.Delivery, outcomes []chatbot.Outcome) (chatbot.Response, error) {
	var failures []error
	for _, outcome := range outcomes {
		if outcome.Reply.Text == "" {
			continue
		}
		failures = append(failures, p.answer(ctx, outcome))
	}
	return chatbot.Response{Status: http.StatusOK}, errors.Join(failures...)
}

// answer uses the free reply token and pushes only when LINE refuses it, as it
// does once the token has expired.
func (p *platform) answer(ctx context.Context, outcome chatbot.Outcome) error {
	event, reply := outcome.Event, outcome.Reply
	if reply.Private && !event.Private {
		return p.Push(ctx, event.UserID, reply)
	}
	if event.ReplyToken == "" {
		return p.Push(ctx, event.ChatID, reply)
	}
	err := p.api.JSON(ctx, http.MethodPost, apiHost+"/v2/bot/message/reply", p.authorization(),
		map[string]any{"replyToken": event.ReplyToken, "messages": messages(reply)}, nil)
	var status *adapterkit.StatusError
	if errors.As(err, &status) && status.Status == http.StatusBadRequest {
		return p.Push(ctx, event.ChatID, reply)
	}
	return err
}

// Push implements chatbot.Pusher.
func (p *platform) Push(ctx context.Context, chatID string, reply chatbot.Reply) error {
	if p.token == "" || !idShape.MatchString(chatID) {
		return domain.ErrConfiguration
	}
	return p.api.JSON(ctx, http.MethodPost, apiHost+"/v2/bot/message/push", p.authorization(),
		map[string]any{"to": chatID, "messages": messages(reply)}, nil)
}

// messages is the text, then a Flex bubble holding the buttons. One request
// carries at most five messages.
func messages(reply chatbot.Reply) []map[string]any {
	buttons := flexButtons(reply.Buttons)
	room := maxMessages
	if len(buttons) > 0 {
		room--
	}
	var result []map[string]any
	for _, part := range adapterkit.Split(reply.Text, maxText) {
		if len(result) == room {
			break
		}
		result = append(result, map[string]any{"type": "text", "text": part})
	}
	if len(buttons) > 0 {
		result = append(result, map[string]any{
			"type": "flex", "altText": adapterkit.Truncate(reply.Text, maxAltText),
			"contents": map[string]any{"type": "bubble", "body": map[string]any{"type": "box", "layout": "vertical", "spacing": "sm", "contents": buttons}},
		})
	}
	return result
}

func flexButtons(buttons []chatbot.Button) []map[string]any {
	var result []map[string]any
	for _, button := range buttons {
		action := map[string]any{"label": adapterkit.Truncate(button.Label, maxLabel)}
		switch {
		case button.URL != "" && len(button.URL) <= maxURI:
			action["type"], action["uri"] = "uri", button.URL
		case button.URL == "" && button.Command != "" && len(button.Command) <= maxData:
			action["type"], action["data"] = "postback", button.Command
		default:
			continue
		}
		if result = append(result, map[string]any{"type": "button", "style": "link", "height": "sm", "action": action}); len(result) == maxButtons {
			break
		}
	}
	return result
}

// MiniAppAddress implements chatbot.MiniAppLinker. LIFF carries the query over
// to the endpoint URL, which must be the chat web page. Nothing else tells that
// page it is inside LIFF, so the query names the platform and the LIFF app. It
// is a query and not a fragment because it must survive LINE's login redirect,
// and it holds no secret.
func (p *platform) MiniAppAddress(_, bindingID string) (string, bool) {
	if p.liffID == "" || p.loginAppID == "" || bindingID == "" {
		return "", false
	}
	query := url.Values{"platform": {Name}, "binding": {bindingID}, "liffId": {p.liffID}}
	return "https://liff.line.me/" + p.liffID + "?" + query.Encode(), true
}
