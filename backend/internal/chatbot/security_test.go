package chatbot_test

import (
	"context"
	"strings"
	"testing"

	"subflow/internal/application"
	"subflow/internal/chatbot"
	"subflow/internal/chatbot/fake"
	"subflow/internal/domain"
)

func identity(user string) domain.ChatIdentity {
	return domain.ChatIdentity{Platform: fake.Name, ExternalID: user, DisplayName: user}
}

// linkedRoom is a chat bound to a group that Ann (users[1]) owns, with Ben's
// identity linked to users[2].
func linkedRoom(t *testing.T) (*fixture, string) {
	t.Helper()
	f := newFixture(t)
	f.link("ann", f.users[1])
	f.link("ben", f.users[2])
	f.expect("room", "ann", "/new Trip", "Trip")
	return f, f.binding("room").GroupID
}

func (f *fixture) isMember(group, user string) bool {
	f.t.Helper()
	return f.count("group_members", "group='"+group+"' && user='"+user+"'") == 1
}

func (f *fixture) join(group, user string) {
	f.t.Helper()
	if err := f.stores.Memberships.Create(context.Background(), &domain.Membership{GroupID: group, UserID: user, Role: domain.RoleMember}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) remove(group, user string) {
	f.t.Helper()
	if err := f.service.RemoveMember(context.Background(), f.users[1], group, user); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) refusedAsRemoved(group, user string) {
	f.t.Helper()
	f.expect("room", "ben", "/add 9999 back-again", "no longer a member")
	if f.isMember(group, user) || f.count("expenses", "title='back-again'") != 0 {
		f.t.Fatal("a removed member got back in")
	}
}

func TestRemovedMemberCannotRejoinByUnlinking(t *testing.T) {
	f, group := linkedRoom(t)
	f.expect("room", "ben", "/add 100 lunch", "Added")
	f.remove(group, f.users[2])
	members := f.count("group_members", "group='"+group+"'")
	f.refusedAsRemoved(group, f.users[2])
	f.expect("ben", "ben", "/unlink", "unlinked")
	f.refusedAsRemoved(group, f.users[2])
	f.link("ben", f.users[2])
	f.refusedAsRemoved(group, f.users[2])
	if f.count("group_members", "group='"+group+"'") != members {
		t.Fatal("a member was added")
	}
}

func TestRemovedMemberWhoNeverWroteStaysOut(t *testing.T) {
	f, group := linkedRoom(t)
	f.join(group, f.users[2])
	f.remove(group, f.users[2])
	// The identity never touched this chat before the removal.
	f.refusedAsRemoved(group, f.users[2])
	f.expect("ben", "ben", "/unlink", "unlinked")
	f.refusedAsRemoved(group, f.users[2])
}

func TestRemovedPlaceholderStaysOutAfterLinking(t *testing.T) {
	f := newFixture(t)
	f.link("ann", f.users[1])
	f.expect("room", "ann", "/new Trip", "Trip")
	group := f.binding("room").GroupID
	f.expect("room", "ben", "/add 100 lunch", "Added")
	f.remove(group, f.memberOf("room", "ben"))
	f.link("ben", f.users[2])
	f.refusedAsRemoved(group, f.users[2])
}

func TestInvitationLetsARemovedMemberBack(t *testing.T) {
	f, group := linkedRoom(t)
	ctx := context.Background()
	f.join(group, f.users[2])
	f.remove(group, f.users[2])
	collaboration := &application.CollaborationService{Base: f.service, Environment: "development", AppURL: appURL}
	invitation, err := collaboration.CreateInvitation(ctx, f.users[1], group, "ben@chat.example")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := collaboration.AcceptInvitationByID(ctx, f.users[2], invitation.ID); err != nil {
		t.Fatal(err)
	}
	f.expect("room", "ben", "/add 10 welcome-back", "Added")
}

func TestOldChatMembersCannotReachAReboundGroup(t *testing.T) {
	f, group := linkedRoom(t)
	ctx := context.Background()
	f.expect("room", "mallory", "/balance", "Trip")
	f.expect("room", "ann", "/unbind", "unbound")
	f.expect("new-room", "ann", "/bind Trip", "Trip")
	f.expect("new-room", "ann", "/add 500 confidential", "Added")
	binding := f.binding("new-room")
	if session, err := f.chat.PlatformWebSession(ctx, identity("mallory"), binding.ID); err == nil {
		t.Fatalf("an old chat member got a session for %s", session.GroupID)
	}
	if groups, err := f.chat.JoinedGroups(ctx, identity("mallory")); err != nil || len(groups) != 0 {
		t.Fatalf("joined = %v, %v", groups, err)
	}
	if links, err := f.chat.WebLinks(ctx, identity("mallory"), []string{group}); err != nil || len(links) != 0 {
		t.Fatalf("links = %v, %v", links, err)
	}
	// Linked members of the group and people in the new chat still get in.
	if _, err := f.chat.PlatformWebSession(ctx, identity("ann"), binding.ID); err != nil {
		t.Fatal(err)
	}
	f.expect("new-room", "mallory", "/balance", "Trip")
	if _, err := f.chat.PlatformWebSession(ctx, identity("mallory"), binding.ID); err != nil {
		t.Fatal(err)
	}
}

func TestTwoFirstWritesMakeOneMember(t *testing.T) {
	f, group := linkedRoom(t)
	ctx := context.Background()
	before := f.count("group_members", "group='"+group+"'")
	first, err := f.chat.Actor(ctx, identity("newbie"), "room", group)
	if err != nil {
		t.Fatal(err)
	}
	second := first
	for _, actor := range []application.ChatActor{first, second} {
		if _, _, err := f.chat.CreateExpense(ctx, actor, application.ChatExpenseInput{Title: "t", AmountMinor: 100}); err != nil {
			t.Fatal(err)
		}
	}
	if added := f.count("group_members", "group='"+group+"'") - before; added != 1 {
		t.Fatalf("%d members added for one identity", added)
	}
}

func TestRefusedWebSessionRequestsAreAudited(t *testing.T) {
	f, group := linkedRoom(t)
	ctx := context.Background()
	f.expect("room", "ben", "/add 100 lunch", "Added")
	session, err := f.chat.ExchangeWebCode(ctx, fragment(t, f.say("ben", "ben", "/web"), "code"))
	if err != nil {
		t.Fatal(err)
	}
	refused := func(token, reason string) {
		t.Helper()
		before := f.audits("chatbot.web_session_issued", "failure")
		if _, err := f.chat.SessionActor(ctx, token); application.FailureReason(err) != reason {
			t.Fatalf("got %v, want %s", err, reason)
		}
		if f.audits("chatbot.web_session_issued", "failure") != before+1 {
			t.Fatalf("%s is not audited", reason)
		}
	}
	refused("bogus.sig", "session_invalid")
	f.remove(group, f.users[2])
	refused(session.Token, "removed_member")
	f.expect("room", "ann", "/unbind", "unbound")
	refused(session.Token, "not_bound")
}

func TestRefusedSettlementDoesNotAddAMember(t *testing.T) {
	f, group := linkedRoom(t)
	ctx := context.Background()
	f.link("cat", f.users[0])
	actor, err := f.chat.Actor(ctx, identity("cat"), "room", group)
	if err != nil {
		t.Fatal(err)
	}
	failures := f.audits("settlement.created", "failure")
	if _, _, err := f.chat.Settle(ctx, actor, "nobody000000000", 100); err == nil {
		t.Fatal("settled with nobody")
	}
	if _, _, err := f.chat.Settle(ctx, actor, f.users[1], 0); err == nil {
		t.Fatal("settled nothing")
	}
	if f.isMember(group, f.users[0]) || f.count("settlements", "") != 0 || f.count("chat_records", "") != 0 {
		t.Fatal("a refused settlement left data behind")
	}
	if f.audits("settlement.created", "failure") != failures+2 || f.audits("member.joined", "success") != 0 {
		t.Fatal("audit rows are wrong")
	}
	if _, _, err := f.chat.Settle(ctx, actor, f.users[1], 100); err != nil {
		t.Fatal(err)
	}
	if !f.isMember(group, f.users[0]) || f.count("settlements", "") != 1 || f.count("chat_records", "kind='settlement'") != 1 {
		t.Fatal("the settlement is incomplete")
	}
}

func TestAHandedOverCodeChangesNothingUntilConfirmed(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.expect("room", "victim", "/new Household", "Household")
	f.expect("room", "victim", "/add 500 rent", "Added")
	group := f.binding("room").GroupID
	owner := func() string {
		value, err := f.stores.Groups.Get(ctx, group)
		if err != nil {
			t.Fatal(err)
		}
		return value.OwnerID
	}
	placeholder := owner()
	untouched := func() {
		t.Helper()
		if owner() != placeholder || f.count("chat_accounts", "") != 0 || f.isMember(group, f.users[2]) || f.count("expenses", "paid_by='"+placeholder+"'") != 1 {
			t.Fatal("data moved without confirmation")
		}
	}
	// The attacker's code, sent by the victim in private.
	code := f.code(f.users[2])
	for _, suffix := range []string{" confirm", ""} {
		first := "/link " + code + suffix
		reply := f.say("victim", "victim", first)
		for _, want := range []string{"Ben (b***@chat.example)", "ownership of \"Household\"", "/link " + code + " confirm"} {
			if !strings.Contains(reply.Text, want) {
				t.Fatalf("%q: reply %q lacks %q", first, reply.Text, want)
			}
		}
		if strings.Contains(reply.Text, "ben@chat.example") {
			t.Fatal("the address is not masked")
		}
		untouched()
		code = f.code(f.users[2])
	}
	// Another identity's preview does not let this one skip its own.
	f.expect("other", "other", "/link "+code, "To confirm")
	f.expect("victim", "victim", "/link "+code+" 確認", "To confirm")
	untouched()
	// The preview does not stretch the code's life.
	f.now = f.now.Add(application.ChatLinkTTL)
	f.expect("victim", "victim", "/link "+code+" confirm", "expired")
	untouched()
	code = f.code(f.users[2])
	f.expect("victim", "victim", "/link "+code, "To confirm")
	f.expect("victim", "victim", "/link "+code+" confirm", "Linked to the SubFlow account Ben (b***@chat.example)")
	if owner() != f.users[2] {
		t.Fatal("the confirmed link did not claim the group")
	}
}

func TestExposedCodesAreRevokedHoweverTheyAreWritten(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	wide := func(value string) string {
		return strings.Map(func(r rune) rune {
			if r > ' ' && r <= '~' {
				return r + '！' - '!'
			}
			return r
		}, value)
	}
	for name, write := range map[string]func(string) string{
		"spaces":      func(c string) string { return "/link " + strings.ReplaceAll(c, "-", " ") },
		"line break":  func(c string) string { return "/link " + c[:3] + c[3:8] + "\n" + c[9:] },
		"split":       func(c string) string { return "/link " + strings.Join(strings.Split(c, ""), " ") },
		"doubled":     func(c string) string { return "/link " + strings.ReplaceAll(c, "-", "--") },
		"long dashes": func(c string) string { return strings.ReplaceAll(c, "-", "—") },
		"full width":  func(c string) string { return wide(c) },
		"invisible":   func(c string) string { return c[:4] + "\u200b" + c[4:] },
		"lower case":  func(c string) string { return "look sf " + strings.ToLower(c) + " here" },
		"over long":   func(c string) string { return "/link " + c + strings.Repeat(" z", 1100) },
	} {
		code := f.code(f.users[1])
		f.send(f.event("room", "eve", write(code)))
		if _, err := f.chat.PreviewLinkCode(ctx, identity("x-"+name), code); application.FailureReason(err) != "token_used" {
			t.Errorf("%s: code still usable: %v", name, err)
		}
	}
	// An event the dispatcher drops still revokes.
	code := f.code(f.users[1])
	f.send(chatbot.Event{ChatID: "room", UserID: "eve", Text: code})
	if _, err := f.chat.PreviewLinkCode(ctx, identity("y"), code); application.FailureReason(err) != "token_used" {
		t.Errorf("event without an id: code still usable: %v", err)
	}
}
