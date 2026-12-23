package application_test

import (
	"testing"

	"subflow/internal/application"
)

func TestPublicURLNeedsAPublicHTTPSOrigin(t *testing.T) {
	for configured, want := range map[string]string{
		"https://subflow.example/":  "https://subflow.example/hook",
		"http://subflow.example":    "",
		"https://subflow.example/a": "",
		"":                          "",
	} {
		chat := &application.ChatService{ApplicationURL: func() string { return configured }}
		if got := chat.PublicURL("/hook"); got != want {
			t.Errorf("%q: %q, want %q", configured, got, want)
		}
	}
	if got := (&application.ChatService{}).PublicURL("/hook"); got != "" {
		t.Error(got)
	}
}
