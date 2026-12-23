// Package fake is an in-memory chat platform for tests.
package fake

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"

	"subflow/internal/chatbot"
	"subflow/internal/domain"
)

const (
	Name            = "fake"
	SignatureHeader = "X-Fake-Signature"
	// SecretKey is the required secret setting.
	SecretKey = "token"
)

// Platform records what it was asked to send. Change its exported fields
// before use to imitate other capabilities.
type Platform struct {
	Capability chatbot.Capabilities

	mu     sync.Mutex
	secret string
	pushed map[string][]chatbot.Reply
}

func New() *Platform { return &Platform{pushed: map[string][]chatbot.Reply{}} }

// Descriptor registers this instance, so tests can inspect it.
func (p *Platform) Descriptor() chatbot.Descriptor {
	return chatbot.Descriptor{
		Spec: domain.ChatPlatformSpec{Name: Name, Fields: []domain.ChatPlatformField{{Key: SecretKey, Secret: true, Required: true}, {Key: "timezone"}}},
		New: func(config chatbot.Config) (chatbot.Platform, error) {
			p.mu.Lock()
			defer p.mu.Unlock()
			p.secret = config.Secrets[SecretKey]
			return p, nil
		},
	}
}

func (p *Platform) Name() string                       { return Name }
func (p *Platform) Capabilities() chatbot.Capabilities { return p.Capability }

// Body is the webhook request format.
type Body struct {
	Ping   bool            `json:"ping,omitempty"`
	Events []chatbot.Event `json:"events"`
}

func (p *Platform) Receive(_ context.Context, inbound chatbot.Inbound) (chatbot.Delivery, error) {
	p.mu.Lock()
	secret := p.secret
	p.mu.Unlock()
	if secret == "" || subtle.ConstantTimeCompare([]byte(inbound.Header.Get(SignatureHeader)), []byte(secret)) != 1 {
		return chatbot.Delivery{}, chatbot.ErrUnauthorized
	}
	var body Body
	if err := json.Unmarshal(inbound.Body, &body); err != nil {
		return chatbot.Delivery{}, errors.New("unreadable body")
	}
	if body.Ping {
		return chatbot.Delivery{Response: &chatbot.Response{Status: http.StatusOK, ContentType: "application/json", Body: []byte(`{"pong":true}`)}}, nil
	}
	return chatbot.Delivery{Events: body.Events}, nil
}

func (p *Platform) Respond(_ context.Context, _ chatbot.Delivery, outcomes []chatbot.Outcome) (chatbot.Response, error) {
	replies := make([]chatbot.Reply, len(outcomes))
	for i, outcome := range outcomes {
		replies[i] = outcome.Reply
	}
	body, err := json.Marshal(replies)
	return chatbot.Response{Status: http.StatusOK, ContentType: "application/json", Body: body}, err
}

func (p *Platform) Push(_ context.Context, chatID string, reply chatbot.Reply) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.pushed[chatID] = append(p.pushed[chatID], reply)
	return nil
}

// Pushed returns what was pushed to a chat.
func (p *Platform) Pushed(chatID string) []chatbot.Reply {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]chatbot.Reply(nil), p.pushed[chatID]...)
}

// VerifyCredential accepts "<secret>:<userID>:<name>".
func (p *Platform) VerifyCredential(_ context.Context, credential string) (domain.ChatIdentity, error) {
	p.mu.Lock()
	secret := p.secret
	p.mu.Unlock()
	parts := strings.SplitN(credential, ":", 3)
	if len(parts) != 3 || secret == "" || subtle.ConstantTimeCompare([]byte(parts[0]), []byte(secret)) != 1 {
		return domain.ChatIdentity{}, chatbot.ErrUnauthorized
	}
	return domain.ChatIdentity{Platform: Name, ExternalID: parts[1], DisplayName: parts[2]}, nil
}
