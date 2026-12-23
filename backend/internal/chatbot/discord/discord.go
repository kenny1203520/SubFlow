// Package discord adapts Discord interactions, delivered over HTTP, to the
// chat bot. Discord waits three seconds for an answer, so Receive defers each
// verified command and Respond fills in the deferred message.
package discord

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"subflow/internal/chatbot"
	"subflow/internal/chatbot/adapterkit"
	"subflow/internal/domain"
)

const (
	Name = "discord"

	TokenKey     = "bot_token"
	PublicKeyKey = "public_key"
	AppIDKey     = "application_id"

	signatureHeader = "X-Signature-Ed25519"
	timestampHeader = "X-Signature-Timestamp"
	apiHost         = "https://discord.com/api/v10"

	maxText    = 2000
	maxLabel   = 80
	maxCommand = 100
	maxLink    = 512

	interactionPing      = 1
	interactionCommand   = 2
	interactionComponent = 3

	responsePong     = 1
	responseMessage  = 4
	responseDeferred = 5

	flagEphemeral = 1 << 6

	deferTimeout = 2 * time.Second
)

var (
	// Ids and interaction tokens become parts of API paths.
	snowflake  = regexp.MustCompile(`^[0-9]{1,32}$`)
	tokenShape = regexp.MustCompile(`^[A-Za-z0-9._-]{1,512}$`)

	// privateCommands answer with what only the sender may read. The choice
	// is made when deferring, before the command runs.
	privateCommands = []string{"/link", "/unlink", "/web"}

	errBody = errors.New("unreadable discord interaction")
)

func init() { chatbot.Register(Descriptor()) }

// Descriptor describes the settings the adapter needs.
func Descriptor() chatbot.Descriptor {
	return chatbot.Descriptor{
		Spec: domain.ChatPlatformSpec{Name: Name, Fields: []domain.ChatPlatformField{
			{Key: TokenKey, Secret: true, Required: true},
			{Key: PublicKeyKey, Required: true},
			{Key: AppIDKey, Required: true},
			// Read by the command that opens a group.
			{Key: "timezone"},
		}},
		New: func(config chatbot.Config) (chatbot.Platform, error) { return newPlatform(config), nil },
	}
}

type platform struct {
	token, appID string
	publicKey    ed25519.PublicKey
	api          adapterkit.Client
}

func newPlatform(config chatbot.Config) *platform {
	p := &platform{token: config.Secrets[TokenKey], appID: config.Settings[AppIDKey], api: adapterkit.NewClient(config.HTTPClient)}
	if key, err := hex.DecodeString(config.Settings[PublicKeyKey]); err == nil && len(key) == ed25519.PublicKeySize {
		p.publicKey = key
	}
	if !snowflake.MatchString(p.appID) {
		p.appID = ""
	}
	return p
}

func (p *platform) Name() string { return Name }

// Capabilities: ephemeral messages are seen by the sender alone, and PocketBase
// Discord logins use the same user ids as interactions.
func (p *platform) Capabilities() chatbot.Capabilities {
	return chatbot.Capabilities{PrivateReplies: true, OAuthProvider: Name}
}

type user struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	GlobalName string `json:"global_name"`
}

type interaction struct {
	ID      string `json:"id"`
	Type    int    `json:"type"`
	Token   string `json:"token"`
	GuildID string `json:"guild_id"`
	Channel struct {
		ID   string `json:"id"`
		Type int    `json:"type"`
	} `json:"channel"`
	ChannelID string `json:"channel_id"`
	Context   *int   `json:"context"`
	Locale    string `json:"locale"`
	Member    *struct {
		Nick string `json:"nick"`
		User user   `json:"user"`
	} `json:"member"`
	User *user `json:"user"`
	Data struct {
		Name     string `json:"name"`
		CustomID string `json:"custom_id"`
		Options  []struct {
			Value any `json:"value"`
		} `json:"options"`
	} `json:"data"`
}

// private reports a direct message with the bot. Group DMs have no guild
// either, so the absence of one proves nothing.
func (in interaction) private() bool {
	if in.GuildID != "" {
		return false
	}
	if in.Context != nil {
		return *in.Context == 1
	}
	return in.Channel.Type == 1
}

// commandLine turns a slash command or button into the text the router reads.
func (in interaction) commandLine() string {
	if in.Type == interactionComponent {
		return in.Data.CustomID
	}
	words := []string{"/" + in.Data.Name}
	for _, option := range in.Data.Options {
		switch value := option.Value.(type) {
		case string:
			words = append(words, value)
		case float64:
			words = append(words, strconv.FormatFloat(value, 'f', -1, 64))
		}
	}
	return strings.Join(words, " ")
}

// pending is the interaction waiting for its answer.
type pending struct {
	token string
	// deferred: Discord already shows a placeholder to be edited.
	deferred  bool
	ephemeral bool
}

func (p *platform) verified(inbound chatbot.Inbound) bool {
	signature, err := hex.DecodeString(inbound.Header.Get(signatureHeader))
	timestamp := inbound.Header.Get(timestampHeader)
	if err != nil || len(signature) != ed25519.SignatureSize || timestamp == "" || p.publicKey == nil {
		return false
	}
	return ed25519.Verify(p.publicKey, append([]byte(timestamp), inbound.Body...), signature)
}

func (p *platform) Receive(ctx context.Context, inbound chatbot.Inbound) (chatbot.Delivery, error) {
	if !p.verified(inbound) {
		return chatbot.Delivery{}, chatbot.ErrUnauthorized
	}
	var in interaction
	if err := json.Unmarshal(inbound.Body, &in); err != nil {
		return chatbot.Delivery{}, errBody
	}
	if in.Type == interactionPing {
		response, err := jsonResponse(map[string]any{"type": responsePong})
		return chatbot.Delivery{Response: &response}, err
	}
	sender, name := in.User, ""
	if in.Member != nil {
		sender, name = &in.Member.User, in.Member.Nick
	}
	if in.Type != interactionCommand && in.Type != interactionComponent || sender == nil ||
		!snowflake.MatchString(in.ID) || !tokenShape.MatchString(in.Token) {
		return chatbot.Delivery{}, errBody
	}
	for _, candidate := range []string{name, sender.GlobalName, sender.Username} {
		if name = candidate; name != "" {
			break
		}
	}
	chatID := in.ChannelID
	if chatID == "" {
		chatID = in.Channel.ID
	}
	event := chatbot.Event{ID: in.ID, ChatID: chatID, UserID: sender.ID, UserName: name, Text: in.commandLine(), Locale: in.Locale, Private: in.private()}

	word, _, _ := strings.Cut(event.Text, " ")
	state := pending{token: in.Token, ephemeral: slices.Contains(privateCommands, word)}
	data := map[string]any{}
	if state.ephemeral {
		data["flags"] = flagEphemeral
	}
	// When deferring fails, Respond answers in the webhook response instead.
	deferCtx, cancel := context.WithTimeout(ctx, deferTimeout)
	defer cancel()
	state.deferred = p.api.JSON(deferCtx, http.MethodPost, apiHost+"/interactions/"+in.ID+"/"+in.Token+"/callback", nil,
		map[string]any{"type": responseDeferred, "data": data}, nil) == nil
	return chatbot.Delivery{Events: []chatbot.Event{event}, State: state}, nil
}

func jsonResponse(body any) (chatbot.Response, error) {
	raw, err := json.Marshal(body)
	return chatbot.Response{Status: http.StatusOK, ContentType: "application/json", Body: raw}, err
}

func (p *platform) Respond(ctx context.Context, delivery chatbot.Delivery, outcomes []chatbot.Outcome) (chatbot.Response, error) {
	state, ok := delivery.State.(pending)
	if !ok || len(outcomes) != 1 {
		return chatbot.Response{Status: http.StatusOK}, nil
	}
	reply, private := outcomes[0].Reply, outcomes[0].Event.Private
	// A private reply in a shared channel must be ephemeral.
	hide := state.ephemeral || reply.Private && !private
	if !state.deferred {
		return inline(reply, hide)
	}
	webhook := apiHost + "/webhooks/" + url.PathEscape(p.appID) + "/" + state.token
	original := webhook + "/messages/@original"
	accepted := chatbot.Response{Status: http.StatusAccepted}
	if reply.Text == "" {
		return accepted, p.api.JSON(ctx, http.MethodDelete, original, nil, nil, nil)
	}
	messages := render(reply)
	flags := 0
	if hide {
		flags = flagEphemeral
	}
	if hide && !state.ephemeral {
		// The placeholder is already public, so it gets no content and the
		// reply goes in an ephemeral follow-up.
		if err := p.api.JSON(ctx, http.MethodPatch, original, nil, message{Content: "🔒"}.body(0), nil); err != nil {
			return accepted, err
		}
	} else {
		if err := p.api.JSON(ctx, http.MethodPatch, original, nil, messages[0].body(0), nil); err != nil {
			return accepted, err
		}
		messages = messages[1:]
	}
	for _, next := range messages {
		if err := p.api.JSON(ctx, http.MethodPost, webhook, nil, next.body(flags), nil); err != nil {
			return accepted, err
		}
	}
	return accepted, nil
}

// Abandon implements chatbot.Abandoner: it fills the deferred placeholder,
// which would otherwise keep saying the bot is thinking.
func (p *platform) Abandon(ctx context.Context, delivery chatbot.Delivery, reply chatbot.Reply) error {
	state, ok := delivery.State.(pending)
	if !ok || !state.deferred {
		return nil
	}
	return p.api.JSON(ctx, http.MethodPatch, apiHost+"/webhooks/"+url.PathEscape(p.appID)+"/"+state.token+"/messages/@original", nil, message{Content: reply.Text}.body(0), nil)
}

// inline answers in the webhook response, which holds a single message.
func inline(reply chatbot.Reply, hide bool) (chatbot.Response, error) {
	value := message{Content: "✓"}
	if reply.Text == "" {
		hide = true
	} else {
		value = render(reply)[0]
		value.Content = adapterkit.Truncate(reply.Text, maxText)
		value.Components = components(reply.Buttons)
	}
	flags := 0
	if hide {
		flags = flagEphemeral
	}
	return jsonResponse(map[string]any{"type": responseMessage, "data": value.body(flags)})
}

type message struct {
	Content    string
	Components []map[string]any
}

// body never lets member or group names mention anyone.
func (m message) body(flags int) map[string]any {
	body := map[string]any{"content": m.Content, "allowed_mentions": map[string]any{"parse": []string{}}}
	if len(m.Components) > 0 {
		body["components"] = m.Components
	}
	if flags != 0 {
		body["flags"] = flags
	}
	return body
}

// render splits a reply into messages, with the buttons under the last one.
func render(reply chatbot.Reply) []message {
	var messages []message
	for _, part := range adapterkit.Split(reply.Text, maxText) {
		messages = append(messages, message{Content: part})
	}
	if len(messages) > 0 {
		messages[len(messages)-1].Components = components(reply.Buttons)
	}
	return messages
}

// components lays buttons out five to a row, five rows at most.
func components(buttons []chatbot.Button) []map[string]any {
	var row, rows []map[string]any
	used := map[string]bool{}
	flush := func() {
		if len(row) > 0 && len(rows) < 5 {
			rows = append(rows, map[string]any{"type": 1, "components": row})
		}
		row = nil
	}
	for _, button := range buttons {
		value := map[string]any{"type": 2, "label": adapterkit.Truncate(button.Label, maxLabel)}
		switch {
		case button.URL != "" && len(button.URL) <= maxLink:
			value["style"], value["url"] = 5, button.URL
		case button.URL == "" && button.Command != "" && len(button.Command) <= maxCommand && !used[button.Command]:
			value["style"], value["custom_id"] = 2, button.Command
			used[button.Command] = true
		default:
			continue
		}
		if row = append(row, value); len(row) == 5 {
			flush()
		}
	}
	flush()
	return rows
}

// Push implements chatbot.Pusher with the bot token.
func (p *platform) Push(ctx context.Context, chatID string, reply chatbot.Reply) error {
	if p.token == "" || !snowflake.MatchString(chatID) {
		return domain.ErrConfiguration
	}
	header := http.Header{"Authorization": {"Bot " + p.token}}
	for _, next := range render(reply) {
		if err := p.api.JSON(ctx, http.MethodPost, apiHost+"/channels/"+chatID+"/messages", header, next.body(0), nil); err != nil {
			return err
		}
	}
	return nil
}
