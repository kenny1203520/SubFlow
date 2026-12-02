package main

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestSetupStartupNotice(t *testing.T) {
	if got := setupStartupNotice(""); got != "" {
		t.Fatalf("empty link produced notice %q", got)
	}
	link := "https://localhost:5173/setup?token=one-time-token"
	notice := setupStartupNotice(link)
	for _, want := range []string{"FIRST-RUN SETUP REQUIRED", link, "\033[1;97;42m"} {
		if !strings.Contains(notice, want) {
			t.Fatalf("notice missing %q: %q", want, notice)
		}
	}
}

func TestSetupNoticePrintsAfterServerBanner(t *testing.T) {
	var out strings.Builder
	event := &core.ServeEvent{StartBannerFunc: func(string) { out.WriteString("Server started\n") }}
	withSetupNoticeAfterBanner(event, func() string { return "SETUP LINK\n" }, &out)
	if out.Len() != 0 {
		t.Fatalf("notice printed before the server banner: %q", out.String())
	}
	event.StartBannerFunc("https://localhost")
	if got := out.String(); got != "Server started\nSETUP LINK\n" {
		t.Fatalf("notice must follow the banner, got %q", got)
	}
}

func TestSetupNoticePrintsImmediatelyWithoutBanner(t *testing.T) {
	var out strings.Builder
	withSetupNoticeAfterBanner(&core.ServeEvent{}, func() string { return "SETUP LINK\n" }, &out)
	if out.String() != "SETUP LINK\n" {
		t.Fatalf("got %q", out.String())
	}
}
