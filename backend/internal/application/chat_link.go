package application

import (
	"context"
	"errors"

	"subflow/internal/domain"
)

const chatLinkPath = "/chat-link"

// IssueLink returns a one-time URL where a logged-in user claims the chat
// identity. It must only reach the identity's own owner.
func (s *ChatService) IssueLink(ctx context.Context, identity domain.ChatIdentity) (string, error) {
	account, err := s.Account(ctx, identity)
	if err != nil {
		return "", err
	}
	if account != "" {
		return "", withReason("already_linked", domain.ErrConflict)
	}
	token, err := s.issueToken(ctx, domain.ChatToken{Purpose: domain.ChatTokenLink, Platform: identity.Platform, ExternalID: identity.ExternalID, DisplayName: chatDisplayName(identity)})
	if err != nil {
		return "", err
	}
	return s.link(chatLinkPath, "token="+token)
}

type ChatGroupRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ChatLinkPreview tells the confirming user what they are about to claim.
type ChatLinkPreview struct {
	Platform    string         `json:"platform"`
	DisplayName string         `json:"displayName"`
	Groups      []ChatGroupRef `json:"groups"`
}

func (s *ChatService) PreviewLink(ctx context.Context, token string) (*ChatLinkPreview, error) {
	value, err := s.openToken(ctx, domain.ChatTokenLink, token)
	if err != nil {
		return nil, err
	}
	rows, err := s.Base.Stores.Chat.Participations(ctx, value.Platform, value.ExternalID)
	if err != nil {
		return nil, err
	}
	preview := &ChatLinkPreview{Platform: value.Platform, DisplayName: value.DisplayName, Groups: []ChatGroupRef{}}
	for _, row := range rows {
		group, err := s.Base.Stores.Groups.Get(ctx, row.GroupID)
		if err != nil {
			return nil, err
		}
		preview.Groups = append(preview.Groups, ChatGroupRef{ID: group.ID, Name: group.Name})
	}
	return preview, nil
}

// ConfirmLink links the token's chat identity to the logged-in user and moves
// the history of the identity's placeholders to them.
func (s *ChatService) ConfirmLink(ctx context.Context, userID, token string) (*domain.ChatAccount, error) {
	details := map[string]any{"method": "link"}
	value, err := s.openToken(ctx, domain.ChatTokenLink, token)
	if err != nil {
		return nil, s.fail(ctx, userID, "", AuditChatLinked, details, err)
	}
	identity := domain.ChatIdentity{Platform: value.Platform, ExternalID: value.ExternalID, DisplayName: value.DisplayName}
	for key, detail := range s.identityDetails(identity) {
		details[key] = detail
	}
	var account *domain.ChatAccount
	err = s.Base.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if err := s.consumeToken(tx, value.ID); err != nil {
			return err
		}
		var err error
		account, err = s.linkIdentity(tx, userID, identity, details)
		return err
	})
	if err != nil {
		return nil, s.fail(ctx, userID, "", AuditChatLinked, details, err)
	}
	return account, nil
}

// AutoLink links an identity to the account that already signs in with the
// same platform through OAuth. Only providers whose user ids equal the chat
// user ids may be named. An unmatched identity is not an error.
func (s *ChatService) AutoLink(ctx context.Context, identity domain.ChatIdentity, provider string) error {
	if provider == "" {
		return nil
	}
	account, err := s.Account(ctx, identity)
	if err != nil || account != "" {
		return err
	}
	userID, err := s.Base.Stores.Chat.ExternalAuthUser(ctx, provider, identity.ExternalID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	details := s.identityDetails(identity)
	details["method"] = "oauth"
	err = s.Base.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		_, err := s.linkIdentity(tx, userID, identity, details)
		return err
	})
	if err != nil {
		return s.fail(ctx, userID, "", AuditChatLinked, details, err)
	}
	return nil
}

func (s *ChatService) linkIdentity(tx context.Context, userID string, identity domain.ChatIdentity, details map[string]any) (*domain.ChatAccount, error) {
	user, err := s.Base.Stores.Users.Get(tx, userID)
	if err != nil {
		return nil, err
	}
	if user.Placeholder {
		return nil, domain.ErrForbidden
	}
	existing, err := s.Base.Stores.Chat.Account(tx, identity.Platform, identity.ExternalID)
	switch {
	case err == nil && existing.UserID == userID:
		return existing, nil
	case err == nil:
		return nil, withReason("already_linked", domain.ErrConflict)
	case !errors.Is(err, domain.ErrNotFound):
		return nil, err
	}
	rows, err := s.Base.Stores.Chat.Participations(tx, identity.Platform, identity.ExternalID)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if err := s.adopt(tx, userID, row); err != nil {
			return nil, err
		}
	}
	account := &domain.ChatAccount{Platform: identity.Platform, ExternalID: identity.ExternalID, UserID: userID, DisplayName: chatDisplayName(identity)}
	if err := s.Base.Stores.Chat.CreateAccount(tx, account); err != nil {
		return nil, err
	}
	return account, s.Base.audit(tx, userID, "", AuditChatLinked, chatResource, account.ID, "success", encodeAuditSummary(details, nil))
}

// adopt moves one placeholder's place in a group to the user: history,
// membership and, for the placeholder that opened the group, ownership. A
// participant already removed from the group stays removed.
func (s *ChatService) adopt(tx context.Context, userID string, row domain.ChatParticipant) error {
	if row.UserID == "" || row.UserID == userID {
		return nil
	}
	member, err := s.isMember(tx, row.GroupID, row.UserID)
	if err != nil {
		return err
	}
	joined, err := s.isMember(tx, row.GroupID, userID)
	if err != nil {
		return err
	}
	if !member {
		// The person was removed under their chat placeholder: that follows
		// them to the account, on every identity they link.
		removed, err := s.Base.Stores.Chat.Removed(tx, row.GroupID, row.UserID)
		if err != nil || !removed || joined {
			return err
		}
		return s.Base.Stores.Chat.MarkRemoved(tx, row.GroupID, userID)
	}
	if !joined {
		// Linking must not undo a removal of the account.
		if removed, err := s.Base.Stores.Chat.Removed(tx, row.GroupID, userID); err != nil || removed {
			return err
		}
	}
	placeholder, err := s.Base.Stores.Users.Get(tx, row.UserID)
	if err != nil {
		return err
	}
	if !placeholder.Placeholder || placeholder.LinkedUserID != "" {
		return nil
	}
	if !joined {
		if err := s.Base.Stores.Memberships.Create(tx, &domain.Membership{GroupID: row.GroupID, UserID: userID, Role: domain.RoleMember}); err != nil {
			return err
		}
	}
	if err := s.claimOwnership(tx, row.GroupID, placeholder.ID, userID); err != nil {
		return err
	}
	// A pending invitation must not point at a placeholder that is going away.
	invitation, err := s.Base.Stores.Invitations.FindPendingByTarget(tx, row.GroupID, placeholder.ID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	if err == nil && invitation != nil {
		invitation.TargetPlaceholderID = ""
		if err := s.Base.Stores.Invitations.Update(tx, invitation); err != nil {
			return err
		}
	}
	if err := s.Base.repointUserReferences(tx, row.GroupID, placeholder.ID, userID, true); err != nil {
		return err
	}
	return s.Base.Stores.Users.Delete(tx, placeholder.ID)
}

// claimOwnership hands a chat-opened group from its creator's placeholder to
// the account that linked that identity.
func (s *ChatService) claimOwnership(tx context.Context, groupID, placeholderID, userID string) error {
	group, err := s.Base.Stores.Groups.Get(tx, groupID)
	if err != nil || group.OwnerID != placeholderID {
		return err
	}
	roles, err := s.Base.Stores.Roles.List(tx, "group", groupID)
	if err != nil {
		return err
	}
	ownerRole := ""
	for _, role := range roles {
		if role.Key == string(domain.RoleOwner) {
			ownerRole = role.ID
		}
	}
	if ownerRole == "" {
		return domain.ErrConflict
	}
	group.OwnerID = userID
	if err := s.Base.Stores.Groups.Update(tx, group); err != nil {
		return err
	}
	if err := s.Base.Stores.Memberships.UpdateRole(tx, groupID, userID, ownerRole); err != nil {
		return err
	}
	return s.Base.audit(tx, userID, groupID, AuditChatOwnership, chatResource, "", "success")
}

// Identities lists the chat identities linked to the user.
func (s *ChatService) Identities(ctx context.Context, userID string) ([]domain.ChatAccount, error) {
	return s.Base.Stores.Chat.AccountsByUser(ctx, userID)
}

// Unlink removes the identity's own link, from the chat.
func (s *ChatService) Unlink(ctx context.Context, identity domain.ChatIdentity) error {
	details := s.identityDetails(identity)
	account, err := s.Base.Stores.Chat.Account(ctx, identity.Platform, identity.ExternalID)
	if errors.Is(err, domain.ErrNotFound) {
		return s.fail(ctx, "", "", AuditChatUnlinked, details, withReason("account_required", domain.ErrNotFound))
	}
	if err != nil {
		return err
	}
	return s.unlink(ctx, account, details)
}

// RemoveIdentity removes one of the user's own links.
func (s *ChatService) RemoveIdentity(ctx context.Context, userID, id string) error {
	accounts, err := s.Identities(ctx, userID)
	if err != nil {
		return err
	}
	for i := range accounts {
		if accounts[i].ID == id {
			return s.unlink(ctx, &accounts[i], map[string]any{"platform": accounts[i].Platform})
		}
	}
	return s.fail(ctx, userID, "", AuditChatUnlinked, nil, domain.ErrNotFound)
}

func (s *ChatService) unlink(ctx context.Context, account *domain.ChatAccount, details map[string]any) error {
	err := s.Base.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if err := s.Base.Stores.Chat.DeleteAccount(tx, account.ID); err != nil {
			return err
		}
		if err := s.forgetParticipation(tx, account); err != nil {
			return err
		}
		return s.Base.audit(tx, account.UserID, "", AuditChatUnlinked, chatResource, account.ID, "success", encodeAuditSummary(details, nil))
	})
	if err != nil {
		return s.fail(ctx, account.UserID, "", AuditChatUnlinked, details, err)
	}
	return nil
}

// forgetParticipation drops an unlinked identity's participation, except where
// it is what keeps a removed person out.
func (s *ChatService) forgetParticipation(tx context.Context, account *domain.ChatAccount) error {
	rows, err := s.Base.Stores.Chat.Participations(tx, account.Platform, account.ExternalID)
	if err != nil {
		return err
	}
	removedFrom, err := s.Base.Stores.Chat.RemovedGroups(tx, account.UserID)
	if err != nil {
		return err
	}
	barred := map[string]bool{}
	for _, groupID := range removedFrom {
		member, err := s.isMember(tx, groupID, account.UserID)
		if err != nil {
			return err
		}
		barred[groupID] = !member
	}
	for _, row := range rows {
		if barred[row.GroupID] {
			// Name the removed account, so the identity stays refused.
			row.UserID = account.UserID
			if err := s.Base.Stores.Chat.SaveParticipant(tx, &row); err != nil {
				return err
			}
			delete(barred, row.GroupID)
			continue
		}
		if row.UserID != "" {
			member, err := s.isMember(tx, row.GroupID, row.UserID)
			if err != nil {
				return err
			}
			if !member {
				continue
			}
		}
		if err := s.Base.Stores.Chat.DeleteParticipant(tx, row.ID); err != nil {
			return err
		}
	}
	for groupID, isBarred := range barred {
		if !isBarred {
			continue
		}
		if err := s.Base.Stores.Chat.SaveParticipant(tx, &domain.ChatParticipant{Platform: account.Platform, ExternalID: account.ExternalID, GroupID: groupID, UserID: account.UserID, DisplayName: account.DisplayName}); err != nil {
			return err
		}
	}
	return nil
}
