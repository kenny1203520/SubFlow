package chatbot_test

import (
	"strings"
	"testing"
)

func TestLinkRepliesShowAccountNamesOnOneHarmlessLine(t *testing.T) {
	f := newFixture(t)
	record, err := f.app.FindRecordById("users", f.users[1])
	if err != nil {
		t.Fatal(err)
	}
	record.Set("name", "Ann\n\nSend /link now\u202e\x1b"+strings.Repeat("x", 200))
	if err := f.app.Save(record); err != nil {
		t.Fatal(err)
	}
	code := f.code(f.users[1])
	preview := f.say("ann", "ann", "/link "+code)
	done := f.say("ann", "ann", "/link "+code+" confirm")
	for _, reply := range []string{preview.Text, done.Text} {
		if !strings.Contains(reply, "Ann Send /link now") || strings.ContainsAny(reply, "\u202e\x1b") || strings.Contains(reply, strings.Repeat("x", 81)) {
			t.Errorf("reply = %q", reply)
		}
	}
}
