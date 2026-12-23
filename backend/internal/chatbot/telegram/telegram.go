// Package telegram adapts the Telegram Bot API to the chat bot.
package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"subflow/internal/chatbot"
	"subflow/internal/chatbot/adapterkit"
	"subflow/internal/domain"
)

const (
	Name = "telegram"

	TokenKey   = "bot_token"
	SecretKey  = "webhook_secret"
	BotNameKey = "bot_username"
	AppNameKey = "mini_app_name"

	secretHeader = "X-Telegram-Bot-Api-Secret-Token"
	apiHost      = "https://api.telegram.org"
	maxText      = 4096
	maxCallback  = 64
)

var (
	// The token is part of every API path, so its shape is checked.
	tokenShape = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`)
	startParam = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

	errBody = errors.New("unreadable telegram update")
)

func init() { chatbot.Register(Descriptor()) }

// Descriptor describes the settings the adapter needs.
func Descriptor() chatbot.Descriptor {
	return chatbot.Descriptor{
		Spec: domain.ChatPlatformSpec{Name: Name, Fields: []domain.ChatPlatformField{
			{Key: TokenKey, Secret: true, Required: true},
			{Key: SecretKey, Secret: true, Required: true},
			{Key: BotNameKey, Required: true},
			{Key: AppNameKey},
			// Read by the command that opens a group.
			{Key: "timezone"},
		}},
		New: func(config chatbot.Config) (chatbot.Platform, error) { return newPlatform(config), nil },
	}
}

type platform struct {
	token, secret    string
	botName, appName string
	api              adapterkit.Client
}

func newPlatform(config chatbot.Config) *platform {
	token := config.Secrets[TokenKey]
	if !tokenShape.MatchString(token) {
		token = ""
	}
	return &platform{
		token: token, secret: config.Secrets[SecretKey],
		botName: strings.TrimPrefix(config.Settings[BotNameKey], "@"), appName: config.Settings[AppNameKey],
		api: adapterkit.NewClient(config.HTTPClient),
	}
}

func (p *platform) Name() string { return Name }

// Capabilities: Telegram has no message only one member of a group can see,
// and its user ids match no PocketBase provider.
func (p *platform) Capabilities() chatbot.Capabilities { return chatbot.Capabilities{} }

type user struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
	Language  string `json:"language_code"`
}

func (u user) displayName() string {
	if name := strings.TrimSpace(u.FirstName + " " + u.LastName); name != "" {
		return name
	}
	return u.Username
}

type message struct {
	Chat struct {
		ID   int64  `json:"id"`
		Type string `json:"type"`
	} `json:"chat"`
	From       *user           `json:"from"`
	SenderChat json.RawMessage `json:"sender_chat"`
	Text       string          `json:"text"`
	Caption    string          `json:"caption"`
	ThreadID   int64           `json:"message_thread_id"`
	IsTopic    bool            `json:"is_topic_message"`
	// A group that becomes a supergroup is told its new id in the old chat,
	// and the supergroup its old one.
	MigrateTo   int64 `json:"migrate_to_chat_id"`
	MigrateFrom int64 `json:"migrate_from_chat_id"`
}

type update struct {
	ID            int64    `json:"update_id"`
	Message       *message `json:"message"`
	EditedMessage *message `json:"edited_message"`
	Callback      *struct {
		ID      string   `json:"id"`
		From    user     `json:"from"`
		Data    string   `json:"data"`
		Message *message `json:"message"`
	} `json:"callback_query"`
}

// origin is what answering an event needs besides the event.
type origin struct {
	callbackID string
	threadID   int64
}

func (p *platform) Receive(_ context.Context, inbound chatbot.Inbound) (chatbot.Delivery, error) {
	if !adapterkit.SecretEqual(inbound.Header.Get(secretHeader), p.secret) {
		return chatbot.Delivery{}, chatbot.ErrUnauthorized
	}
	var body update
	if err := json.Unmarshal(inbound.Body, &body); err != nil || body.ID == 0 {
		return chatbot.Delivery{}, errBody
	}
	event := chatbot.Event{ID: strconv.FormatInt(body.ID, 10)}
	if moved := body.Message; moved != nil && (moved.MigrateTo != 0 || moved.MigrateFrom != 0) {
		from, to := moved.Chat.ID, moved.MigrateTo
		if to == 0 {
			from, to = moved.MigrateFrom, moved.Chat.ID
		}
		event.ChatID, event.MovedTo = strconv.FormatInt(from, 10), strconv.FormatInt(to, 10)
		return chatbot.Delivery{Events: []chatbot.Event{event}}, nil
	}
	var from origin
	var source *message
	switch {
	case body.Callback != nil && body.Callback.Message != nil:
		source = body.Callback.Message
		from.callbackID = body.Callback.ID
		sender := body.Callback.From
		event.UserID, event.UserName, event.Locale = strconv.FormatInt(sender.ID, 10), sender.displayName(), sender.Language
		event.Text = body.Callback.Data
	case body.Message != nil:
		source = body.Message
		event.Text = source.Text
		// Posts by bots, channels and anonymous admins are nobody's command.
		if sender := source.From; sender != nil && !sender.IsBot && source.SenderChat == nil {
			event.UserID, event.UserName, event.Locale = strconv.FormatInt(sender.ID, 10), sender.displayName(), sender.Language
		}
		text, ours := p.address(source.Text)
		if ours && source.Text != "" {
			event.Text = text
		} else {
			// Another bot's command, or a caption: nothing to run, but the
			// text is still checked for an exposed linking code.
			event.UserID = ""
			if source.Text == "" {
				event.Text = source.Caption
			}
		}
	case body.EditedMessage != nil:
		// Editing never runs a command again.
		source = body.EditedMessage
		event.Text = source.Text + source.Caption
	}
	if source == nil || event.Text == "" {
		return chatbot.Delivery{}, nil
	}
	event.ChatID = strconv.FormatInt(source.Chat.ID, 10)
	event.Private = source.Chat.Type == "private"
	if source.IsTopic {
		from.threadID = source.ThreadID
	}
	return chatbot.Delivery{Events: []chatbot.Event{event}, State: from}, nil
}

// address removes the "@botname" of a command meant for this bot and reports
// false for one meant for another.
func (p *platform) address(text string) (string, bool) {
	if !strings.HasPrefix(text, "/") {
		return text, true
	}
	end := strings.IndexFunc(text, func(r rune) bool { return r == ' ' || r == '\n' || r == '\t' })
	if end < 0 {
		end = len(text)
	}
	command, name, addressed := strings.Cut(text[:end], "@")
	if !addressed {
		return text, true
	}
	if !strings.EqualFold(name, p.botName) {
		return text, false
	}
	return command + text[end:], true
}

func (p *platform) Respond(ctx context.Context, delivery chatbot.Delivery, outcomes []chatbot.Outcome) (chatbot.Response, error) {
	from, _ := delivery.State.(origin)
	var failures []error
	for _, outcome := range outcomes {
		if from.callbackID != "" {
			// Stops the button's progress spinner, even with nothing to say.
			failures = append(failures, p.call(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": from.callbackID}))
		}
		if outcome.Reply.Text == "" {
			continue
		}
		chatID, private, threadID := outcome.Event.ChatID, outcome.Event.Private, from.threadID
		if outcome.Reply.Private && !private {
			chatID, private, threadID = outcome.Event.UserID, true, 0
		}
		failures = append(failures, p.send(ctx, chatID, threadID, private, outcome.Reply))
	}
	return chatbot.Response{Status: http.StatusOK}, errors.Join(failures...)
}

// Push implements chatbot.Pusher. Private chats have positive ids.
func (p *platform) Push(ctx context.Context, chatID string, reply chatbot.Reply) error {
	return p.send(ctx, chatID, 0, !strings.HasPrefix(chatID, "-"), reply)
}

func (p *platform) send(ctx context.Context, chatID string, threadID int64, private bool, reply chatbot.Reply) error {
	parts := adapterkit.Split(reply.Text, maxText)
	for i, part := range parts {
		body := map[string]any{
			"chat_id": chatID, "text": part,
			// Previews would make Telegram fetch the linked page.
			"link_preview_options": map[string]any{"is_disabled": true},
		}
		if threadID != 0 {
			body["message_thread_id"] = threadID
		}
		if rows := keyboard(reply.Buttons, private); i == len(parts)-1 && len(rows) > 0 {
			body["reply_markup"] = map[string]any{"inline_keyboard": rows}
		}
		if err := p.call(ctx, "sendMessage", body); err != nil {
			return err
		}
	}
	return nil
}

// keyboard puts one button on each row. Telegram accepts web_app buttons only
// in private chats, and opens t.me mini app links from ordinary URL buttons.
func keyboard(buttons []chatbot.Button, private bool) [][]map[string]any {
	rows := [][]map[string]any{}
	for _, button := range buttons {
		value := map[string]any{"text": button.Label}
		switch {
		case button.URL != "" && button.WebApp && private && !strings.HasPrefix(button.URL, "https://t.me/"):
			value["web_app"] = map[string]any{"url": button.URL}
		case button.URL != "":
			value["url"] = button.URL
		case button.Command != "" && len(button.Command) <= maxCallback:
			value["callback_data"] = button.Command
		default:
			continue
		}
		rows = append(rows, []map[string]any{value})
	}
	return rows
}

func (p *platform) call(ctx context.Context, method string, body any) error {
	if p.token == "" {
		return domain.ErrConfiguration
	}
	return p.api.JSON(ctx, http.MethodPost, apiHost+"/bot"+p.token+"/"+method, nil, body, nil)
}

// MiniAppAddress implements chatbot.MiniAppLinker with a direct link, which
// also works in groups. The web page reads the binding from start_param.
func (p *platform) MiniAppAddress(_, bindingID string) (string, bool) {
	if p.botName == "" || p.appName == "" || !startParam.MatchString(bindingID) {
		return "", false
	}
	return "https://t.me/" + p.botName + "/" + p.appName + "?startapp=" + bindingID, true
}
