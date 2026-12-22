package application

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"subflow/internal/domain"
)

// ChatAction is something a chat identity can ask to do.
type ChatAction int

const (
	ChatView ChatAction = iota
	ChatExpenseCreate
	ChatExpenseEditOwn
	ChatExpenseDeleteOwn
	ChatSettle
	ChatManage
)

// chatAccountActions need a linked SubFlow account. Everything else is open
// to any participant of the bound chat.
var chatAccountActions = map[ChatAction]bool{ChatSettle: true, ChatManage: true}

const maxChatDisplayName = 80

// ChatActor is a chat identity acting inside one group.
type ChatActor struct {
	Identity domain.ChatIdentity
	ChatID   string
	GroupID  string
	// AccountID is the linked SubFlow account, empty when unlinked.
	AccountID string
	// MemberID is the group member the identity acts as, empty until its
	// first write creates one.
	MemberID string
	// Limited drops the linked account's extra rights, as the chat web
	// page does.
	Limited     bool
	participant *domain.ChatParticipant
}

// Bound reports whether the actor has the rights of a linked account.
func (a ChatActor) Bound() bool { return a.AccountID != "" && !a.Limited }

// AuditID is the user id to attribute an audit row to, if any.
func (a ChatActor) AuditID() string {
	if a.MemberID != "" {
		return a.MemberID
	}
	return a.AccountID
}

// Allows reports whether the actor may attempt action.
func (a ChatActor) Allows(action ChatAction) error {
	if chatAccountActions[action] && !a.Bound() {
		return withReason("account_required", domain.ErrForbidden)
	}
	return nil
}

// Account returns the SubFlow account linked to identity, or "".
func (s *ChatService) Account(ctx context.Context, identity domain.ChatIdentity) (string, error) {
	if s.Base.Stores.Chat == nil {
		return "", errChatStore
	}
	account, err := s.Base.Stores.Chat.Account(ctx, identity.Platform, identity.ExternalID)
	if errors.Is(err, domain.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return account.UserID, nil
}

func (s *ChatService) isMember(ctx context.Context, groupID, userID string) (bool, error) {
	members, err := s.Base.memberIDs(ctx, groupID)
	if err != nil {
		return false, err
	}
	for _, id := range members {
		if id == userID {
			return true, nil
		}
	}
	return false, nil
}

// Actor resolves who identity is inside the group. It writes nothing. A
// member removed from the group stays refused, and an unlinked identity may
// not act as a real account.
func (s *ChatService) Actor(ctx context.Context, identity domain.ChatIdentity, chatID, groupID string) (ChatActor, error) {
	actor := ChatActor{Identity: identity, ChatID: chatID, GroupID: groupID}
	var err error
	if actor.AccountID, err = s.Account(ctx, identity); err != nil {
		return actor, err
	}
	participant, err := s.Base.Stores.Chat.Participant(ctx, identity.Platform, identity.ExternalID, groupID)
	if errors.Is(err, domain.ErrNotFound) {
		participant, err = nil, nil
	}
	if err != nil {
		return actor, err
	}
	actor.participant = participant
	accountIsMember := false
	if actor.AccountID != "" {
		if accountIsMember, err = s.isMember(ctx, groupID, actor.AccountID); err != nil {
			return actor, err
		}
	}
	if accountIsMember {
		actor.MemberID = actor.AccountID
		return actor, nil
	}
	if actor.AccountID != "" {
		removed, err := s.Base.Stores.Chat.Removed(ctx, groupID, actor.AccountID)
		if err != nil {
			return actor, err
		}
		if removed {
			return actor, withReason("removed_member", domain.ErrForbidden)
		}
	}
	if participant == nil || participant.UserID == "" {
		return actor, nil
	}
	member, err := s.isMember(ctx, groupID, participant.UserID)
	if err != nil {
		return actor, err
	}
	if !member {
		return actor, withReason("removed_member", domain.ErrForbidden)
	}
	if actor.AccountID == "" {
		user, err := s.Base.Stores.Users.Get(ctx, participant.UserID)
		if err != nil {
			return actor, err
		}
		if !user.Placeholder {
			return actor, withReason("link_required", domain.ErrForbidden)
		}
	}
	actor.MemberID = participant.UserID
	return actor, nil
}

// Seen remembers that the identity takes part in the group's chat, which is
// what later lets a platform-verified login open the group's web page.
func (s *ChatService) Seen(ctx context.Context, actor ChatActor) error {
	if actor.participant != nil && actor.participant.ChatID == actor.ChatID {
		return nil
	}
	return s.saveParticipant(ctx, actor)
}

func (s *ChatService) saveParticipant(ctx context.Context, actor ChatActor) error {
	// Read again: the row may have been written since the actor was resolved.
	row := domain.ChatParticipant{Platform: actor.Identity.Platform, ExternalID: actor.Identity.ExternalID, GroupID: actor.GroupID}
	existing, err := s.Base.Stores.Chat.Participant(ctx, row.Platform, row.ExternalID, row.GroupID)
	switch {
	case err == nil:
		row = *existing
	case !errors.Is(err, domain.ErrNotFound):
		return err
	}
	row.ChatID, row.DisplayName = actor.ChatID, chatDisplayName(actor.Identity)
	if actor.MemberID != "" {
		row.UserID = actor.MemberID
	}
	return s.Base.Stores.Chat.SaveParticipant(ctx, &row)
}

func chatDisplayName(identity domain.ChatIdentity) string {
	if name := CleanChatName(identity.DisplayName); name != "" {
		return name
	}
	return "Chat member"
}

// CleanChatName makes a name someone else chose safe to put in a chat message
// or a ledger: one line, without control or direction-changing characters, and
// of bounded length.
func CleanChatName(value string) string {
	value = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		// The joiners shape emoji and several scripts.
		case r == '\u200c' || r == '\u200d':
			return r
		case unicode.In(r, unicode.Cc, unicode.Cf):
			return -1
		}
		return r
	}, value)
	name := strings.Join(strings.Fields(value), " ")
	if utf8.RuneCountInString(name) > maxChatDisplayName {
		name = string([]rune(name)[:maxChatDisplayName])
	}
	return name
}

// ensureMember gives the actor a group membership on its first write: the
// linked account joins the group, anyone else gets a placeholder member. It
// runs inside the transaction of that write.
func (s *ChatService) ensureMember(tx context.Context, resolved ChatActor) (ChatActor, error) {
	// Resolve again inside the transaction: another write may have created the
	// member, or removed it, since the request was authorized.
	actor, err := s.Actor(tx, resolved.Identity, resolved.ChatID, resolved.GroupID)
	if err != nil {
		return resolved, err
	}
	actor.Limited = resolved.Limited
	if actor.MemberID != "" {
		if actor.participant == nil || actor.participant.UserID != actor.MemberID {
			return actor, s.saveParticipant(tx, actor)
		}
		return actor, nil
	}
	if actor.AccountID != "" {
		if err := s.Base.Stores.Memberships.Create(tx, &domain.Membership{GroupID: actor.GroupID, UserID: actor.AccountID, Role: domain.RoleMember}); err != nil {
			return actor, err
		}
		if err := s.Base.audit(tx, actor.AccountID, actor.GroupID, "member.joined", "membership", actor.AccountID, "success", encodeAuditSummary(s.identityDetails(actor.Identity), nil)); err != nil {
			return actor, err
		}
		actor.MemberID = actor.AccountID
	} else {
		membership, err := s.Base.addPlaceholder(tx, "", actor.GroupID, chatDisplayName(actor.Identity))
		if err != nil {
			return actor, err
		}
		actor.MemberID = membership.UserID
	}
	return actor, s.saveParticipant(tx, actor)
}

// reader is the principal reads run as. A participant who has not written yet
// sees what the chat sees, through the group owner's read access.
func (s *ChatService) reader(ctx context.Context, actor ChatActor) (string, error) {
	if actor.MemberID != "" {
		return actor.MemberID, nil
	}
	group, err := s.Base.Stores.Groups.Get(ctx, actor.GroupID)
	if err != nil {
		return "", err
	}
	return group.OwnerID, nil
}
