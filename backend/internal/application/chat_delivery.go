package application

import (
	"context"
	"errors"
	"time"

	"subflow/internal/domain"
)

const chatEventRetention = 7 * 24 * time.Hour

// VerifiedChatContext marks a request whose platform signature was checked, so
// its audit rows are not treated as anonymous traffic.
func VerifiedChatContext(ctx context.Context, platform string) context.Context {
	meta := auditRequestMetaFrom(ctx)
	meta.Anonymous, meta.UserAgent = false, "chatbot/"+platform
	return WithAuditRequestMeta(ctx, meta)
}

// ClaimEvent records a platform event and reports false for a redelivery.
func (s *ChatService) ClaimEvent(ctx context.Context, platform, eventID string) (bool, error) {
	if s.Base.Stores.Chat == nil {
		return false, errChatStore
	}
	return s.Base.Stores.Chat.ClaimEvent(ctx, platform, eventID)
}

// Prune forgets events too old to be redelivered and long-expired links.
func (s *ChatService) Prune(ctx context.Context) error {
	if err := s.Base.Stores.Chat.PruneEvents(ctx, s.Base.Now().Add(-chatEventRetention)); err != nil {
		return err
	}
	return s.Base.Stores.Chat.PruneTokens(ctx, s.Base.Now().Add(-chatEventRetention))
}

// ChatNotice is a new ledger record to announce in one chat.
type ChatNotice struct {
	Platform    string
	ChatID      string
	Kind        string
	Title       string
	AmountMinor int64
	Currency    domain.Currency
	// Actor paid the expense or sent the repayment; Counterparty received it.
	Actor        string
	Counterparty string
}

// Notices lists the chats that asked to hear about a new record. The record
// must belong to groupID, and the chat that recorded it is not told again.
func (s *ChatService) Notices(ctx context.Context, kind, recordID, groupID string) ([]ChatNotice, error) {
	bindings, err := s.Base.Stores.Chat.BindingsByGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	enabled := bindings[:0]
	for _, binding := range bindings {
		if binding.PushEnabled {
			enabled = append(enabled, binding)
		}
	}
	if len(enabled) == 0 {
		return nil, nil
	}
	name := func(id string) string {
		user, err := s.Base.Stores.Users.Get(ctx, id)
		if err != nil {
			return ""
		}
		return user.Name
	}
	notice := ChatNotice{Kind: kind}
	switch kind {
	case domain.ChatRecordExpense:
		value, err := s.Base.Stores.Expenses.Get(ctx, recordID)
		if err != nil || value.GroupID != groupID {
			return nil, err
		}
		notice.Title, notice.AmountMinor, notice.Currency, notice.Actor = value.Title, value.AmountMinor, value.Currency, name(value.PaidBy)
	case domain.ChatRecordSettlement:
		value, err := s.Base.Stores.Settlements.Get(ctx, recordID)
		if err != nil || value.GroupID != groupID {
			return nil, err
		}
		notice.AmountMinor, notice.Currency, notice.Actor, notice.Counterparty = value.AmountMinor, value.Currency, name(value.FromUserID), name(value.ToUserID)
	default:
		return nil, nil
	}
	origin, err := s.Base.Stores.Chat.Record(ctx, recordID)
	if errors.Is(err, domain.ErrNotFound) {
		origin, err = nil, nil
	}
	if err != nil {
		return nil, err
	}
	var notices []ChatNotice
	for _, binding := range enabled {
		if origin != nil && origin.Platform == binding.Platform && origin.ChatID == binding.ChatID {
			continue
		}
		value := notice
		value.Platform, value.ChatID = binding.Platform, binding.ChatID
		notices = append(notices, value)
	}
	return notices, nil
}
