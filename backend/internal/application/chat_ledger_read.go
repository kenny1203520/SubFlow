package application

import (
	"context"
	"strings"
	"time"

	"subflow/internal/domain"
	"subflow/internal/ports"
)

// ChatMember is a group member as the chat sees it.
type ChatMember struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Placeholder bool   `json:"placeholder"`
}

type ChatBalance struct {
	UserID      string `json:"userId"`
	Name        string `json:"name"`
	AmountMinor int64  `json:"amountMinor"`
}

type ChatSuggestion struct {
	FromUserID  string          `json:"fromUserId"`
	FromName    string          `json:"fromName"`
	ToUserID    string          `json:"toUserId"`
	ToName      string          `json:"toName"`
	AmountMinor int64           `json:"amountMinor"`
	Currency    domain.Currency `json:"currency"`
}

type ChatExpense struct {
	domain.Expense
	// Editable marks an expense the actor may change.
	Editable bool `json:"editable"`
}

// GroupInfo returns the group behind the chat.
func (s *ChatService) GroupInfo(ctx context.Context, actor ChatActor) (*domain.Group, error) {
	reader, err := s.reader(ctx, actor)
	if err != nil {
		return nil, err
	}
	return s.Base.GetGroup(ctx, reader, actor.GroupID)
}

func (s *ChatService) Members(ctx context.Context, actor ChatActor) ([]ChatMember, error) {
	if _, err := s.GroupInfo(ctx, actor); err != nil {
		return nil, err
	}
	memberships, err := s.Base.groupMemberships(ctx, actor.GroupID)
	if err != nil {
		return nil, err
	}
	members := make([]ChatMember, 0, len(memberships))
	for _, membership := range memberships {
		user, err := s.Base.Stores.Users.Get(ctx, membership.UserID)
		if err != nil {
			return nil, err
		}
		if user.Placeholder && user.LinkedUserID != "" {
			continue
		}
		members = append(members, ChatMember{ID: user.ID, Name: user.Name, Placeholder: user.Placeholder})
	}
	return members, nil
}

// MatchMember finds the member a chat message names, by display name or by
// "~" and the end of the member id.
func MatchMember(members []ChatMember, text string) (ChatMember, error) {
	text = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), "@"))
	var found []ChatMember
	for _, member := range members {
		if suffix, ok := strings.CutPrefix(text, "~"); ok {
			if len(suffix) >= 4 && strings.HasSuffix(member.ID, suffix) {
				found = append(found, member)
			}
		} else if strings.EqualFold(member.Name, text) {
			found = append(found, member)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return ChatMember{}, withReason("member_not_found", domain.ErrNotFound)
	}
	return ChatMember{}, withReason("member_ambiguous", domain.ErrConflict)
}

func memberNames(members []ChatMember) map[string]string {
	names := make(map[string]string, len(members))
	for _, member := range members {
		names[member.ID] = member.Name
	}
	return names
}

func (s *ChatService) Balances(ctx context.Context, actor ChatActor) ([]ChatBalance, error) {
	members, err := s.Members(ctx, actor)
	if err != nil {
		return nil, err
	}
	reader, err := s.reader(ctx, actor)
	if err != nil {
		return nil, err
	}
	now := s.Base.Now().UTC()
	month := now.In(s.Base.accountingLocation(ctx, reader, actor.GroupID)).Format("2006-01")
	summary, err := s.Base.WorkspaceDashboard(ctx, reader, DashboardQuery{Scope: "group", GroupID: actor.GroupID, Month: month, BalanceAsOf: now})
	if err != nil {
		return nil, err
	}
	amounts := map[string]int64{}
	for _, balance := range summary.Balances {
		amounts[balance.UserID] = balance.AmountMinor
	}
	balances := make([]ChatBalance, 0, len(members))
	for _, member := range members {
		balances = append(balances, ChatBalance{UserID: member.ID, Name: member.Name, AmountMinor: amounts[member.ID]})
	}
	return balances, nil
}

func (s *ChatService) Suggestions(ctx context.Context, actor ChatActor) ([]ChatSuggestion, error) {
	members, err := s.Members(ctx, actor)
	if err != nil {
		return nil, err
	}
	reader, err := s.reader(ctx, actor)
	if err != nil {
		return nil, err
	}
	values, err := s.Base.SettlementSuggestions(ctx, reader, actor.GroupID)
	if err != nil {
		return nil, err
	}
	names := memberNames(members)
	suggestions := make([]ChatSuggestion, 0, len(values))
	for _, value := range values {
		suggestions = append(suggestions, ChatSuggestion{FromUserID: value.FromUserID, FromName: names[value.FromUserID], ToUserID: value.ToUserID, ToName: names[value.ToUserID], AmountMinor: value.AmountMinor, Currency: value.Currency})
	}
	return suggestions, nil
}

// Expenses lists the group's expenses, newest first.
func (s *ChatService) Expenses(ctx context.Context, actor ChatActor, page, perPage int) (ports.Page[ChatExpense], error) {
	reader, err := s.reader(ctx, actor)
	if err != nil {
		return ports.Page[ChatExpense]{}, err
	}
	values, err := s.Base.ListExpenses(ctx, reader, actor.GroupID, ports.PageRequest{Page: page, PerPage: perPage, Sort: "-incurred_on,-created"})
	if err != nil {
		return ports.Page[ChatExpense]{}, err
	}
	result := ports.Page[ChatExpense]{Items: make([]ChatExpense, 0, len(values.Items)), Page: values.Page, PerPage: values.PerPage, TotalItems: values.TotalItems, TotalPages: values.TotalPages}
	for i := range values.Items {
		owns, err := s.owns(ctx, actor, &values.Items[i])
		if err != nil {
			return ports.Page[ChatExpense]{}, err
		}
		result.Items = append(result.Items, ChatExpense{Expense: values.Items[i], Editable: owns != chatNotOwned})
	}
	return result, nil
}

// today is the current instant. A later time of day would keep a new record
// out of the balances until that hour.
func (s *ChatService) today() time.Time { return s.Base.Now().UTC() }

// Day reads a calendar date in the group's timezone: the current instant for
// today, noon for another day so timezone conversion keeps the date.
func (s *ChatService) Day(group *domain.Group, value string) (time.Time, error) {
	location, err := time.LoadLocation(group.Timezone)
	if err != nil {
		location = time.UTC
	}
	day, err := time.ParseInLocation(time.DateOnly, value, location)
	if err != nil {
		return time.Time{}, domain.ErrInvalid
	}
	if value == s.Base.Now().In(location).Format(time.DateOnly) {
		return s.today(), nil
	}
	return day.Add(12 * time.Hour).UTC(), nil
}
