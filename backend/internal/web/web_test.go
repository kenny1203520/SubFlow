package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

func event(method, target string) (*core.RequestEvent, *httptest.ResponseRecorder) {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(method, target, nil)
	return &core.RequestEvent{Event: router.Event{Response: response, Request: request}}, response
}
func TestEmbeddedIndexAndSPAFallback(t *testing.T) {
	for _, target := range []string{"/", "/invite/test-token"} {
		e, response := event(http.MethodGet, target)
		if err := serve(e, target); err != nil {
			t.Fatal(err)
		}
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "SubFlow backend is running") {
			t.Fatalf("unexpected response for %s: %d %s", target, response.Code, response.Body.String())
		}
		if response.Header().Get("Cache-Control") != "no-cache" {
			t.Fatal("index must not be cached")
		}
		if response.Header().Get("Content-Security-Policy") == "" || response.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal("security headers missing")
		}
	}
}
func TestReservedAndMissingAssetReturnNotFound(t *testing.T) {
	for _, target := range []string{"/api/unknown", "/_/unknown", "/assets/missing.js"} {
		e, _ := event(http.MethodGet, target)
		err := serve(e, target)
		apiErr, ok := err.(*router.ApiError)
		if !ok || apiErr.Status != http.StatusNotFound {
			t.Fatalf("%s: %#v", target, err)
		}
	}
}
func TestHeadReturnsNoBody(t *testing.T) {
	e, response := event(http.MethodHead, "/")
	if err := serve(e, "/"); err != nil {
		t.Fatal(err)
	}
	if response.Body.Len() != 0 {
		t.Fatal("HEAD response must not include a body")
	}
}

func TestMaintenanceHandlerRejectsTraversalAndKeepsAPIMaintenanceResponse(t *testing.T) {
	handler := MaintenanceHandler()
	for _, target := range []string{"/../index.html", "/assets/../../index.html", "/%2e%2e/index.html"} {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, target, nil)
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusNotFound {
			t.Errorf("%s: expected 404 for invalid embedded path, got %d", target, response.Code)
		}
	}

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/subflow/v1/runtime/status", nil)
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("business API must remain unavailable during maintenance, got %d", response.Code)
	}
}

func TestCSPAllowsProtectedBlobPreviewsWithoutRelaxingScripts(t *testing.T) {
	e, response := event(http.MethodGet, "/")
	if err := serve(e, "/"); err != nil {
		t.Fatal(err)
	}
	policy := response.Header().Get("Content-Security-Policy")
	var connect string
	for _, directive := range strings.Split(policy, ";") {
		if strings.HasPrefix(strings.TrimSpace(directive), "connect-src ") {
			connect = directive
		}
	}
	if !strings.Contains(connect, "blob:") {
		t.Fatal("PDF and Office previews must be able to read their authorized blob URLs")
	}
	if strings.Contains(policy, "'unsafe-eval'") || !strings.Contains(policy, "worker-src 'self';") || !strings.Contains(policy, "object-src 'none';") {
		t.Fatal("blob preview support must retain script, worker and object restrictions")
	}
}

func headersOf(t *testing.T, target string) http.Header {
	t.Helper()
	e, response := event(http.MethodGet, target)
	// PocketBase's own middleware sets this before the handler runs.
	response.Header().Set("X-Frame-Options", "SAMEORIGIN")
	if err := serve(e, e.Request.URL.Path); err != nil {
		t.Fatal(err)
	}
	return response.Header()
}

func directive(headers http.Header, name string) string {
	for _, value := range strings.Split(headers.Get("Content-Security-Policy"), ";") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(value), name+" "); ok {
			return rest
		}
	}
	return ""
}

func TestOnlyTheChatPageMayBeEmbeddedAndReachLINE(t *testing.T) {
	for _, target := range []string{"/chat-web", "/chat-web/", "/chat-web?binding=b1"} {
		headers := headersOf(t, target)
		if headers.Get("X-Frame-Options") != "" || directive(headers, "frame-ancestors") != "https://web.telegram.org" {
			t.Errorf("%s: framing %q %q", target, headers.Get("X-Frame-Options"), directive(headers, "frame-ancestors"))
		}
		if !strings.Contains(directive(headers, "script-src"), "https://static.line-scdn.net") || !strings.Contains(directive(headers, "connect-src"), "https://api.line.me") {
			t.Errorf("%s: LINE blocked: %s", target, headers.Get("Content-Security-Policy"))
		}
		if policy := headers.Get("Content-Security-Policy"); strings.Contains(policy, "unsafe-eval") || strings.Contains(directive(headers, "script-src"), "unsafe-inline") || directive(headers, "object-src") != "'none'" {
			t.Errorf("%s: relaxed too far: %s", target, policy)
		}
	}
	for _, target := range []string{"/", "/index.html", "/groups", "/invite/token", "/chat-website", "/chat-web/other", "/admin/chatbot"} {
		headers := headersOf(t, target)
		if headers.Get("X-Frame-Options") != "SAMEORIGIN" || directive(headers, "frame-ancestors") != "'self'" {
			t.Errorf("%s: framing relaxed", target)
		}
		if strings.Contains(headers.Get("Content-Security-Policy"), "line-scdn") || strings.Contains(headers.Get("Content-Security-Policy"), "line.me") || strings.Contains(headers.Get("Content-Security-Policy"), "telegram") {
			t.Errorf("%s: policy relaxed: %s", target, headers.Get("Content-Security-Policy"))
		}
	}
}
