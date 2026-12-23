package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"subflow/internal/domain"
	"subflow/internal/ports"
)

const chatDefaultCurrency = domain.CurrencyTWD

// Binding returns the chat's binding, or nil when the chat is not bound.
func (s *ChatService) Binding(ctx context.Context, platform, chatID string) (*domain.ChatBinding, error) {
	if s.Base.Stores.Chat == nil {
		return nil, errChatStore
	}
	binding, err := s.Base.Stores.Chat.BindingByChat(ctx, platform, chatID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil
	}
	return binding, err
}

// MigrateChat follows a chat whose platform gave it a new id: the binding and
// what the chat recorded move to it. Only a verified platform event may ask.
// A chat that is not bound is left alone, so repeating it changes nothing.
func (s *ChatService) MigrateChat(ctx context.Context, platform, from, to string) error {
	if from == "" || to == "" || from == to {
		return domain.ErrInvalid
	}
	details := map[string]any{"platform": platform, "method": "migrated", "chat": s.Reference(platform, to)}
	groupID := ""
	err := s.Base.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		binding, err := s.Binding(tx, platform, from)
		if err != nil || binding == nil {
			return err
		}
		groupID = binding.GroupID
		if taken, err := s.Binding(tx, platform, to); err != nil {
			return err
		} else if taken != nil {
			return withReason("already_bound", domain.ErrConflict)
		}
		if err := s.Base.Stores.Chat.MoveChat(tx, platform, from, to); err != nil {
			return err
		}
		return s.Base.audit(tx, "", groupID, AuditChatBound, chatResource, binding.ID, "success", encodeAuditSummary(details, nil))
	})
	if err == nil {
		return nil
	}
	refused := s.fail(ctx, "", groupID, AuditChatBound, details, err)
	if errors.Is(err, domain.ErrConflict) && !errors.Is(refused, domain.ErrAuditUnavailable) {
		// Redelivering could not free the new id.
		return nil
	}
	return refused
}

// ChatGroupRequest describes a group opened from a chat.
type ChatGroupRequest struct {
	Name     string
	Currency domain.Currency
	Timezone string
}

// CreateGroup opens a group and binds it to the chat. Anyone in the chat may:
// an unlinked creator's placeholder owns the group until they link.
func (s *ChatService) CreateGroup(ctx context.Context, identity domain.ChatIdentity, chatID string, request ChatGroupRequest) (*domain.Group, error) {
	details := s.identityDetails(identity)
	account, err := s.Account(ctx, identity)
	if err != nil {
		return nil, err
	}
	if request.Currency == "" {
		request.Currency = chatDefaultCurrency
	}
	if _, err := time.LoadLocation(request.Timezone); err != nil || request.Timezone == "" {
		request.Timezone = "Asia/Taipei"
	}
	var group *domain.Group
	err = s.Base.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if existing, err := s.Binding(tx, identity.Platform, chatID); err != nil {
			return err
		} else if existing != nil {
			return withReason("already_bound", domain.ErrConflict)
		}
		owner := account
		if owner == "" {
			placeholder, err := s.Base.Stores.Users.CreatePlaceholder(tx, chatDisplayName(identity))
			if err != nil {
				return err
			}
			owner = placeholder.ID
		}
		var err error
		if group, err = s.Base.createGroup(tx, owner, domain.Group{Name: request.Name, Currency: request.Currency, Timezone: request.Timezone}); err != nil {
			return err
		}
		return s.bind(tx, identity, chatID, group.ID, owner, details)
	})
	if err != nil {
		return nil, s.fail(ctx, account, "", AuditChatBound, details, err)
	}
	return group, nil
}

// bind links the chat to the group inside the caller's transaction. memberID
// is empty when the binder is not yet a member.
func (s *ChatService) bind(tx context.Context, identity domain.ChatIdentity, chatID, groupID, memberID string, details map[string]any) error {
	if err := s.Base.Stores.Chat.CreateBinding(tx, &domain.ChatBinding{Platform: identity.Platform, ChatID: chatID, GroupID: groupID, CreatedBy: memberID}); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return withReason("already_bound", err)
		}
		return err
	}
	if err := s.saveParticipant(tx, ChatActor{Identity: identity, ChatID: chatID, GroupID: groupID, MemberID: memberID}); err != nil {
		return err
	}
	return s.Base.audit(tx, memberID, groupID, AuditChatBound, chatResource, "", "success", encodeAuditSummary(details, nil))
}

// BindGroup binds the chat to an existing group, named or by id, that the
// linked account administers.
func (s *ChatService) BindGroup(ctx context.Context, identity domain.ChatIdentity, chatID, name string) (*domain.Group, error) {
	details := s.identityDetails(identity)
	account, err := s.Account(ctx, identity)
	if err != nil {
		return nil, err
	}
	if account == "" {
		return nil, s.fail(ctx, "", "", AuditChatBound, details, withReason("account_required", domain.ErrForbidden))
	}
	group, err := s.manageableGroup(ctx, account, strings.TrimSpace(name))
	if err != nil {
		return nil, s.fail(ctx, account, "", AuditChatBound, details, err)
	}
	err = s.Base.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		return s.bind(tx, identity, chatID, group.ID, account, details)
	})
	if err != nil {
		return nil, s.fail(ctx, account, group.ID, AuditChatBound, details, err)
	}
	return group, nil
}

func (s *ChatService) manageableGroup(ctx context.Context, userID, name string) (*domain.Group, error) {
	if name == "" {
		return nil, domain.ErrInvalid
	}
	var found []domain.Group
	for page := 1; ; page++ {
		groups, err := s.Base.Stores.Groups.ListForUser(ctx, userID, ports.PageRequest{Page: page, PerPage: ledgerPageSize})
		if err != nil {
			return nil, err
		}
		for _, group := range groups.Items {
			if group.ID != name && !strings.EqualFold(group.Name, name) {
				continue
			}
			err := s.Base.groupPermission(ctx, userID, group.ID, "group.settings.manage")
			if errors.Is(err, domain.ErrForbidden) {
				continue
			}
			if err != nil {
				return nil, err
			}
			found = append(found, group)
		}
		if page >= groups.TotalPages || len(groups.Items) == 0 {
			break
		}
	}
	switch len(found) {
	case 1:
		return &found[0], nil
	case 0:
		return nil, withReason("group_not_found", domain.ErrNotFound)
	}
	return nil, withReason("group_ambiguous", domain.ErrConflict)
}

// managedBinding returns the chat's binding when the identity's account may
// administer the group.
func (s *ChatService) managedBinding(ctx context.Context, identity domain.ChatIdentity, chatID string) (*domain.ChatBinding, string, error) {
	account, err := s.Account(ctx, identity)
	if err != nil {
		return nil, "", err
	}
	binding, err := s.Binding(ctx, identity.Platform, chatID)
	if err != nil {
		return nil, account, err
	}
	if binding == nil {
		return nil, account, withReason("not_bound", domain.ErrNotFound)
	}
	if account == "" {
		return binding, "", withReason("account_required", domain.ErrForbidden)
	}
	return binding, account, s.Base.groupPermission(ctx, account, binding.GroupID, "group.settings.manage")
}

func (s *ChatService) Unbind(ctx context.Context, identity domain.ChatIdentity, chatID string) error {
	details := s.identityDetails(identity)
	binding, account, err := s.managedBinding(ctx, identity, chatID)
	groupID := ""
	if binding != nil {
		groupID = binding.GroupID
	}
	if err == nil {
		err = s.removeBinding(ctx, account, binding, details)
	}
	if err != nil {
		return s.fail(ctx, account, groupID, AuditChatUnbound, details, err)
	}
	return nil
}

func (s *ChatService) removeBinding(ctx context.Context, userID string, binding *domain.ChatBinding, details map[string]any) error {
	return s.Base.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if err := s.Base.Stores.Chat.DeleteBinding(tx, binding.ID); err != nil {
			return err
		}
		return s.Base.audit(tx, userID, binding.GroupID, AuditChatUnbound, chatResource, binding.ID, "success", encodeAuditSummary(details, nil))
	})
}

func (s *ChatService) SetPush(ctx context.Context, identity domain.ChatIdentity, chatID string, enabled bool) error {
	details := s.identityDetails(identity)
	details["push"] = enabled
	binding, account, err := s.managedBinding(ctx, identity, chatID)
	groupID := ""
	if binding != nil {
		groupID = binding.GroupID
	}
	if err == nil {
		err = s.setPush(ctx, account, binding, enabled, details)
	}
	if err != nil {
		return s.fail(ctx, account, groupID, AuditChatSettings, details, err)
	}
	return nil
}

func (s *ChatService) setPush(ctx context.Context, userID string, binding *domain.ChatBinding, enabled bool, details map[string]any) error {
	return s.Base.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if err := s.Base.Stores.Chat.SetBindingPush(tx, binding.ID, enabled); err != nil {
			return err
		}
		return s.Base.audit(tx, userID, binding.GroupID, AuditChatSettings, chatResource, binding.ID, "success", encodeAuditSummary(details, nil))
	})
}

// GroupBindings lists a group's chat bindings for its members.
func (s *ChatService) GroupBindings(ctx context.Context, userID, groupID string) ([]domain.ChatBinding, error) {
	if err := s.Base.groupPermission(ctx, userID, groupID, "group.view"); err != nil {
		return nil, err
	}
	return s.Base.Stores.Chat.BindingsByGroup(ctx, groupID)
}

func (s *ChatService) groupBinding(ctx context.Context, userID, groupID, id string) (*domain.ChatBinding, error) {
	if err := s.Base.groupPermission(ctx, userID, groupID, "group.settings.manage"); err != nil {
		return nil, err
	}
	binding, err := s.Base.Stores.Chat.GetBinding(ctx, id)
	if err != nil {
		return nil, err
	}
	if binding.GroupID != groupID {
		return nil, domain.ErrNotFound
	}
	return binding, nil
}

func (s *ChatService) SetGroupBindingPush(ctx context.Context, userID, groupID, id string, enabled bool) (*domain.ChatBinding, error) {
	details := map[string]any{"push": enabled}
	binding, err := s.groupBinding(ctx, userID, groupID, id)
	if err == nil {
		err = s.setPush(ctx, userID, binding, enabled, details)
	}
	if err != nil {
		return nil, s.fail(ctx, userID, groupID, AuditChatSettings, details, err)
	}
	binding.PushEnabled = enabled
	return binding, nil
}

func (s *ChatService) DeleteGroupBinding(ctx context.Context, userID, groupID, id string) error {
	binding, err := s.groupBinding(ctx, userID, groupID, id)
	if err == nil {
		err = s.removeBinding(ctx, userID, binding, map[string]any{"platform": binding.Platform})
	}
	if err != nil {
		return s.fail(ctx, userID, groupID, AuditChatUnbound, nil, err)
	}
	return nil
}
