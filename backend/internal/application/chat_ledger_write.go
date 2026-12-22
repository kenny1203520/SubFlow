package application

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"subflow/internal/domain"
	"subflow/internal/ports"
)

// ChatSelf stands for the actor's own member wherever a new expense names a
// member. Someone who has not written yet has no member id to send.
const ChatSelf = "me"

// ChatExpenseInput is an expense as a chat or its web page describes it. On
// update, a zero field keeps the stored value.
type ChatExpenseInput struct {
	Title       string
	AmountMinor int64
	Currency    domain.Currency
	PaidBy      string
	// Participants split the amount equally when Splits is empty. Both empty
	// means everyone in the group.
	Participants []string
	// WithPayer adds the payer to Participants when the list leaves them out.
	WithPayer    bool
	SplitMode    domain.SplitMode
	Splits       []*domain.ExpenseSplit
	IncurredOn   time.Time
	Notes        *string
	CategoryID   string
	RateMode     domain.RateMode
	ExchangeRate string
}

// warmRate fetches a missing exchange rate before a write transaction opens,
// so the transaction never waits on the network. The write reports failures.
func (s *ChatService) warmRate(ctx context.Context, from, to domain.Currency, mode domain.RateMode, date time.Time) {
	if from != to && mode != domain.RateManual {
		_, _ = s.Base.QuoteRate(ctx, from, to, date)
	}
}

// CreateExpense records an expense for the actor, creating its member first
// when needed, all in one transaction.
func (s *ChatService) CreateExpense(ctx context.Context, actor ChatActor, input ChatExpenseInput) (*domain.Expense, ChatActor, error) {
	created, joined, err := s.createChatExpense(ctx, actor, input)
	if err != nil {
		return nil, actor, s.Base.auditedFailure(ctx, actor.AuditID(), actor.GroupID, "expense.created", "expense", "", failureReason(err), err)
	}
	return created, joined, nil
}

func (s *ChatService) createChatExpense(ctx context.Context, actor ChatActor, input ChatExpenseInput) (*domain.Expense, ChatActor, error) {
	if err := actor.Allows(ChatExpenseCreate); err != nil {
		return nil, actor, err
	}
	group, err := s.Base.Stores.Groups.Get(ctx, actor.GroupID)
	if err != nil {
		return nil, actor, err
	}
	value := domain.Expense{GroupID: group.ID, Title: strings.TrimSpace(input.Title), AmountMinor: input.AmountMinor, Currency: input.Currency, IncurredOn: input.IncurredOn, CategoryID: input.CategoryID, RateMode: input.RateMode, ExchangeRate: input.ExchangeRate, SplitMode: input.SplitMode, Splits: input.Splits}
	if value.Currency == "" {
		value.Currency = group.Currency
	}
	if value.IncurredOn.IsZero() {
		value.IncurredOn = s.today()
	}
	if input.Notes != nil {
		value.Notes = *input.Notes
	}
	if value.AmountMinor <= 0 {
		return nil, actor, domain.ErrInvalid
	}
	s.warmRate(ctx, value.Currency, group.Currency, value.RateMode, value.IncurredOn)
	var created *domain.Expense
	joined := actor
	err = s.Base.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		var err error
		if joined, err = s.ensureMember(tx, actor); err != nil {
			return err
		}
		self := func(id string) string {
			if id == ChatSelf {
				return joined.MemberID
			}
			return id
		}
		expense := value
		if expense.PaidBy = self(input.PaidBy); expense.PaidBy == "" {
			expense.PaidBy = joined.MemberID
		}
		expense.Splits = nil
		for _, split := range value.Splits {
			own := *split
			own.UserID = self(own.UserID)
			expense.Splits = append(expense.Splits, &own)
		}
		if len(expense.Splits) == 0 {
			participants := slices.Clone(input.Participants)
			for i := range participants {
				participants[i] = self(participants[i])
			}
			if len(participants) == 0 {
				if participants, err = s.Base.memberIDs(tx, group.ID); err != nil {
					return err
				}
			} else if input.WithPayer && !slices.Contains(participants, expense.PaidBy) {
				participants = append(participants, expense.PaidBy)
			}
			expense.SplitMode = domain.SplitEqual
			for _, id := range participants {
				expense.Splits = append(expense.Splits, &domain.ExpenseSplit{BaseSplit: domain.BaseSplit{UserID: id}})
			}
		}
		if err = s.requirePayer(tx, group.ID, expense.PaidBy); err != nil {
			return err
		}
		if created, err = s.Base.createExpense(tx, joined.MemberID, expense); err != nil {
			return err
		}
		return s.Base.Stores.Chat.CreateRecord(tx, &domain.ChatRecord{RecordID: created.ID, Kind: domain.ChatRecordExpense, GroupID: group.ID, UserID: joined.MemberID, Platform: actor.Identity.Platform, ChatID: actor.ChatID})
	})
	if err != nil {
		return nil, actor, err
	}
	return created, joined, nil
}

// requirePayer keeps a chat from naming someone outside the group as payer.
func (s *ChatService) requirePayer(ctx context.Context, groupID, userID string) error {
	members, err := s.Base.memberIDs(ctx, groupID)
	if err != nil {
		return err
	}
	if !slices.Contains(members, userID) {
		return withReason("member_not_found", domain.ErrInvalid)
	}
	return nil
}

type chatOwnership int

const (
	chatNotOwned chatOwnership = iota
	// chatAuthored is an expense the actor recorded through a chat.
	chatAuthored
	// chatPaid is an expense a linked actor paid but recorded elsewhere.
	chatPaid
)

func (s *ChatService) owns(ctx context.Context, actor ChatActor, expense *domain.Expense) (chatOwnership, error) {
	if actor.MemberID == "" || expense.GroupID != actor.GroupID {
		return chatNotOwned, nil
	}
	record, err := s.Base.Stores.Chat.Record(ctx, expense.ID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return chatNotOwned, err
	}
	if err == nil && record.UserID == actor.MemberID {
		return chatAuthored, nil
	}
	if actor.Bound() && expense.PaidBy == actor.MemberID {
		return chatPaid, nil
	}
	return chatNotOwned, nil
}

// ownExpense loads an expense of the actor's own group. Another group's
// expense is reported as missing.
func (s *ChatService) ownExpense(ctx context.Context, actor ChatActor, id string) (*domain.Expense, chatOwnership, error) {
	expense, err := s.Base.Stores.Expenses.Get(ctx, id)
	if err != nil {
		return nil, chatNotOwned, err
	}
	if expense.GroupID != actor.GroupID {
		return nil, chatNotOwned, domain.ErrNotFound
	}
	owns, err := s.owns(ctx, actor, expense)
	if err != nil {
		return nil, chatNotOwned, err
	}
	if owns == chatNotOwned {
		return nil, chatNotOwned, withReason("not_owner", domain.ErrForbidden)
	}
	return expense, owns, s.Base.hydrateExpense(ctx, expense)
}

// FindExpense resolves the short reference a chat shows. "last" means the
// newest expense the actor recorded.
func (s *ChatService) FindExpense(ctx context.Context, actor ChatActor, reference string) (string, error) {
	reference = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(reference)), "#")
	last := reference == "last" || reference == "上一筆"
	if !last && len(reference) < 4 {
		return "", withReason("expense_not_found", domain.ErrNotFound)
	}
	var found []domain.Expense
	for page := 1; ; page++ {
		values, err := s.Base.Stores.Expenses.List(ctx, actor.GroupID, ports.PageRequest{Page: page, PerPage: ledgerPageSize, Sort: "-created"})
		if err != nil {
			return "", err
		}
		for i := range values.Items {
			if last {
				owns, err := s.owns(ctx, actor, &values.Items[i])
				if err != nil {
					return "", err
				}
				if owns == chatAuthored {
					return values.Items[i].ID, nil
				}
			} else if strings.HasSuffix(strings.ToLower(values.Items[i].ID), reference) {
				found = append(found, values.Items[i])
			}
		}
		if page >= values.TotalPages || len(values.Items) == 0 {
			break
		}
	}
	if len(found) != 1 {
		return "", withReason("expense_not_found", domain.ErrNotFound)
	}
	return found[0].ID, nil
}

// UpdateExpense changes an expense the actor owns.
func (s *ChatService) UpdateExpense(ctx context.Context, actor ChatActor, id string, input ChatExpenseInput) (*domain.Expense, error) {
	updated, err := s.updateChatExpense(ctx, actor, id, input)
	if err != nil {
		return nil, s.Base.auditedFailure(ctx, actor.AuditID(), actor.GroupID, "expense.updated", "expense", id, failureReason(err), err)
	}
	return updated, nil
}

func (s *ChatService) updateChatExpense(ctx context.Context, actor ChatActor, id string, input ChatExpenseInput) (*domain.Expense, error) {
	if err := actor.Allows(ChatExpenseEditOwn); err != nil {
		return nil, err
	}
	current, _, err := s.ownExpense(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	value := *current
	if input.Title != "" {
		value.Title = strings.TrimSpace(input.Title)
	}
	if input.AmountMinor != 0 {
		value.AmountMinor = input.AmountMinor
	}
	if input.Currency != "" {
		value.Currency = input.Currency
	}
	if input.PaidBy != "" {
		if err := s.requirePayer(ctx, actor.GroupID, input.PaidBy); err != nil {
			return nil, err
		}
		value.PaidBy = input.PaidBy
	}
	if !input.IncurredOn.IsZero() {
		value.IncurredOn = input.IncurredOn
	}
	if input.Notes != nil {
		value.Notes = *input.Notes
	}
	if input.CategoryID != "" {
		value.CategoryID = input.CategoryID
	}
	if input.RateMode != "" {
		value.RateMode, value.ExchangeRate = input.RateMode, input.ExchangeRate
	}
	switch {
	case len(input.Splits) > 0:
		value.SplitMode, value.Splits = input.SplitMode, input.Splits
	case len(input.Participants) > 0:
		value.SplitMode, value.Splits = domain.SplitEqual, nil
		for _, id := range input.Participants {
			value.Splits = append(value.Splits, &domain.ExpenseSplit{BaseSplit: domain.BaseSplit{UserID: id}})
		}
	case value.AmountMinor != current.AmountMinor && current.SplitMode == domain.SplitAmount:
		// Fixed per-person amounts no longer add up unless one person owes all.
		if len(current.Splits) != 1 {
			return nil, withReason("splits_required", domain.ErrInvalid)
		}
		only := *current.Splits[0]
		only.AmountMinor = value.AmountMinor
		value.Splits = []*domain.ExpenseSplit{&only}
	}
	group, err := s.Base.Stores.Groups.Get(ctx, actor.GroupID)
	if err != nil {
		return nil, err
	}
	s.warmRate(ctx, value.Currency, group.Currency, value.RateMode, value.IncurredOn)
	return s.Base.updateExpense(ctx, actor.MemberID, current, value, map[string]any{})
}

// DeleteExpense removes an expense the actor owns. Recording an expense in a
// chat lets its author take it back; anything else needs the delete
// permission.
func (s *ChatService) DeleteExpense(ctx context.Context, actor ChatActor, id string) (*domain.Expense, error) {
	expense, err := s.deleteChatExpense(ctx, actor, id)
	if err != nil {
		return nil, s.Base.auditedFailure(ctx, actor.AuditID(), actor.GroupID, "expense.deleted", "expense", id, failureReason(err), err)
	}
	return expense, nil
}

func (s *ChatService) deleteChatExpense(ctx context.Context, actor ChatActor, id string) (*domain.Expense, error) {
	if err := actor.Allows(ChatExpenseDeleteOwn); err != nil {
		return nil, err
	}
	expense, owns, err := s.ownExpense(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	permission := "ledger.expenses.write"
	if owns != chatAuthored {
		permission = "ledger.expenses.delete"
	}
	if err := s.Base.groupPermission(ctx, actor.MemberID, actor.GroupID, permission); err != nil {
		return nil, err
	}
	err = s.Base.Stores.Transactions.Within(ctx, func(tx context.Context) error {
		if err := s.Base.removeExpense(tx, actor.MemberID, expense); err != nil {
			return err
		}
		return s.Base.Stores.Chat.DeleteRecord(tx, id)
	})
	if err != nil {
		return nil, err
	}
	return expense, nil
}

// Settle records that the actor repaid another member. Only linked accounts
// may; the group's own settlement rules then apply.
func (s *ChatService) Settle(ctx context.Context, actor ChatActor, toMemberID string, amountMinor int64) (*domain.Settlement, ChatActor, error) {
	joined := actor
	var value *domain.Settlement
	err := actor.Allows(ChatSettle)
	if err == nil {
		// One transaction: a refused repayment leaves no member behind, and a
		// recorded one always knows its chat.
		err = s.Base.Stores.Transactions.Within(ctx, func(tx context.Context) error {
			var err error
			if joined, err = s.ensureMember(tx, actor); err != nil {
				return err
			}
			if value, err = s.Base.CreateSettlement(tx, joined.MemberID, domain.Settlement{GroupID: actor.GroupID, FromUserID: joined.MemberID, ToUserID: toMemberID, AmountMinor: amountMinor, SettledOn: s.today()}); err != nil {
				return err
			}
			return s.Base.Stores.Chat.CreateRecord(tx, &domain.ChatRecord{RecordID: value.ID, Kind: domain.ChatRecordSettlement, GroupID: actor.GroupID, UserID: joined.MemberID, Platform: actor.Identity.Platform, ChatID: actor.ChatID})
		})
	}
	if err != nil {
		// CreateSettlement's own refusal row is rolled back with the rest.
		return nil, actor, s.Base.auditedFailure(ctx, actor.AuditID(), actor.GroupID, "settlement.created", "settlement", "", failureReason(err), err)
	}
	return value, joined, nil
}
