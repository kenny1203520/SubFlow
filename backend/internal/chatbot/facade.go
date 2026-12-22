package chatbot

import (
	"context"

	"subflow/internal/application"
	"subflow/internal/domain"
	"subflow/internal/ports"
)

// Facade is the single way the bot reaches the application.
// application.ChatService implements it and enforces every permission.
type Facade interface {
	Account(ctx context.Context, identity domain.ChatIdentity) (string, error)
	AutoLink(ctx context.Context, identity domain.ChatIdentity, provider string) error
	PreviewLinkCode(ctx context.Context, identity domain.ChatIdentity, code string) (*application.ChatLinkTarget, error)
	LinkWithCode(ctx context.Context, identity domain.ChatIdentity, code string) (*application.ChatLinkTarget, error)
	RevokeExposedCodes(ctx context.Context, identity domain.ChatIdentity, text string) (bool, error)
	Unlink(ctx context.Context, identity domain.ChatIdentity) error

	Binding(ctx context.Context, platform, chatID string) (*domain.ChatBinding, error)
	CreateGroup(ctx context.Context, identity domain.ChatIdentity, chatID string, request application.ChatGroupRequest) (*domain.Group, error)
	BindGroup(ctx context.Context, identity domain.ChatIdentity, chatID, name string) (*domain.Group, error)
	Unbind(ctx context.Context, identity domain.ChatIdentity, chatID string) error
	SetPush(ctx context.Context, identity domain.ChatIdentity, chatID string, enabled bool) error
	MigrateChat(ctx context.Context, platform, from, to string) error

	Actor(ctx context.Context, identity domain.ChatIdentity, chatID, groupID string) (application.ChatActor, error)
	Seen(ctx context.Context, actor application.ChatActor) error
	GroupInfo(ctx context.Context, actor application.ChatActor) (*domain.Group, error)
	Members(ctx context.Context, actor application.ChatActor) ([]application.ChatMember, error)
	Balances(ctx context.Context, actor application.ChatActor) ([]application.ChatBalance, error)
	Suggestions(ctx context.Context, actor application.ChatActor) ([]application.ChatSuggestion, error)
	Expenses(ctx context.Context, actor application.ChatActor, page, perPage int) (ports.Page[application.ChatExpense], error)
	FindExpense(ctx context.Context, actor application.ChatActor, reference string) (string, error)
	CreateExpense(ctx context.Context, actor application.ChatActor, input application.ChatExpenseInput) (*domain.Expense, application.ChatActor, error)
	UpdateExpense(ctx context.Context, actor application.ChatActor, id string, input application.ChatExpenseInput) (*domain.Expense, error)
	DeleteExpense(ctx context.Context, actor application.ChatActor, id string) (*domain.Expense, error)
	Settle(ctx context.Context, actor application.ChatActor, toMemberID string, amountMinor int64) (*domain.Settlement, application.ChatActor, error)

	JoinedGroups(ctx context.Context, identity domain.ChatIdentity) ([]string, error)
	WebLinks(ctx context.Context, identity domain.ChatIdentity, groupIDs []string) ([]application.ChatWebLink, error)
	MiniAppURL(bindingID string) (string, error)

	ClaimEvent(ctx context.Context, platform, eventID string) (bool, error)
	PlatformConfig(ctx context.Context, name string) (application.ChatPlatformConfig, error)
	Notices(ctx context.Context, kind, recordID, groupID string) ([]application.ChatNotice, error)
	Audit(ctx context.Context, actorID, groupID, action, outcome string, details map[string]any) error
	Reference(platform, id string) string
}

var _ Facade = (*application.ChatService)(nil)
