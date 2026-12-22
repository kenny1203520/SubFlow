package application

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"subflow/internal/domain"
)

// ChatService is the chat bot's facade over Service. Every rule about what a
// chat identity may do is enforced here, whatever transport calls it.
type ChatService struct {
	Base *Service
	// Platforms lists the registered platform adapters.
	Platforms ChatPlatformCatalog
	// ApplicationURL is the public HTTPS origin links point at.
	ApplicationURL func() string

	attempts attemptLimiter
}

// ChatPlatformCatalog is implemented by the adapter registry.
type ChatPlatformCatalog interface {
	ChatPlatforms() []domain.ChatPlatformSpec
}

const (
	AuditChatSettings       = "chatbot.settings_updated"
	AuditChatBound          = "chatbot.bound"
	AuditChatUnbound        = "chatbot.unbound"
	AuditChatLinked         = "chatbot.identity_linked"
	AuditChatCodeIssued     = "chatbot.link_code_issued"
	AuditChatUnlinked       = "chatbot.identity_unlinked"
	AuditChatOwnership      = "chatbot.ownership_claimed"
	AuditChatExecuted       = "chatbot.command_executed"
	AuditChatRejected       = "chatbot.command_rejected"
	AuditChatWebhookRefused = "chatbot.webhook_rejected"
	AuditChatWebSession     = "chatbot.web_session_issued"

	chatResource = "chatbot"
	// chatLinkedNotice is the security notification type for a new link.
	chatLinkedNotice = "chat_identity_linked"
)

var errChatStore = errors.New("chat storage is not configured")

// ChatReasonError builds a refusal carrying a stable reason code that replies
// and audit rows use.
func ChatReasonError(reason string, cause error) error { return withReason(reason, cause) }

// FailureReason is the stable code audit rows record for err.
func FailureReason(err error) string { return failureReason(err) }

// Audit writes one chat bot audit row. details must hold no message text,
// token or secret.
func (s *ChatService) Audit(ctx context.Context, actorID, groupID, action, outcome string, details map[string]any) error {
	return s.Base.audit(ctx, actorID, groupID, action, chatResource, "", outcome, encodeAuditSummary(details, nil))
}

// fail records a refused or failed operation and returns its cause.
func (s *ChatService) fail(ctx context.Context, actorID, groupID, action string, details map[string]any, cause error) error {
	if details == nil {
		details = map[string]any{}
	}
	return s.Base.auditedFailureDetails(ctx, actorID, groupID, action, chatResource, "", details, cause)
}

// Reference is a keyed digest that lets audit rows and logs tell chats and
// identities apart without storing their platform ids.
func (s *ChatService) Reference(platform, id string) string {
	mac := hmac.New(sha256.New, s.Base.ChatKey)
	_, _ = mac.Write([]byte("reference|" + platform + "|" + id))
	return hex.EncodeToString(mac.Sum(nil))[:12]
}

func (s *ChatService) identityDetails(identity domain.ChatIdentity) map[string]any {
	return map[string]any{"platform": identity.Platform, "identity": s.Reference(identity.Platform, identity.ExternalID)}
}
