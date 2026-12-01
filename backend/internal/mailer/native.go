package mailer

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"io"
	"net/mail"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	pbmailer "ganigeorgiev.com/pocketbase/pocketbase/tools/mailer"

	"subflow/internal/domain"
	"subflow/internal/publicurl"
)

//go:embed assets/logo.png
var invitationLogoPNG []byte

// Native sends invitation email through PocketBase's own configured mailer
// (Settings.SMTP, configured by the PocketBase administrator), the same client PocketBase itself uses for
// password-reset and verification email — so invitations stop requiring a
// second, separately-configured SMTP client.
type Native struct{ App core.App }

func (m *Native) Configured() bool { return m.App.Settings().SMTP.Enabled }

func (m *Native) SendNotification(ctx context.Context, recipient, locale, subject, body string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !m.Configured() {
		return fmt.Errorf("smtp is not configured")
	}
	settings := m.App.Settings()
	appURL, err := publicurl.Parse(settings.Meta.AppURL)
	if err != nil {
		return fmt.Errorf("%w: PocketBase Application URL must be a valid root HTTPS URL", domain.ErrConfiguration)
	}
	senderName := settings.Meta.SenderName
	if senderName == "" {
		senderName = "SubFlow"
	}
	text := body + "\r\n\r\n" + appURL.String()
	html := "<!doctype html><html><body style=\"font-family:Arial,sans-serif;color:#16161a\"><h1>" + escapeHTML(subject) + "</h1><p>" + strings.ReplaceAll(escapeHTML(body), "\n", "<br>") + "</p><p><a href=\"" + escapeHTML(appURL.String()) + "\">" + escapeHTML(messagesFor(locale).openApp) + "</a></p></body></html>"
	message := &pbmailer.Message{From: mail.Address{Name: senderName, Address: settings.Meta.SenderAddress}, To: []mail.Address{{Address: recipient}}, Subject: subject, HTML: html, Text: text}
	return m.App.NewMailClient().Send(message)
}

// mailMessages holds every user-facing string this package renders, per
// locale. Format arguments are noted on each field.
type mailMessages struct {
	openApp             string
	invitationSubject   string // group name, sender name
	invitationIntro     string // group name
	invitationIntroFrom string // inviter name, group name
	invitationAccept    string
	invitationIgnore    string
	invitationExpires   string // date
	signOff             string // sender name; "\n" separates lines
}

var mailText = map[string]mailMessages{
	domain.LocaleZhTW: {
		openApp:             "開啟 SubFlow",
		invitationSubject:   "邀請你加入「%s」— %s",
		invitationIntro:     "你已受邀加入群組「%s」，一起管理共同支出、訂閱與分帳。",
		invitationIntroFrom: "%s 邀請你加入群組「%s」，一起管理共同支出、訂閱與分帳。",
		invitationAccept:    "加入群組",
		invitationIgnore:    "如果你不認識寄件者，或不想加入這個群組，可以忽略這封信件。",
		invitationExpires:   "此邀請將於 %s 前失效。",
		signOff:             "Thanks,\n%s 團隊",
	},
	domain.LocaleEN: {
		openApp:             "Open SubFlow",
		invitationSubject:   "You're invited to join \"%s\" — %s",
		invitationIntro:     "You've been invited to join the group \"%s\" to manage shared expenses, subscriptions, and splits together.",
		invitationIntroFrom: "%s invited you to join the group \"%s\" to manage shared expenses, subscriptions, and splits together.",
		invitationAccept:    "Join group",
		invitationIgnore:    "If you don't recognize the sender or don't want to join this group, you can ignore this email.",
		invitationExpires:   "This invitation expires on %s.",
		signOff:             "Thanks,\nThe %s team",
	},
}

func messagesFor(locale string) mailMessages {
	return mailText[domain.ResolveLocale(locale)]
}

// The layout (white background, #16161a text, Source Sans Pro stack, black
// rounded button) mirrors PocketBase's own built-in auth email templates
// (mails/templates/layout.go) so this reads as visually consistent with the
// password-reset/verification mail recipients may already have seen from
// this app, rather than a distinct, less trustworthy-looking message.
func (m *Native) SendInvitation(ctx context.Context, inv domain.Invitation, group domain.Group, inviterName, url string) error {
	settings := m.App.Settings()
	senderName := settings.Meta.SenderName
	if senderName == "" {
		senderName = "SubFlow"
	}
	locale := domain.ResolveLocale(m.storedLocale(inv.Email), domain.RequestLocale(ctx))
	subject, html, text := renderInvitation(locale, senderName, inv, group, inviterName, url)
	message := &pbmailer.Message{
		From:              mail.Address{Name: senderName, Address: settings.Meta.SenderAddress},
		To:                []mail.Address{{Address: inv.Email}},
		Subject:           subject,
		HTML:              html,
		Text:              text,
		InlineAttachments: map[string]io.Reader{"logo.png": bytes.NewReader(invitationLogoPNG)},
	}
	return m.App.NewMailClient().Send(message)
}

// storedLocale returns the invitee's saved language when the address already
// belongs to an account; an unknown address has no preference.
func (m *Native) storedLocale(email string) string {
	record, err := m.App.FindAuthRecordByEmail("users", email)
	if err != nil {
		return ""
	}
	return record.GetString("locale")
}

func renderInvitation(locale, senderName string, inv domain.Invitation, group domain.Group, inviterName, url string) (subject, html, text string) {
	msg := messagesFor(locale)
	intro := fmt.Sprintf(msg.invitationIntro, escapeHTML(group.Name))
	introText := fmt.Sprintf(msg.invitationIntro, group.Name)
	if inviterName != "" {
		intro = fmt.Sprintf(msg.invitationIntroFrom, "<strong>"+escapeHTML(inviterName)+"</strong>", escapeHTML(group.Name))
		introText = fmt.Sprintf(msg.invitationIntroFrom, inviterName, group.Name)
	}

	descriptionHTML := ""
	descriptionText := ""
	if group.Description != "" {
		descriptionHTML = fmt.Sprintf(`<p style="margin:0 0 20px;padding:12px 16px;background:#f5f5f7;border-radius:6px;color:#4a4a52;font-size:13px;">%s</p>`, escapeHTML(group.Description))
		descriptionText = fmt.Sprintf("\r\n%s\r\n", group.Description)
	}

	expiresHTML := ""
	expiresText := ""
	if !inv.ExpiresAt.IsZero() {
		expires := fmt.Sprintf(msg.invitationExpires, inv.ExpiresAt.Format("2006-01-02"))
		expiresHTML = fmt.Sprintf(`<p style="margin:20px 0 0;color:#8a8a94;font-size:12px;">%s</p>`, expires)
		expiresText = "\r\n" + expires + "\r\n"
	}
	signOff := fmt.Sprintf(msg.signOff, senderName)

	html = fmt.Sprintf(`<!doctype html>
<html>
<body style="margin:0;padding:32px 16px;background:#f5f5f7;font-family:'Source Sans Pro',Helvetica,Arial,sans-serif;">
<table role="presentation" width="100%%" style="max-width:480px;margin:0 auto;background:#ffffff;border-radius:10px;padding:32px;">
<tr><td>
<div style="display:flex;align-items:center;gap:10px;margin-bottom:24px;">
<img src="cid:logo.png" width="32" height="32" alt="%s" style="border-radius:8px;">
<strong style="font-size:16px;color:#16161a;">%s</strong>
</div>
<p style="margin:0 0 20px;color:#16161a;font-size:14px;line-height:20px;">%s</p>
%s
<p style="margin:0 0 24px;">
<a href="%s" style="display:inline-block;min-width:150px;padding:0 16px;line-height:40px;background:#16161a;color:#ffffff;text-decoration:none;font-size:14px;font-weight:600;border-radius:6px;text-align:center;">%s</a>
</p>
<p style="margin:0;color:#8a8a94;font-size:12px;line-height:18px;"><i>%s</i></p>
%s
<p style="margin:24px 0 0;color:#8a8a94;font-size:12px;">%s</p>
</td></tr>
</table>
</body>
</html>`, escapeHTML(senderName), escapeHTML(senderName), intro, descriptionHTML, url, msg.invitationAccept, msg.invitationIgnore, expiresHTML, strings.ReplaceAll(escapeHTML(signOff), "\n", "<br/>"))

	text = fmt.Sprintf("%s\r\n%s\r\n%s\r\n%s\r\n%s\r\n\r\n%s\r\n", introText, descriptionText, url, expiresText, msg.invitationIgnore, strings.ReplaceAll(signOff, "\n", "\r\n"))
	subject = fmt.Sprintf(msg.invitationSubject, group.Name, senderName)
	return subject, html, text
}

func escapeHTML(value string) string {
	var buf bytes.Buffer
	for _, r := range value {
		switch r {
		case '&':
			buf.WriteString("&amp;")
		case '<':
			buf.WriteString("&lt;")
		case '>':
			buf.WriteString("&gt;")
		case '"':
			buf.WriteString("&quot;")
		default:
			buf.WriteRune(r)
		}
	}
	return buf.String()
}
