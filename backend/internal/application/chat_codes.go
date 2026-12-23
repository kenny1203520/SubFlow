package application

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"subflow/internal/domain"
)

// Linking a chat identity starts in the application: the signed-in user gets a
// code and sends it to the bot in private. A link the bot issued instead could
// be handed to someone else to confirm, giving the sender their account.

const (
	// chatCodeAlphabet is Crockford's base32: 32 symbols, none confusable.
	chatCodeAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	chatCodePrefix   = "SF"
	chatCodeLength   = 10

	chatCodeAttempts = 5
	chatCodeWindow   = 10 * time.Minute
)

// maxExposedCandidates bounds the lookups one message can cause.
const maxExposedCandidates = 200

// compactChatText upper-cases text and drops what a code can be broken up
// with: spaces, line breaks, any kind of dash and invisible characters. Full
// width letters, as Chinese input methods produce, become ASCII.
func compactChatText(value string) string {
	return strings.Map(func(r rune) rune {
		if r >= '！' && r <= '～' {
			r -= '！' - '!'
		}
		if unicode.IsSpace(r) || unicode.In(r, unicode.Pd, unicode.Cf) || r == '−' {
			return -1
		}
		return unicode.ToUpper(r)
	}, value)
}

// chatCodeCandidates finds every place in text that could be a code.
func chatCodeCandidates(text string) []string {
	compact := compactChatText(text)
	var found []string
	for start := 0; len(found) < maxExposedCandidates; start++ {
		index := strings.Index(compact[start:], chatCodePrefix)
		if index < 0 {
			break
		}
		start += index
		if end := start + len(chatCodePrefix) + chatCodeLength; end <= len(compact) {
			if _, ok := normalizeChatCode(compact[start:end]); ok {
				found = append(found, compact[start:end])
			}
		}
	}
	return found
}

// ChatLinkCode is what the signed-in user sends to the bot.
type ChatLinkCode struct {
	Code      string    `json:"code"`
	Command   string    `json:"command"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// normalizeChatCode accepts a code however it was retyped.
func normalizeChatCode(value string) (string, bool) {
	value = compactChatText(value)
	body, ok := strings.CutPrefix(value, chatCodePrefix)
	if !ok || len(body) != chatCodeLength {
		return "", false
	}
	body = strings.NewReplacer("O", "0", "I", "1", "L", "1").Replace(body)
	for _, symbol := range body {
		if !strings.ContainsRune(chatCodeAlphabet, symbol) {
			return "", false
		}
	}
	return body, true
}

// IssueLinkCode replaces the user's linking code with a new one.
func (s *ChatService) IssueLinkCode(ctx context.Context, userID string) (*ChatLinkCode, error) {
	code, err := s.issueLinkCode(ctx, userID)
	if err != nil {
		return nil, s.fail(ctx, userID, "", AuditChatCodeIssued, nil, err)
	}
	return code, nil
}

func (s *ChatService) issueLinkCode(ctx context.Context, userID string) (*ChatLinkCode, error) {
	if len(s.Base.ChatKey) == 0 {
		return nil, domain.ErrConfiguration
	}
	user, err := s.Base.Stores.Users.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user.Placeholder {
		return nil, domain.ErrForbidden
	}
	raw := make([]byte, chatCodeLength)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	body := make([]byte, chatCodeLength)
	for i, b := range raw {
		body[i] = chatCodeAlphabet[int(b)%len(chatCodeAlphabet)]
	}
	expires := s.Base.Now().Add(ChatLinkTTL).UTC()
	err = s.Base.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if err := s.Base.Stores.Chat.RevokeTokens(tx, domain.ChatTokenLink, userID, s.Base.Now()); err != nil {
			return err
		}
		if err := s.Base.Stores.Chat.CreateToken(tx, &domain.ChatToken{Purpose: domain.ChatTokenLink, UserID: userID, Hash: s.sign(domain.ChatTokenLink, string(body)), ExpiresAt: expires}); err != nil {
			return err
		}
		return s.Audit(tx, userID, "", AuditChatCodeIssued, "success", nil)
	})
	if err != nil {
		return nil, err
	}
	code := chatCodePrefix + "-" + string(body[:5]) + "-" + string(body[5:])
	return &ChatLinkCode{Code: code, Command: "/link " + code, ExpiresAt: expires}, nil
}

// openLinkCode returns the live code record behind what was typed.
func (s *ChatService) openLinkCode(ctx context.Context, typed string) (*domain.ChatToken, error) {
	invalid := withReason("code_invalid", domain.ErrForbidden)
	body, ok := normalizeChatCode(typed)
	if !ok || len(s.Base.ChatKey) == 0 {
		return nil, invalid
	}
	value, err := s.Base.Stores.Chat.TokenByHash(ctx, s.sign(domain.ChatTokenLink, body))
	if errors.Is(err, domain.ErrNotFound) {
		return nil, invalid
	}
	if err != nil {
		return nil, err
	}
	switch {
	case value.Purpose != domain.ChatTokenLink:
		return nil, invalid
	case !value.UsedAt.IsZero():
		return nil, withReason("token_used", domain.ErrConflict)
	case !s.Base.Now().Before(value.ExpiresAt):
		return nil, withReason("token_expired", domain.ErrForbidden)
	}
	return value, nil
}

// ChatLinkTarget is the account a code would link a chat identity to, and
// what would move to it. Someone who was handed another person's code learns
// here whose it is, before anything changes.
type ChatLinkTarget struct {
	Name        string
	MaskedEmail string
	Moves       []ChatLinkMove
}

// ChatLinkMove is a group whose history would move to the account.
type ChatLinkMove struct {
	Group string
	// Owner means the group's ownership would move too.
	Owner bool
}

// maskEmail keeps enough of an address for its owner to recognise it.
func maskEmail(email string) string {
	local, domainPart, ok := strings.Cut(email, "@")
	if !ok || local == "" {
		return "***"
	}
	first, _ := utf8.DecodeRuneInString(local)
	return string(first) + "***@" + domainPart
}

func (s *ChatService) linkTarget(ctx context.Context, userID string, identity domain.ChatIdentity) (*ChatLinkTarget, error) {
	user, err := s.Base.Stores.Users.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	target := &ChatLinkTarget{Name: user.Name, MaskedEmail: maskEmail(user.Email)}
	rows, err := s.Base.Stores.Chat.Participations(ctx, identity.Platform, identity.ExternalID)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.UserID == "" || row.UserID == userID {
			continue
		}
		member, err := s.isMember(ctx, row.GroupID, row.UserID)
		if err != nil {
			return nil, err
		}
		if !member {
			continue
		}
		placeholder, err := s.Base.Stores.Users.Get(ctx, row.UserID)
		if err != nil {
			return nil, err
		}
		if !placeholder.Placeholder || placeholder.LinkedUserID != "" {
			continue
		}
		group, err := s.Base.Stores.Groups.Get(ctx, row.GroupID)
		if err != nil {
			return nil, err
		}
		target.Moves = append(target.Moves, ChatLinkMove{Group: group.Name, Owner: group.OwnerID == row.UserID})
	}
	return target, nil
}

// presentedCode checks a code an identity sent in private, counting wrong
// ones against it, and refuses an identity already linked elsewhere.
func (s *ChatService) presentedCode(ctx context.Context, identity domain.ChatIdentity, code string) (*domain.ChatToken, error) {
	source := identity.Platform + "|" + identity.ExternalID
	if s.attempts.blocked(source, s.Base.Now()) {
		return nil, withReason("too_many_attempts", domain.ErrForbidden)
	}
	value, err := s.openLinkCode(ctx, code)
	if err != nil {
		s.attempts.failed(source, s.Base.Now())
		return nil, err
	}
	account, err := s.Account(ctx, identity)
	if err != nil {
		return nil, err
	}
	if account != "" && account != value.UserID {
		return nil, withReason("already_linked", domain.ErrConflict)
	}
	return value, nil
}

// PreviewLinkCode is the first step of linking: it says whose code this is
// and what would move, and only remembers that this identity was told.
func (s *ChatService) PreviewLinkCode(ctx context.Context, identity domain.ChatIdentity, code string) (*ChatLinkTarget, error) {
	details := s.identityDetails(identity)
	details["method"] = "code"
	value, err := s.presentedCode(ctx, identity, code)
	if err != nil {
		return nil, s.fail(ctx, "", "", AuditChatLinked, details, err)
	}
	target, err := s.linkTarget(ctx, value.UserID, identity)
	if err == nil {
		err = s.Base.Stores.Chat.SetTokenIdentity(ctx, value.ID, identity.Platform, identity.ExternalID)
	}
	if err != nil {
		return nil, s.fail(ctx, value.UserID, "", AuditChatLinked, details, err)
	}
	return target, nil
}

// LinkWithCode is the confirming step: it links the identity to the account
// that generated the code and moves the history of the identity's
// placeholders to it. The identity must have been shown the account first
// (reason confirm_required). The caller must have received the code in a
// private chat.
func (s *ChatService) LinkWithCode(ctx context.Context, identity domain.ChatIdentity, code string) (*ChatLinkTarget, error) {
	details := s.identityDetails(identity)
	details["method"] = "code"
	value, err := s.presentedCode(ctx, identity, code)
	if err != nil {
		return nil, s.fail(ctx, "", "", AuditChatLinked, details, err)
	}
	if value.Platform != identity.Platform || value.ExternalID != identity.ExternalID {
		return nil, s.fail(ctx, "", "", AuditChatLinked, details, withReason("confirm_required", domain.ErrConflict))
	}
	var target *ChatLinkTarget
	var notice *domain.Notification
	err = s.Base.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if err := s.consumeToken(tx, value.ID); err != nil {
			return err
		}
		var err error
		if target, err = s.linkTarget(tx, value.UserID, identity); err != nil {
			return err
		}
		_, notice, err = s.linkIdentity(tx, value.UserID, identity, details)
		return err
	})
	if err != nil {
		return nil, s.fail(ctx, value.UserID, "", AuditChatLinked, details, err)
	}
	s.Base.publishNotification(ctx, notice, "created")
	return target, nil
}

// RevokeExposedCodes cancels any live code written where others can read it,
// and reports whether there was one.
func (s *ChatService) RevokeExposedCodes(ctx context.Context, identity domain.ChatIdentity, text string) (bool, error) {
	exposed := false
	for _, typed := range chatCodeCandidates(text) {
		value, err := s.openLinkCode(ctx, typed)
		if err != nil {
			var refusal reasonedError
			if errors.As(err, &refusal) {
				continue
			}
			return exposed, err
		}
		details := s.identityDetails(identity)
		details["method"], details["reason"] = "code", "code_exposed"
		err = s.Base.Stores.Transactions.Within(ctx, func(tx context.Context) error {
			if err := s.consumeToken(tx, value.ID); err != nil {
				return err
			}
			return s.Audit(tx, value.UserID, "", AuditChatLinked, "failure", details)
		})
		if err != nil {
			return exposed, err
		}
		exposed = true
	}
	return exposed, nil
}

// attemptLimiter counts wrong codes per chat identity. It lives in memory:
// codes are long and short-lived, so a restart gives away little.
type attemptLimiter struct {
	mu      sync.Mutex
	sources map[string]attemptWindow
}

type attemptWindow struct {
	start    time.Time
	failures int
}

const maxAttemptSources = 10000

func (l *attemptLimiter) blocked(source string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	window := l.sources[source]
	return window.failures >= chatCodeAttempts && now.Sub(window.start) < chatCodeWindow
}

func (l *attemptLimiter) failed(source string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.sources == nil || len(l.sources) >= maxAttemptSources {
		l.sources = map[string]attemptWindow{}
	}
	window := l.sources[source]
	if now.Sub(window.start) >= chatCodeWindow {
		window = attemptWindow{start: now}
	}
	window.failures++
	l.sources[source] = window
}
