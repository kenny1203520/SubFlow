package chatbot_test

import (
	"testing"

	"subflow/internal/application"
	"subflow/internal/domain"
)

func TestANewcomerCanNameThemselvesInACustomSplit(t *testing.T) {
	f := newFixture(t)
	f.expect("room", "alice", "/new trip", "trip")
	f.expect("room", "alice", "/add 10 first", "#")
	alice := f.memberOf("room", "alice")
	actor, err := f.chat.Actor(t.Context(), domain.ChatIdentity{Platform: "fake", ExternalID: "cy", DisplayName: "cy"}, "room", f.binding("room").GroupID)
	if err != nil || actor.MemberID != "" {
		t.Fatalf("actor = %+v %v", actor, err)
	}
	split := func(user string, amount int64) *domain.ExpenseSplit {
		return &domain.ExpenseSplit{BaseSplit: domain.BaseSplit{UserID: user, AmountMinor: amount}}
	}
	input := application.ChatExpenseInput{Title: "mine", AmountMinor: 30000, PaidBy: application.ChatSelf, SplitMode: domain.SplitAmount,
		Splits: []*domain.ExpenseSplit{split(application.ChatSelf, 10000), split(alice, 20000)}}
	expense, joined, err := f.chat.CreateExpense(t.Context(), actor, input)
	if err != nil {
		t.Fatal(err)
	}
	if expense.PaidBy != joined.MemberID || joined.MemberID == "" || input.Splits[0].UserID != application.ChatSelf {
		t.Fatalf("expense = %+v, member %q, input %+v", expense, joined.MemberID, input.Splits[0])
	}
	if f.count("expense_splits", "expense='"+expense.ID+"' && user='"+joined.MemberID+"' && amount_minor=10000") != 1 {
		t.Fatal("the newcomer's share was not recorded")
	}
}
