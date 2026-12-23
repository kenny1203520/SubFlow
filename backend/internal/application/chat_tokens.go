package application

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"subflow/internal/domain"
	"subflow/internal/publicurl"
)

const (
	// ChatLinkTTL is how long a linking code or web link stays usable.
	ChatLinkTTL = 10 * time.Minute
	// ChatSessionTTL is how long a chat web session lasts.
	ChatSessionTTL = time.Hour
)

var chatEncoding = base64.RawURLEncoding

func (s *ChatService) sign(purpose, payload string) string {
	mac := hmac.New(sha256.New, s.Base.ChatKey)
	_, _ = mac.Write([]byte(purpose + "|" + payload))
	return chatEncoding.EncodeToString(mac.Sum(nil))
}

// verify splits a signed value and checks its signature in constant time.
func (s *ChatService) verify(purpose, signed string) (string, bool) {
	payload, signature, ok := strings.Cut(signed, ".")
	if !ok || len(s.Base.ChatKey) == 0 || !hmac.Equal([]byte(signature), []byte(s.sign(purpose, payload))) {
		return "", false
	}
	return payload, true
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// issueToken stores a new single-use token and returns the only copy of it.
func (s *ChatService) issueToken(ctx context.Context, value domain.ChatToken) (string, error) {
	if len(s.Base.ChatKey) == 0 {
		return "", domain.ErrConfiguration
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	payload := chatEncoding.EncodeToString(raw)
	token := payload + "." + s.sign(value.Purpose, payload)
	value.Hash, value.ExpiresAt = tokenHash(token), s.Base.Now().Add(ChatLinkTTL)
	return token, s.Base.Stores.Chat.CreateToken(ctx, &value)
}

// openToken returns a token that is genuine, unexpired and unused.
func (s *ChatService) openToken(ctx context.Context, purpose, token string) (*domain.ChatToken, error) {
	invalid := withReason("token_invalid", domain.ErrForbidden)
	if len(token) > 200 {
		return nil, invalid
	}
	if _, ok := s.verify(purpose, token); !ok {
		return nil, invalid
	}
	value, err := s.Base.Stores.Chat.TokenByHash(ctx, tokenHash(token))
	if errors.Is(err, domain.ErrNotFound) {
		return nil, invalid
	}
	if err != nil {
		return nil, err
	}
	switch {
	case value.Purpose != purpose:
		return nil, invalid
	case !value.UsedAt.IsZero():
		return nil, withReason("token_used", domain.ErrConflict)
	case !s.Base.Now().Before(value.ExpiresAt):
		return nil, withReason("token_expired", domain.ErrForbidden)
	}
	return value, nil
}

func (s *ChatService) consumeToken(tx context.Context, id string) error {
	err := s.Base.Stores.Chat.ConsumeToken(tx, id, s.Base.Now())
	if errors.Is(err, domain.ErrConflict) {
		return withReason("token_used", err)
	}
	return err
}

// PublicURL is the address of path under the configured application URL, or
// empty when no public HTTPS origin is configured.
func (s *ChatService) PublicURL(path string) string {
	if s.ApplicationURL == nil {
		return ""
	}
	origin, err := publicurl.Parse(s.ApplicationURL())
	if err != nil {
		return ""
	}
	return origin.String() + path
}

// link builds an application URL. Secrets go in the fragment, which browsers
// do not send to servers or put in Referer headers.
func (s *ChatService) link(path, fragment string) (string, error) {
	if s.ApplicationURL == nil {
		return "", domain.ErrConfiguration
	}
	origin, err := publicurl.Parse(s.ApplicationURL())
	if err != nil {
		return "", withReason("application_url", domain.ErrConfiguration)
	}
	return origin.String() + path + "#" + fragment, nil
}
