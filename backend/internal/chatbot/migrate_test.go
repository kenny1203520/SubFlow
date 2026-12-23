package chatbot_test

import (
	"testing"

	"subflow/internal/chatbot"
	"subflow/internal/chatbot/fake"
)

func TestAChatThatMovedKeepsItsBinding(t *testing.T) {
	f := newFixture(t)
	f.expect("old", "alice", "/new trip", "trip")
	f.expect("old", "alice", "/add 100 lunch", "#")
	binding := f.binding("old")
	alice := f.memberOf("old", "alice")
	linked := f.audits("chatbot.bound", "success")

	move := chatbot.Event{ChatID: "old", MovedTo: "new"}
	// Both halves of a platform's notice, and a redelivery, move it once.
	for _, reply := range f.send(move, move) {
		if reply.Text != "" {
			t.Fatalf("a move was answered: %q", reply.Text)
		}
	}
	moved := f.binding("new")
	if moved.ID != binding.ID || moved.GroupID != binding.GroupID || f.memberOf("new", "alice") != alice {
		t.Fatalf("moved = %+v", moved)
	}
	if old, err := f.chat.Binding(t.Context(), fake.Name, "old"); err != nil || old != nil {
		t.Fatalf("the old chat stayed bound: %+v %v", old, err)
	}
	if f.count("chat_participants", "chat_id='old'")+f.count("chat_records", "chat_id='old'") != 0 || f.audits("chatbot.bound", "success") != linked+1 {
		t.Fatal("the move is incomplete or unaudited")
	}
	f.expect("new", "alice", "/delete last", "lunch")
}

func TestAMoveNeverTakesOverABoundChat(t *testing.T) {
	f := newFixture(t)
	f.expect("old", "alice", "/new trip", "trip")
	f.expect("other", "bob", "/new home", "home")
	trip, home := f.binding("old").GroupID, f.binding("other").GroupID
	f.send(chatbot.Event{ChatID: "old", MovedTo: "other"})
	if f.binding("old").GroupID != trip || f.binding("other").GroupID != home || f.audits("chatbot.bound", "failure") != 1 {
		t.Fatal("a bound chat was taken over, or the refusal is unaudited")
	}
}
