package mailer

import (
	"context"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"subflow/internal/domain"
)

func TestRenderInvitationPerLocale(t *testing.T) {
	inv := domain.Invitation{Email: "invitee@example.test", ExpiresAt: time.Date(2026, time.December, 8, 0, 0, 0, 0, time.UTC)}
	group := domain.Group{Name: "Flat <3>", Description: "Rent & bills"}
	cases := map[string][]string{
		domain.LocaleZhTW: {"邀請你加入「Flat <3>」— SubFlow", "<strong>Mei &amp; Co</strong> 邀請你加入群組「Flat &lt;3&gt;」", "加入群組", "此邀請將於 2026-12-08 前失效。", "SubFlow 團隊"},
		domain.LocaleEN:   {"You're invited to join \"Flat <3>\" — SubFlow", "<strong>Mei &amp; Co</strong> invited you to join the group \"Flat &lt;3&gt;\"", "Join group", "This invitation expires on 2026-12-08.", "The SubFlow team"},
	}
	for locale, want := range cases {
		subject, html, text := renderInvitation(locale, "SubFlow", inv, group, "Mei & Co", "https://subflow.example.test/invite/token")
		if subject != want[0] {
			t.Errorf("%s subject = %q", locale, subject)
		}
		for _, fragment := range want[1:] {
			if !strings.Contains(html, fragment) {
				t.Errorf("%s html missing %q", locale, fragment)
			}
		}
		if strings.Contains(html, "<3>") || strings.Contains(html, "Rent & bills") {
			t.Errorf("%s html contains unescaped user text", locale)
		}
		if !strings.Contains(text, "Mei & Co") || !strings.Contains(text, "https://subflow.example.test/invite/token") || !strings.Contains(text, want[3]) {
			t.Errorf("%s text = %q", locale, text)
		}
	}
}

func TestSendInvitationPrefersStoredLocaleThenRequestLocale(t *testing.T) {
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	users.Fields.Add(&core.SelectField{Name: "locale", Values: []string{domain.LocaleZhTW, domain.LocaleEN}, MaxSelect: 1})
	if err := app.Save(users); err != nil {
		t.Fatal(err)
	}
	member := core.NewRecord(users)
	member.Set("email", "english-member@example.test")
	member.Set("locale", domain.LocaleEN)
	member.SetPassword("member-password-1234")
	if err := app.Save(member); err != nil {
		t.Fatal(err)
	}
	native := &Native{App: app}
	group := domain.Group{Name: "Household"}
	cases := []struct {
		name, email, requestLocale, wantSubject string
	}{
		{"stored preference beats request", "english-member@example.test", "zh-TW,zh;q=0.9", "You're invited"},
		{"request locale for unknown address", "new-person@example.test", "en-US,en;q=0.9", "You're invited"},
		{"zh-TW fallback", "new-person@example.test", "", "邀請你加入"},
	}
	for _, tc := range cases {
		ctx := domain.WithRequestLocale(context.Background(), tc.requestLocale)
		if err := native.SendInvitation(ctx, domain.Invitation{Email: tc.email}, group, "", "https://subflow.example.test/invite/x"); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if subject := app.TestMailer.LastMessage().Subject; !strings.HasPrefix(subject, tc.wantSubject) {
			t.Errorf("%s: subject = %q", tc.name, subject)
		}
	}
}

func TestSendNotificationLinkLabelFollowsLocale(t *testing.T) {
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	app.Settings().SMTP.Enabled = true
	app.Settings().Meta.AppURL = "https://subflow.example.test"
	native := &Native{App: app}
	for locale, label := range map[string]string{domain.LocaleEN: "Open SubFlow", domain.LocaleZhTW: "開啟 SubFlow"} {
		if err := native.SendNotification(context.Background(), "member@example.test", locale, "subject", "body"); err != nil {
			t.Fatal(err)
		}
		if html := app.TestMailer.LastMessage().HTML; !strings.Contains(html, ">"+label+"</a>") {
			t.Errorf("%s link label missing: %s", locale, html)
		}
	}
}
