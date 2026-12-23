package domain

import (
	"context"
	"testing"
)

func TestResolveLocalePrefersFirstSupportedCandidate(t *testing.T) {
	cases := []struct {
		name       string
		candidates []string
		want       string
	}{
		{"no candidates", nil, LocaleZhTW},
		{"empty stored preference falls through", []string{"", "en-US,en;q=0.9"}, LocaleEN},
		{"stored preference wins", []string{"zh-TW", "en"}, LocaleZhTW},
		{"accept-language skips unsupported tags", []string{"fr-FR, en;q=0.8"}, LocaleEN},
		{"chinese variants map to zh-TW", []string{"zh-Hant-TW"}, LocaleZhTW},
		{"unsupported falls back", []string{"ja", "de"}, LocaleZhTW},
		{"underscore tag", []string{"en_GB"}, LocaleEN},
	}
	for _, tc := range cases {
		if got := ResolveLocale(tc.candidates...); got != tc.want {
			t.Errorf("%s: ResolveLocale(%q) = %q, want %q", tc.name, tc.candidates, got, tc.want)
		}
	}
}

func TestRequestLocaleRoundTrip(t *testing.T) {
	if got := RequestLocale(context.Background()); got != "" {
		t.Fatalf("empty context locale = %q", got)
	}
	if got := RequestLocale(WithRequestLocale(context.Background(), "en-US")); got != "en-US" {
		t.Fatalf("request locale = %q", got)
	}
}
