package adapterkit_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"subflow/internal/chatbot/adapterkit"
	"subflow/internal/chatbot/adapterkit/kittest"
)

func TestSplitAndTruncate(t *testing.T) {
	if got := adapterkit.Split("ab\ncd\nef", 5); !slices.Equal(got, []string{"ab", "cd\nef"}) {
		t.Errorf("split at lines = %q", got)
	}
	if got := adapterkit.Split("分帳分帳分", 2); !slices.Equal(got, []string{"分帳", "分帳", "分"}) {
		t.Errorf("split without lines = %q", got)
	}
	if got := adapterkit.Truncate("分帳群組", 3); got != "分帳…" {
		t.Errorf("truncate = %q", got)
	}
}

func TestSecretEqual(t *testing.T) {
	if !adapterkit.SecretEqual("a", "a") || adapterkit.SecretEqual("a", "b") || adapterkit.SecretEqual("", "") {
		t.Error("secret comparison is wrong")
	}
}

func TestErrorsNeverQuoteTheAddress(t *testing.T) {
	recorder := kittest.NewRecorder()
	recorder.Fail("example.test", 0)
	client := adapterkit.NewClient(recorder.Client())
	err := client.JSON(context.Background(), http.MethodPost, "https://example.test/botSECRET/x", nil, map[string]any{}, nil)
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("transport error = %v", err)
	}
	recorder.Fail("example.test", http.StatusFound)
	err = client.JSON(context.Background(), http.MethodPost, "https://example.test/botSECRET/x", nil, map[string]any{}, nil)
	if err == nil || strings.Contains(err.Error(), "SECRET") || len(recorder.Calls()) != 2 {
		t.Fatalf("redirect error = %v after %d calls", err, len(recorder.Calls()))
	}
}
