package chatbot_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"subflow/internal/application"
	"subflow/internal/chatbot"
	"subflow/internal/chatbot/fake"
	"subflow/internal/domain"
)

func TestUnlinkedChatOpensAGroupAndKeepsBooks(t *testing.T) {
	f := newFixture(t)
	f.expect("room", "alice", "/help", "/add")
	f.expect("room", "alice", "/add 100 lunch", "no group")
	f.expect("room", "alice", "開團 旅行", "旅行")
	group := f.binding("room").GroupID
	alice := f.memberOf("room", "alice")
	if f.count("groups", "id='"+group+"' && owner='"+alice+"' && currency='TWD'") != 1 {
		t.Fatal("the creator's placeholder does not own the group")
	}
	f.expect("room", "bob", "記帳 300 晚餐", "#")
	bob := f.memberOf("room", "bob")
	if bob == "" || bob == alice || f.count("users", "id='"+bob+"' && placeholder=true && name='bob'") != 1 {
		t.Fatal("bob did not get a placeholder member")
	}
	if f.count("expenses", "paid_by='"+bob+"' && amount_minor=30000") != 1 || f.count("expense_splits", "") != 2 {
		t.Fatal("the expense is not split equally between both members")
	}
	f.expect("room", "carol", "/balance", "150.00")
	if f.memberOf("room", "carol") != "" {
		t.Fatal("reading must not create a member")
	}
	f.expect("room", "carol", "/settle", "150.00")
	f.expect("room", "bob", "/list", "晚餐")
	// Ordinary talk is ignored in a group and answered in private.
	if reply := f.say("room", "bob", "list of things to do"); reply.Text != "" {
		t.Fatalf("chatter was answered: %q", reply.Text)
	}
	f.expect("bob", "bob", "hello", "SubFlow")

	again := f.event("room", "bob", "/add 50 coffee")
	replies := f.send(again, again)
	replies = append(replies, f.send(again)...)
	if replies[0].Text == "" || replies[1].Text != "" || replies[2].Text != "" || f.count("expenses", "title='coffee'") != 1 {
		t.Fatalf("a redelivery recorded or answered twice: %+v", replies)
	}
	if f.audits("chatbot.command_executed", "success") == 0 || f.audits("chatbot.bound", "success") != 1 || f.audits("temp_member.created", "success") != 1 {
		t.Fatal("audit rows are missing")
	}
}

func TestAmountsAreReadStrictly(t *testing.T) {
	for text, want := range map[string]int64{"120": 12000, "1,200": 120000, "12.5": 1250, "1,234,567.89": 123456789} {
		if got, err := application.ParseAmount(text, domain.CurrencyTWD); err != nil || got != want {
			t.Errorf("%s = %d, %v", text, got, err)
		}
	}
	for _, text := range []string{"1,5", "12,00", "1.000,50", "12.345", "1.000", "0", "-5", "+5", "1e3", "１２", ".5", "5.", "99999999999999999999"} {
		if got, err := application.ParseAmount(text, domain.CurrencyTWD); err == nil {
			t.Errorf("%s was accepted as %d", text, got)
		}
	}
	if _, err := application.ParseAmount("12.5", domain.Currency("JPY")); err == nil {
		t.Error("a yen fraction was accepted")
	}
	f := newFixture(t)
	f.expect("room", "alice", "/new trip", "trip")
	f.expect("room", "alice", "/add 1,5 lunch", "Invalid amount")
	f.expect("room", "alice", "/add 100 cup noodles", "Added")
	if f.count("expenses", "title='cup noodles' && currency='TWD'") != 1 {
		t.Fatal("a lower-case word was read as a currency")
	}
	f.expect("room", "alice", "/edit "+f.ref("cup noodles")+" 1,5", "Invalid amount")
	if f.audits("chatbot.command_rejected", "failure") != 2 {
		t.Fatal("refused commands are not audited")
	}
}

func TestPermissionsDependOnALinkedAccount(t *testing.T) {
	f := newFixture(t)
	f.expect("room", "alice", "/new trip", "trip")
	group := f.binding("room").GroupID
	f.expect("room", "bob", "/add 300 dinner", "Added")
	f.expect("room", "carol", "/add 90 taxi", "Added")
	dinner, taxi := f.ref("dinner"), f.ref("taxi")

	for _, command := range []string{"/paid 10 alice", "/unbind", "/push on", "/bind trip", "/unlink"} {
		f.expect("room", "carol", command, "/link")
	}
	f.expect("room", "carol", "/edit "+dinner+" 1", "you recorded")
	f.expect("room", "carol", "/delete "+dinner, "you recorded")
	f.expect("room", "carol", "/edit "+taxi+" 120 night taxi", "120.00")
	f.expect("room", "carol", "/delete "+taxi, "Deleted")
	if f.count("expenses", "") != 1 || f.count("expenses", "amount_minor=30000") != 1 {
		t.Fatal("an unlinked participant changed another's expense")
	}
	if f.audits("expense.updated", "success") != 1 || f.audits("expense.updated", "failure") != 1 || f.audits("expense.deleted", "success") != 1 || f.audits("expense.deleted", "failure") != 1 || f.audits("settlement.created", "success") != 0 {
		t.Fatal("expense audit rows are wrong")
	}
	// The application layer refuses on its own, without the command chain.
	actor, err := f.chat.Actor(context.Background(), domain.ChatIdentity{Platform: fake.Name, ExternalID: "carol"}, "room", group)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.chat.Settle(context.Background(), actor, f.memberOf("room", "bob"), 100); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("unlinked settle = %v", err)
	}
	if f.audits("settlement.created", "failure") != 1 {
		t.Fatal("the refused settlement is not audited")
	}

	// Linking claims the group and moves the history.
	alicePlaceholder := f.memberOf("room", "alice")
	f.link("alice", f.users[1])
	if f.count("groups", "id='"+group+"' && owner='"+f.users[1]+"'") != 1 || f.count("users", "id='"+alicePlaceholder+"'") != 0 || f.memberOf("room", "alice") != f.users[1] {
		t.Fatal("the creator did not claim the group")
	}
	if f.count("group_members", "group='"+group+"' && user='"+f.users[1]+"' && role='owner'") != 1 || f.audits("chatbot.ownership_claimed", "success") != 1 || f.audits("chatbot.identity_linked", "success") != 1 {
		t.Fatal("ownership or its audit is missing")
	}
	bobPlaceholder := f.memberOf("room", "bob")
	f.link("bob", f.users[2])
	if f.count("expenses", "paid_by='"+f.users[2]+"'") != 1 || f.count("expense_splits", "user='"+bobPlaceholder+"'") != 0 || f.count("users", "id='"+bobPlaceholder+"'") != 0 {
		t.Fatal("history was not moved to the account")
	}
	f.expect("room", "bob", "/paid 100 Ann", "Ann")
	if f.count("settlements", "from_user='"+f.users[2]+"' && to_user='"+f.users[1]+"' && amount_minor=10000") != 1 || f.audits("settlement.created", "success") != 1 {
		t.Fatal("the linked member's repayment is missing")
	}
	// The expense recorded before linking is still theirs.
	f.expect("room", "bob", "/edit "+dinner+" 360", "360.00")
	// A member without settings rights cannot administer the binding.
	f.expect("room", "bob", "/unbind", "not allowed")
	f.expect("room", "bob", "/push on", "not allowed")
	f.expect("room", "alice", "/push on", "are on")
	if !f.binding("room").PushEnabled {
		t.Fatal("push was not enabled")
	}
	f.expect("room", "alice", "/unbind", "unbound")
	if f.audits("chatbot.unbound", "success") != 1 || f.audits("chatbot.unbound", "failure") != 1 {
		t.Fatal("unbind audit rows are wrong")
	}
	f.expect("other", "alice", "/bind trip", "trip")
	f.expect("third", "alice", "/bind trip", "already bound")
}

func TestLinkCodesAreShortLivedSingleUseAndPrivate(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.expect("alice", "alice", "/link", "create a linking code")
	f.expect("room", "alice", "/link", "private chat")

	replaced, code := f.code(f.users[1]), f.code(f.users[1])
	f.expect("alice", "alice", "/link "+replaced, "already used or cancelled")
	stored := f.records("chat_tokens", "")
	for _, record := range stored {
		if strings.Contains(record.GetString("token_hash"), strings.ReplaceAll(code, "-", "")[2:]) {
			t.Fatal("a code was stored in the clear")
		}
	}
	// A code others can read stops working, whatever carries it.
	for _, exposed := range []string{"/link %s", "link %s", "my code is %s thanks", "/add 100 %s"} {
		seen := f.code(f.users[1])
		f.platform.Capability.PrivateReplies = true
		event := f.event("room", "alice", fmt.Sprintf(exposed, seen))
		event.Locale = "en"
		if reply := f.send(event)[0]; !strings.Contains(reply.Text, "cancelled") {
			t.Fatalf("%q was answered %q", event.Text, reply.Text)
		}
		f.expect("alice", "alice", "/link "+seen, "already used or cancelled")
		f.now = f.now.Add(11 * time.Minute)
	}
	if f.count("chat_accounts", "") != 0 || f.count("expenses", "") != 0 {
		t.Fatal("an exposed code did something")
	}

	expired := f.code(f.users[1])
	f.now = f.now.Add(application.ChatLinkTTL)
	f.expect("alice", "alice", "/link "+expired, "expired")

	// Retyped codes are accepted in any case and without dashes.
	good := f.code(f.users[1])
	typed := strings.ToLower(strings.ReplaceAll(good, "-", ""))
	f.expect("alice", "alice", "/link "+typed, "To confirm")
	f.expect("alice", "alice", "/link "+typed+" confirm", "Linked to")
	f.expect("alice", "alice", "/link "+good, "already used or cancelled")
	f.expect("alice", "alice", "/link "+f.code(f.users[2]), "already linked")
	accounts, err := f.chat.Identities(ctx, f.users[1])
	if err != nil || len(accounts) != 1 {
		t.Fatalf("identities = %v, %v", accounts, err)
	}
	if f.count("notifications", "user='"+f.users[1]+"' && type='chat_identity_linked'") != 1 {
		t.Fatal("the account was not told about the link")
	}
	if f.audits("chatbot.identity_linked", "success") != 1 || f.audits("chatbot.identity_linked", "failure") == 0 || f.audits("chatbot.link_code_issued", "success") == 0 {
		t.Fatal("link audit rows are missing")
	}
	f.expect("alice", "alice", "/unlink", "unlinked")
	if f.count("chat_accounts", "") != 0 || f.audits("chatbot.identity_unlinked", "success") != 1 {
		t.Fatal("unlink failed")
	}
}

func TestWrongLinkCodesAreLimitedPerIdentity(t *testing.T) {
	f := newFixture(t)
	code := f.code(f.users[1])
	for range 5 {
		f.expect("guesser", "guesser", "/link SF-00000-00000", "not valid")
	}
	f.expect("guesser", "guesser", "/link "+code, "Too many wrong codes")
	f.expect("alice", "alice", "/link "+code, "To confirm")
	f.expect("alice", "alice", "/link "+code+" confirm", "Linked to")
	f.now = f.now.Add(11 * time.Minute)
	f.expect("guesser", "guesser", "/link "+f.code(f.users[2]), "To confirm")
}

// Whoever holds a code, the identity that sends it is the one linked: an
// attacker cannot make a victim's account accept theirs.
func TestOnlyTheAccountOwnerCanStartALink(t *testing.T) {
	f := newFixture(t)
	f.expect("mallory", "mallory", "/link", "create a linking code")
	if f.count("chat_tokens", "") != 0 || f.count("chat_accounts", "") != 0 {
		t.Fatal("the bot issued something a victim could confirm")
	}
}

func TestUnlinkingSurvivesAutomaticLinking(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.platform.Capability.OAuthProvider = "discord"
	users, err := f.app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	auth := core.NewExternalAuth(f.app)
	auth.SetCollectionRef(users.Id)
	auth.SetRecordRef(f.users[2])
	auth.SetProvider("discord")
	auth.SetProviderId("ben")
	if err := f.app.Save(auth); err != nil {
		t.Fatal(err)
	}
	linked := func() []domain.ChatAccount {
		f.say("ben", "ben", "/help")
		accounts, err := f.chat.Identities(ctx, f.users[2])
		if err != nil {
			t.Fatal(err)
		}
		return accounts
	}
	accounts := linked()
	if len(accounts) != 1 {
		t.Fatal("the OAuth identity was not linked")
	}
	if err := f.chat.RemoveIdentity(ctx, f.users[2], accounts[0].ID); err != nil {
		t.Fatal(err)
	}
	if len(linked()) != 0 {
		t.Fatal("removing the identity in settings was undone")
	}
	f.link("ben", f.users[2])
	f.expect("ben", "ben", "/unlink", "unlinked")
	if len(linked()) != 0 {
		t.Fatal("unlinking in the chat was undone")
	}
}

func TestLinkingAnExistingMemberMergesTheirHistory(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.expect("room", "alice", "/new trip", "trip")
	group := f.binding("room").GroupID
	f.expect("room", "bob", "/add 300 dinner", "Added")
	if err := f.stores.Memberships.Create(ctx, &domain.Membership{GroupID: group, UserID: f.users[2], Role: domain.RoleMember}); err != nil {
		t.Fatal(err)
	}
	placeholder := f.memberOf("room", "bob")
	if _, err := f.service.CreateExpense(ctx, f.users[2], domain.Expense{GroupID: group, Title: "web", AmountMinor: 200, Currency: domain.CurrencyTWD, IncurredOn: f.now, SplitMode: domain.SplitEqual, Splits: []*domain.ExpenseSplit{{BaseSplit: domain.BaseSplit{UserID: f.users[2]}}, {BaseSplit: domain.BaseSplit{UserID: placeholder}}}}); err != nil {
		t.Fatal(err)
	}
	f.link("bob", f.users[2])
	if f.count("group_members", "group='"+group+"'") != 2 || f.count("expense_splits", "user='"+placeholder+"'") != 0 || f.count("expense_splits", "user='"+f.users[2]+"' && amount_minor=200") != 1 {
		t.Fatal("the duplicate member or its splits were not merged")
	}
}

func TestRemovedMembersStayOut(t *testing.T) {
	f := newFixture(t)
	f.expect("room", "alice", "/new trip", "trip")
	f.expect("room", "bob", "/add 300 dinner", "Added")
	group := f.binding("room").GroupID
	f.link("alice", f.users[1])
	if err := f.service.RemoveMember(context.Background(), f.users[1], group, f.memberOf("room", "bob")); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"/add 1 again", "/balance", "/web"} {
		f.expect("room", "bob", command, "no longer a member")
	}
	f.expect("bob", "bob", "/web", "no group")
}

func TestOAuthIdentityIsLinkedAutomatically(t *testing.T) {
	f := newFixture(t)
	users, err := f.app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	auth := core.NewExternalAuth(f.app)
	auth.SetCollectionRef(users.Id)
	auth.SetRecordRef(f.users[1])
	auth.SetProvider("discord")
	auth.SetProviderId("alice")
	if err := f.app.Save(auth); err != nil {
		t.Fatal(err)
	}
	f.expect("room", "alice", "/help", "/add")
	if f.count("chat_accounts", "") != 0 {
		t.Fatal("linked without the platform naming a provider")
	}
	f.platform.Capability.OAuthProvider = "discord"
	f.expect("room", "alice", "/new trip", "trip")
	if f.memberOf("room", "alice") != f.users[1] || f.audits("chatbot.identity_linked", "success") != 1 {
		t.Fatal("the OAuth identity was not linked")
	}
}

func TestChatsCannotReachEachOthersGroups(t *testing.T) {
	f := newFixture(t)
	f.expect("one", "alice", "/new first", "first")
	f.expect("two", "bob", "/new second", "second")
	f.expect("one", "alice", "/add 100 secret", "Added")
	ref := f.ref("secret")
	f.expect("two", "bob", "/edit "+ref+" 1", "No such expense")
	f.expect("two", "alice", "/delete "+ref, "No such expense")
	f.expect("two", "bob", "/add 5 x @alice", "No such member")
	if reply := f.say("two", "bob", "/list"); strings.Contains(reply.Text, "secret") {
		t.Fatal("another group's expense was listed")
	}
	if f.count("expenses", "amount_minor=10000") != 1 || f.count("expenses", "") != 1 {
		t.Fatal("another group's ledger changed")
	}
}

func TestWebhookIsSignedBoundedAndRateLimited(t *testing.T) {
	f := newFixture(t)
	body, err := json.Marshal(fake.Body{Events: []chatbot.Event{f.event("room", "alice", "/new trip")}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.deliver("wrong", body); !errors.Is(err, chatbot.ErrUnauthorized) {
		t.Fatalf("bad signature = %v", err)
	}
	if _, err := f.deliver(fakeSecret, make([]byte, chatbot.MaxWebhookBytes+1)); !errors.Is(err, chatbot.ErrTooLarge) {
		t.Fatalf("large body = %v", err)
	}
	if _, err := f.deliver(fakeSecret, []byte("{")); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("unreadable body = %v", err)
	}
	if f.count("groups", "") != 0 || f.audits("chatbot.webhook_rejected", "failure") != 3 {
		t.Fatal("refused requests ran or were not audited")
	}
	if response, err := f.deliver(fakeSecret, []byte(`{"ping":true}`)); err != nil || !strings.Contains(string(response.Body), "pong") {
		t.Fatalf("ping = %s, %v", response.Body, err)
	}
	if _, err := f.dispatcher.Handle(context.Background(), "nothing", chatbot.Inbound{}); !errors.Is(err, chatbot.ErrDisabled) {
		t.Fatalf("unknown platform = %v", err)
	}
	for range 20 {
		f.say("room", "spammer", "/help")
	}
	f.expect("room", "spammer", "/help", "Too many")
	if reply := f.say("room", "spammer", "/new x"); reply.Text != "" || f.count("groups", "") != 0 {
		t.Fatal("a command ran past the limit")
	}
	f.expect("room", "alice", "/help", "/add")
	if f.audits("chatbot.command_rejected", "failure") != 1 {
		t.Fatal("the rate limit is audited once per window")
	}
	f.now = f.now.Add(2 * time.Minute)
	f.expect("room", "spammer", "/help", "/add")
}

func TestPushIsOptInAndStaysInItsGroup(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.expect("one", "alice", "/new first", "first")
	f.expect("two", "bob", "/new second", "second")
	f.link("alice", f.users[1])
	group, other := f.binding("one").GroupID, f.binding("two").GroupID
	events, stop := f.events.SubscribeAll(ctx)
	defer stop()
	observer := chatbot.NewObserver(f.chat, f.dispatcher.Factory())
	expense, err := f.service.CreateExpense(ctx, f.users[1], domain.Expense{GroupID: group, Title: "web dinner", AmountMinor: 500, Currency: domain.CurrencyTWD, IncurredOn: f.now})
	if err != nil {
		t.Fatal(err)
	}
	observer.Announce(ctx, domain.ChatRecordExpense, expense.ID, group)
	if len(f.platform.Pushed("one")) != 0 {
		t.Fatal("push is on by default")
	}
	f.expect("one", "alice", "/push on", "are on")
	observer.Announce(ctx, domain.ChatRecordExpense, expense.ID, group)
	observer.Announce(ctx, domain.ChatRecordExpense, expense.ID, other)
	if got := f.platform.Pushed("one"); len(got) != 1 || !strings.Contains(got[0].Text, "web dinner") || len(f.platform.Pushed("two")) != 0 {
		t.Fatalf("pushed = %+v / %+v", got, f.platform.Pushed("two"))
	}
	// The chat that recorded an expense is not told again.
	f.expect("one", "alice", "/add 10 from-chat", "Added")
	observer.Announce(ctx, domain.ChatRecordExpense, f.records("expenses", "title='from-chat'")[0].Id, group)
	if len(f.platform.Pushed("one")) != 1 {
		t.Fatal("the originating chat was told twice")
	}

	// Run consumes the bus, and publishing never waits for it.
	observer.Delay = 0
	runContext, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { observer.Run(runContext, events); close(done) }()
	if err := f.events.Publish(ctx, domain.Event{Type: "created", Resource: "expenses", GroupID: group, ResourceID: expense.ID, OccurredAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(f.platform.Pushed("one")) < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if len(f.platform.Pushed("one")) != 2 {
		t.Fatal("the observer did not push the published record")
	}
	_, unread := f.events.SubscribeAll(ctx)
	defer unread()
	for range 1000 {
		_ = f.events.Publish(ctx, domain.Event{Type: "created", Resource: "expenses", GroupID: group})
	}
}

func TestAuditRowsHoldNoSecretsOrMessageText(t *testing.T) {
	f := newFixture(t)
	f.expect("room-secret-chat", "alice-secret-user", "/new trip", "trip")
	f.expect("room-secret-chat", "alice-secret-user", "/add 1,5 confidential-words", "Invalid amount")
	f.expect("room-secret-chat", "alice-secret-user", "/zz-not-a-command confidential-words", "")
	link := f.code(f.users[1])
	code := fragment(t, f.say("alice-secret-user", "alice-secret-user", "/web"), "code")
	session, err := f.chat.ExchangeWebCode(context.Background(), code)
	if err != nil {
		t.Fatal(err)
	}
	f.expect("alice-secret-user", "alice-secret-user", "/link "+link, "To confirm")
	f.expect("alice-secret-user", "alice-secret-user", "/link "+link+" confirm", "Linked to")
	for _, record := range f.records("audit_logs", "") {
		summary := record.GetString("summary")
		for _, secret := range []string{fakeSecret, link, strings.ReplaceAll(link, "-", "")[2:], code, session.Token, "confidential-words", "secret-chat", "secret-user"} {
			// Member names come from the chat display name and are kept.
			if strings.HasPrefix(record.GetString("action"), "chatbot.") && strings.Contains(summary, secret) {
				t.Fatalf("%s audit holds %q: %s", record.GetString("action"), secret, summary)
			}
			if secret != "secret-user" && strings.Contains(summary, secret) {
				t.Fatalf("%s audit holds %q: %s", record.GetString("action"), secret, summary)
			}
		}
	}
}

func TestPlatformSettingsAreEncryptedAndAdminOnly(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	roles, err := f.stores.Roles.List(ctx, "system", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range roles {
		if role.Key == "system_admin" || role.Key == "admin" || role.Key == "owner" {
			if err := f.stores.Users.SetSystemRole(ctx, f.users[0], role.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := f.chat.SavePlatform(ctx, f.users[1], fake.Name, true, map[string]string{"token": "stolen"}, nil); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("non-admin save = %v", err)
	}
	if _, err := f.chat.AdminPlatforms(ctx, f.users[1]); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("non-admin list = %v", err)
	}
	view, err := f.chat.SavePlatform(ctx, f.users[0], fake.Name, true, map[string]string{"token": "rotated-secret-value"}, map[string]string{"timezone": "Asia/Tokyo"})
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(view)
	stored := f.records("chat_platforms", "")[0]
	if strings.Contains(string(encoded), "rotated") || !view.SecretsSet["token"] || view.Settings["timezone"] != "Asia/Tokyo" || strings.Contains(stored.GetString("secrets"), "rotated") {
		t.Fatalf("secret handling: %s / %s", encoded, stored.GetString("secrets"))
	}
	// An empty secret keeps the stored one.
	if _, err := f.chat.SavePlatform(ctx, f.users[0], fake.Name, true, nil, nil); err != nil {
		t.Fatal(err)
	}
	if config, err := f.chat.PlatformConfig(ctx, fake.Name); err != nil || config.Secrets["token"] != "rotated-secret-value" {
		t.Fatalf("config = %+v, %v", config, err)
	}
	for _, record := range f.records("audit_logs", "action='chatbot.settings_updated'") {
		if strings.Contains(record.GetString("summary"), "rotated") || strings.Contains(record.GetString("summary"), "stolen") {
			t.Fatal("a secret reached the audit log")
		}
	}
	if f.audits("chatbot.settings_updated", "success") != 2 || f.audits("chatbot.settings_updated", "failure") != 1 {
		t.Fatal("settings audit rows are wrong")
	}
}

func TestWebCodesAndSessionsExpire(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.expect("room", "alice", "/new trip", "trip")
	stale := fragment(t, f.say("alice", "alice", "/web"), "code")
	f.now = f.now.Add(application.ChatLinkTTL)
	if _, err := f.chat.ExchangeWebCode(ctx, stale); application.FailureReason(err) != "token_expired" {
		t.Fatalf("expired code = %v", err)
	}
	session, err := f.chat.ExchangeWebCode(ctx, fragment(t, f.say("alice", "alice", "/web"), "code"))
	if err != nil {
		t.Fatal(err)
	}
	if actor, err := f.chat.SessionActor(ctx, session.Token); err != nil || actor.GroupID != session.GroupID {
		t.Fatalf("session = %+v, %v", actor, err)
	}
	f.now = f.now.Add(application.ChatSessionTTL)
	if _, err := f.chat.SessionActor(ctx, session.Token); application.FailureReason(err) != "session_invalid" {
		t.Fatalf("expired session = %v", err)
	}
	if err := f.chat.Prune(ctx); err != nil {
		t.Fatal(err)
	}
}
