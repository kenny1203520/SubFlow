package application

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"subflow/internal/domain"
)

const (
	chatWebPath        = "/chat-web"
	chatSessionPurpose = "web-session"
)

// ChatWebLink is a one-time URL to the chat web page of one group.
type ChatWebLink struct {
	Group ChatGroupRef
	URL   string
}

// WebLinks issues one-time links for the groups. Each must only reach the
// identity's own owner: the link acts as them.
func (s *ChatService) WebLinks(ctx context.Context, identity domain.ChatIdentity, groupIDs []string) ([]ChatWebLink, error) {
	links := make([]ChatWebLink, 0, len(groupIDs))
	for _, groupID := range groupIDs {
		bindings, err := s.Base.Stores.Chat.BindingsByGroup(ctx, groupID)
		if err != nil {
			return nil, err
		}
		for _, binding := range bindings {
			if binding.Platform != identity.Platform {
				continue
			}
			if reaches, err := s.reaches(ctx, identity, &binding); err != nil {
				return nil, err
			} else if !reaches {
				continue
			}
			group, err := s.Base.Stores.Groups.Get(ctx, groupID)
			if err != nil {
				return nil, err
			}
			token, err := s.issueToken(ctx, domain.ChatToken{Purpose: domain.ChatTokenWeb, Platform: identity.Platform, ExternalID: identity.ExternalID, ChatID: binding.ChatID, GroupID: groupID, DisplayName: chatDisplayName(identity)})
			if err != nil {
				return nil, err
			}
			url, err := s.link(chatWebPath, "code="+token)
			if err != nil {
				return nil, err
			}
			links = append(links, ChatWebLink{Group: ChatGroupRef{ID: group.ID, Name: group.Name}, URL: url})
		}
	}
	return links, nil
}

// MiniAppURL is the address a platform mini app opens for a binding. It holds
// no secret: the platform proves who opened it.
func (s *ChatService) MiniAppURL(bindingID string) (string, error) {
	return s.link(chatWebPath, "binding="+bindingID)
}

// JoinedGroups lists the groups whose chats the identity has taken part in.
func (s *ChatService) JoinedGroups(ctx context.Context, identity domain.ChatIdentity) ([]string, error) {
	rows, err := s.Base.Stores.Chat.Participations(ctx, identity.Platform, identity.ExternalID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		bindings, err := s.Base.Stores.Chat.BindingsByGroup(ctx, row.GroupID)
		if err != nil {
			return nil, err
		}
		for _, binding := range bindings {
			if binding.Platform != identity.Platform {
				continue
			}
			reaches, err := s.reaches(ctx, identity, &binding)
			if err != nil {
				return nil, err
			}
			if reaches {
				ids = append(ids, row.GroupID)
			}
		}
	}
	return ids, nil
}

// reaches reports whether the identity belongs to the chat now bound: it took
// part in that very chat, or its linked account is a member. Having been in a
// chat the group used before does not count.
func (s *ChatService) reaches(ctx context.Context, identity domain.ChatIdentity, binding *domain.ChatBinding) (bool, error) {
	participant, err := s.Base.Stores.Chat.Participant(ctx, identity.Platform, identity.ExternalID, binding.GroupID)
	if err == nil && participant.ChatID == binding.ChatID {
		return true, nil
	}
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return false, err
	}
	account, err := s.Account(ctx, identity)
	if err != nil || account == "" {
		return false, err
	}
	return s.isMember(ctx, binding.GroupID, account)
}

type chatSession struct {
	Platform string `json:"p"`
	External string `json:"e"`
	Chat     string `json:"c"`
	Group    string `json:"g"`
	Name     string `json:"n"`
	Expires  int64  `json:"x"`
}

// ChatWebSession is the bearer token of the chat web page.
type ChatWebSession struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
	GroupID   string    `json:"groupId"`
	Platform  string    `json:"platform"`
}

func (s *ChatService) newSession(ctx context.Context, session chatSession, method string) (*ChatWebSession, error) {
	// The caller is proven by now; its audit row is not anonymous traffic.
	meta := auditRequestMetaFrom(ctx)
	meta.Anonymous = false
	ctx = WithAuditRequestMeta(ctx, meta)
	expires := s.Base.Now().Add(ChatSessionTTL).UTC().Truncate(time.Second)
	session.Expires = expires.Unix()
	raw, err := json.Marshal(session)
	if err != nil {
		return nil, err
	}
	identity := domain.ChatIdentity{Platform: session.Platform, ExternalID: session.External, DisplayName: session.Name}
	actor, err := s.Actor(ctx, identity, session.Chat, session.Group)
	if err != nil {
		return nil, err
	}
	details := s.identityDetails(identity)
	details["method"] = method
	if err := s.Audit(ctx, actor.AuditID(), session.Group, AuditChatWebSession, "success", details); err != nil {
		return nil, err
	}
	payload := chatEncoding.EncodeToString(raw)
	return &ChatWebSession{Token: payload + "." + s.sign(chatSessionPurpose, payload), ExpiresAt: expires, GroupID: session.Group, Platform: session.Platform}, nil
}

// ExchangeWebCode trades a one-time link for a session.
func (s *ChatService) ExchangeWebCode(ctx context.Context, code string) (*ChatWebSession, error) {
	session, err := s.exchangeWebCode(ctx, code)
	if err != nil {
		return nil, s.fail(ctx, "", "", AuditChatWebSession, map[string]any{"method": "link"}, err)
	}
	return session, nil
}

func (s *ChatService) exchangeWebCode(ctx context.Context, code string) (*ChatWebSession, error) {
	value, err := s.openToken(ctx, domain.ChatTokenWeb, code)
	if err != nil {
		return nil, err
	}
	if err := s.Base.Stores.Transactions.Within(ctx, func(tx context.Context) error { return s.consumeToken(tx, value.ID) }); err != nil {
		return nil, err
	}
	if err := s.boundTo(ctx, value.Platform, value.ChatID, value.GroupID); err != nil {
		return nil, err
	}
	return s.newSession(ctx, chatSession{Platform: value.Platform, External: value.ExternalID, Chat: value.ChatID, Group: value.GroupID, Name: value.DisplayName}, "link")
}

// PlatformWebSession opens a session for an identity the platform has already
// verified. It must have taken part in the bound chat: a platform login alone
// does not prove membership of a chat.
func (s *ChatService) PlatformWebSession(ctx context.Context, identity domain.ChatIdentity, bindingID string) (*ChatWebSession, error) {
	details := s.identityDetails(identity)
	details["method"] = "platform"
	session, err := s.platformWebSession(ctx, identity, bindingID)
	if err != nil {
		return nil, s.fail(ctx, "", "", AuditChatWebSession, details, err)
	}
	return session, nil
}

func (s *ChatService) platformWebSession(ctx context.Context, identity domain.ChatIdentity, bindingID string) (*ChatWebSession, error) {
	binding, err := s.Base.Stores.Chat.GetBinding(ctx, bindingID)
	if errors.Is(err, domain.ErrNotFound) || err == nil && binding.Platform != identity.Platform {
		return nil, withReason("not_participant", domain.ErrForbidden)
	}
	if err != nil {
		return nil, err
	}
	reaches, err := s.reaches(ctx, identity, binding)
	if err != nil {
		return nil, err
	}
	if !reaches {
		return nil, withReason("not_participant", domain.ErrForbidden)
	}
	return s.newSession(ctx, chatSession{Platform: identity.Platform, External: identity.ExternalID, Chat: binding.ChatID, Group: binding.GroupID, Name: chatDisplayName(identity)}, "platform")
}

// boundTo refuses a chat that is no longer bound to the group.
func (s *ChatService) boundTo(ctx context.Context, platform, chatID, groupID string) error {
	binding, err := s.Binding(ctx, platform, chatID)
	if err != nil {
		return err
	}
	if binding == nil || binding.GroupID != groupID {
		return withReason("not_bound", domain.ErrForbidden)
	}
	return nil
}

// SessionActor authenticates a chat web request. The actor is limited to what
// an unlinked participant may do. Every refusal is audited.
func (s *ChatService) SessionActor(ctx context.Context, token string) (ChatActor, error) {
	actor, err := s.sessionActor(ctx, token)
	if err != nil {
		details := map[string]any{"method": "request"}
		if actor.Identity.ExternalID != "" {
			details = s.identityDetails(actor.Identity)
			details["method"] = "request"
		}
		return actor, s.fail(ctx, actor.AuditID(), actor.GroupID, AuditChatWebSession, details, err)
	}
	return actor, nil
}

func (s *ChatService) sessionActor(ctx context.Context, token string) (ChatActor, error) {
	invalid := withReason("session_invalid", domain.ErrForbidden)
	if len(token) > 2048 {
		return ChatActor{}, invalid
	}
	payload, ok := s.verify(chatSessionPurpose, token)
	if !ok {
		return ChatActor{}, invalid
	}
	raw, err := chatEncoding.DecodeString(payload)
	var session chatSession
	if err != nil || json.Unmarshal(raw, &session) != nil || s.Base.Now().Unix() >= session.Expires {
		return ChatActor{}, invalid
	}
	identity := domain.ChatIdentity{Platform: session.Platform, ExternalID: session.External, DisplayName: session.Name}
	if err := s.boundTo(ctx, session.Platform, session.Chat, session.Group); err != nil {
		return ChatActor{Identity: identity, GroupID: session.Group}, err
	}
	actor, err := s.Actor(ctx, identity, session.Chat, session.Group)
	actor.Limited = true
	return actor, err
}

// Categories lists the categories a chat expense may use.
func (s *ChatService) Categories(ctx context.Context, actor ChatActor) ([]domain.Category, error) {
	reader, err := s.reader(ctx, actor)
	if err != nil {
		return nil, err
	}
	return s.Base.ListCategories(ctx, reader, "group", actor.GroupID, false)
}
