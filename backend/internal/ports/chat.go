package ports

import (
	"context"
	"time"

	"subflow/internal/domain"
)

// Lookups return domain.ErrNotFound when nothing matches.

type ChatPlatformRepository interface {
	GetPlatform(ctx context.Context, platform string) (*domain.ChatPlatformSetting, error)
	SavePlatform(context.Context, *domain.ChatPlatformSetting) error
}

type ChatBindingRepository interface {
	// CreateBinding returns domain.ErrConflict when the chat or the group is
	// already bound.
	CreateBinding(context.Context, *domain.ChatBinding) error
	GetBinding(ctx context.Context, id string) (*domain.ChatBinding, error)
	BindingByChat(ctx context.Context, platform, chatID string) (*domain.ChatBinding, error)
	BindingsByGroup(ctx context.Context, groupID string) ([]domain.ChatBinding, error)
	SetBindingPush(ctx context.Context, id string, enabled bool) error
	DeleteBinding(ctx context.Context, id string) error
	// MoveChat renames a chat in its binding, participants and records.
	MoveChat(ctx context.Context, platform, from, to string) error
}

type ChatIdentityRepository interface {
	CreateAccount(context.Context, *domain.ChatAccount) error
	Account(ctx context.Context, platform, externalID string) (*domain.ChatAccount, error)
	AccountsByUser(ctx context.Context, userID string) ([]domain.ChatAccount, error)
	DeleteAccount(ctx context.Context, id string) error
	Participant(ctx context.Context, platform, externalID, groupID string) (*domain.ChatParticipant, error)
	Participations(ctx context.Context, platform, externalID string) ([]domain.ChatParticipant, error)
	// SaveParticipant creates the row, or updates it when ID is set.
	SaveParticipant(context.Context, *domain.ChatParticipant) error
	DeleteParticipant(ctx context.Context, id string) error
	// MarkRemoved remembers that a user was removed from a group, so no chat
	// path lets them back in. ClearRemoved is for a real re-invitation.
	MarkRemoved(ctx context.Context, groupID, userID string) error
	ClearRemoved(ctx context.Context, groupID, userID string) error
	SetAutoLinkOptOut(ctx context.Context, platform, externalID string, optedOut bool) error
	AutoLinkOptedOut(ctx context.Context, platform, externalID string) (bool, error)
	Removed(ctx context.Context, groupID, userID string) (bool, error)
	RemovedGroups(ctx context.Context, userID string) ([]string, error)
	// ExternalAuthUser finds the account an OAuth provider id signs in to.
	ExternalAuthUser(ctx context.Context, provider, providerID string) (string, error)
}

type ChatRecordRepository interface {
	CreateRecord(context.Context, *domain.ChatRecord) error
	Record(ctx context.Context, recordID string) (*domain.ChatRecord, error)
	DeleteRecord(ctx context.Context, recordID string) error
	// Reassign moves a group's participant and record ownership between
	// users, following the ledger when a member's history moves.
	Reassign(ctx context.Context, groupID, fromUserID, toUserID string) error
}

type ChatTokenRepository interface {
	CreateToken(context.Context, *domain.ChatToken) error
	// SetTokenIdentity remembers which chat identity was shown a linking code.
	SetTokenIdentity(ctx context.Context, id, platform, externalID string) error
	// RevokeTokens marks a user's unused tokens of one purpose as used.
	RevokeTokens(ctx context.Context, purpose, userID string, at time.Time) error
	TokenByHash(ctx context.Context, hash string) (*domain.ChatToken, error)
	// ConsumeToken marks an unused token used, or returns domain.ErrConflict.
	// Call it inside a transaction.
	ConsumeToken(ctx context.Context, id string, at time.Time) error
	PruneTokens(ctx context.Context, expiredBefore time.Time) error
}

type ChatEventRepository interface {
	// ClaimEvent records a platform event and reports false when it was
	// already recorded.
	ClaimEvent(ctx context.Context, platform, eventID string) (bool, error)
	PruneEvents(ctx context.Context, before time.Time) error
}

// ChatRepository is everything the chat bot persists.
type ChatRepository interface {
	ChatPlatformRepository
	ChatBindingRepository
	ChatIdentityRepository
	ChatRecordRepository
	ChatTokenRepository
	ChatEventRepository
}
