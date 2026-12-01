package application

import (
	"strings"
	"testing"

	"subflow/internal/domain"
)

func TestNotificationEmailContentPerLocale(t *testing.T) {
	cases := []struct {
		locale, noteType, subject, bodyFragment string
	}{
		{domain.LocaleEN, "password_changed", "SubFlow: Password changed", "You have a new SubFlow notice: Password changed."},
		{domain.LocaleZhTW, "password_changed", "SubFlow：密碼已變更", "你有一則新的 SubFlow 通知：密碼已變更。"},
		{"", "group_invitation", "SubFlow：群組邀請", "群組邀請"},
		{domain.LocaleEN, "unknown_type", "SubFlow: Important SubFlow notice", "Important SubFlow notice"},
		{domain.LocaleZhTW, "unknown_type", "SubFlow：重要的 SubFlow 通知", "重要的 SubFlow 通知"},
	}
	for _, tc := range cases {
		subject, body := notificationEmailContent(&domain.Notification{Type: tc.noteType}, tc.locale)
		if subject != tc.subject || !strings.Contains(body, tc.bodyFragment) {
			t.Errorf("%q/%s = %q / %q", tc.locale, tc.noteType, subject, body)
		}
	}
}

func TestNotificationEmailLocalesCoverTheSameTypes(t *testing.T) {
	en, zh := notificationEmailText[domain.LocaleEN].titles, notificationEmailText[domain.LocaleZhTW].titles
	if len(en) != len(zh) {
		t.Fatalf("locale tables differ: en=%d zh-TW=%d", len(en), len(zh))
	}
	for key := range en {
		if zh[key] == "" {
			t.Errorf("zh-TW is missing %s", key)
		}
	}
}
