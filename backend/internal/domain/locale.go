package domain

import (
	"context"
	"strings"
)

// Locales the product ships messages for. zh-TW is the fallback, matching the
// frontend's own fallback in i18n.ts.
const (
	LocaleZhTW = "zh-TW"
	LocaleEN   = "en"
)

// ResolveLocale returns the first supported locale among the candidates, in
// order of preference (for example the recipient's stored preference, then
// the request's Accept-Language). A candidate may be a single tag ("en-US")
// or an Accept-Language list ("fr, en;q=0.8").
func ResolveLocale(candidates ...string) string {
	for _, candidate := range candidates {
		for _, item := range strings.Split(candidate, ",") {
			tag, _, _ := strings.Cut(item, ";")
			primary, _, _ := strings.Cut(strings.ReplaceAll(strings.TrimSpace(tag), "_", "-"), "-")
			switch strings.ToLower(primary) {
			case "en":
				return LocaleEN
			case "zh":
				return LocaleZhTW
			}
		}
	}
	return LocaleZhTW
}

type requestLocaleKey struct{}

// WithRequestLocale carries the caller's language (typically Accept-Language)
// to code that renders messages for that request.
func WithRequestLocale(ctx context.Context, locale string) context.Context {
	return context.WithValue(ctx, requestLocaleKey{}, locale)
}

func RequestLocale(ctx context.Context) string {
	locale, _ := ctx.Value(requestLocaleKey{}).(string)
	return locale
}
