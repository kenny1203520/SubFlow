package web

import (
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

//go:embed all:dist
var embedded embed.FS

var assets = mustSub(embedded, "dist")

func Register(e *core.ServeEvent) {
	handler := func(request *core.RequestEvent) error {
		return serve(request, request.Request.URL.Path)
	}
	e.Router.GET("/{path...}", handler)
}

// MaintenanceHandler serves the embedded SPA while PocketBase is closed for
// backup or migration. Business APIs remain unavailable until the normal
// PocketBase server takes ownership of the listener.
func MaintenanceHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setHTTPHeaders(w)
		requestPath := strings.TrimPrefix(r.URL.Path, "/")
		if strings.HasPrefix(requestPath, "api/") || requestPath == "api" || strings.HasPrefix(requestPath, "_/") || requestPath == "_" {
			w.Header().Set("Retry-After", "3")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":{"code":"maintenance","message":"Service maintenance is in progress"}}`))
			return
		}
		requestPath = strings.TrimSuffix(requestPath, "/")
		if requestPath != "" && !fs.ValidPath(requestPath) {
			http.NotFound(w, r)
			return
		}
		clean := requestPath
		if clean == "" || path.Ext(clean) == "" {
			clean = "index.html"
		}
		data, err := fs.ReadFile(assets, clean)
		if err != nil {
			if path.Ext(clean) != "" {
				http.NotFound(w, r)
				return
			}
			clean = "index.html"
			data, err = fs.ReadFile(assets, clean)
		}
		if err != nil {
			http.Error(w, "SubFlow is starting", http.StatusServiceUnavailable)
			return
		}
		contentType := mime.TypeByExtension(path.Ext(clean))
		if contentType == "" {
			contentType = http.DetectContentType(data)
		}
		w.Header().Set("Content-Type", contentType)
		if strings.HasPrefix(clean, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if r.Method == http.MethodGet {
			_, _ = w.Write(data)
		}
	})
}

func serve(e *core.RequestEvent, requestPath string) error {
	setSecurityHeaders(e)
	clean := strings.TrimPrefix(path.Clean("/"+requestPath), "/")
	if clean == "." || clean == "" {
		clean = "index.html"
	}
	if strings.HasPrefix(clean, "api/") || clean == "api" || strings.HasPrefix(clean, "_/") || clean == "_" {
		return e.NotFoundError("Not found", nil)
	}
	if clean == chatWebDocument {
		relaxForChatWeb(e.Response.Header())
	}
	data, err := fs.ReadFile(assets, clean)
	if err != nil {
		if path.Ext(clean) != "" {
			return e.NotFoundError("Asset not found", nil)
		}
		clean = "index.html"
		data, err = fs.ReadFile(assets, clean)
		if err != nil {
			return e.NotFoundError("Frontend is not available", err)
		}
	}
	if strings.HasPrefix(clean, "assets/") {
		e.Response.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		e.Response.Header().Set("Cache-Control", "no-cache")
	}
	contentType := mime.TypeByExtension(path.Ext(clean))
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}
	if e.Request.Method == http.MethodHead {
		e.Response.Header().Set("Content-Type", contentType)
		return e.NoContent(http.StatusOK)
	}
	return e.Blob(http.StatusOK, contentType, data)
}

func setSecurityHeaders(e *core.RequestEvent) {
	setHTTPHeaders(e.Response)
}

func setHTTPHeaders(w http.ResponseWriter) {
	headers := w.Header()
	headers.Set("X-Content-Type-Options", "nosniff")
	headers.Set("X-Frame-Options", "SAMEORIGIN")
	headers.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	headers.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	headers.Set("Content-Security-Policy", appPolicy.String())
}

// chatWebDocument is the one page a chat platform embeds or signs in to.
const chatWebDocument = "chat-web"

// relaxForChatWeb widens the policy of the chat page alone: LINE's LIFF SDK
// and the endpoints it calls, and framing by Telegram Web, which shows mini
// apps in an iframe. X-Frame-Options cannot name an origin, so it is dropped
// and frame-ancestors governs framing.
func relaxForChatWeb(headers http.Header) {
	headers.Del("X-Frame-Options")
	headers.Set("Content-Security-Policy", chatWebPolicy.String())
}

// policy is a Content-Security-Policy as ordered directives.
type policy []struct{ name, sources string }

func (p policy) String() string {
	directives := make([]string, len(p))
	for i, directive := range p {
		directives[i] = directive.name + " " + directive.sources
	}
	return strings.Join(directives, "; ")
}

// with copies the policy, appending sources to the named directives, or
// replacing those given in set.
func (p policy) with(add, set map[string]string) policy {
	result := slices.Clone(p)
	for i := range result {
		if sources, ok := add[result[i].name]; ok {
			result[i].sources += " " + sources
		}
		if sources, ok := set[result[i].name]; ok {
			result[i].sources = sources
		}
	}
	return result
}

// appPolicy's script-src/frame-src/connect-src allowlist the CAPTCHA providers
// CaptchaChallenge.vue can render (Turnstile, hCaptcha, reCAPTCHA, ALTCHA) so
// their widget script, challenge iframe, and verification XHR aren't blocked
// regardless of which provider is configured.
var appPolicy = policy{
	{"default-src", "'self'"},
	{"script-src", "'self' https://challenges.cloudflare.com https://js.hcaptcha.com https://www.google.com/recaptcha/ https://www.gstatic.com/recaptcha/ https://cdn.jsdelivr.net"},
	{"style-src", "'self' 'unsafe-inline'"},
	{"font-src", "'self'"},
	{"img-src", "'self' data: blob:"},
	{"connect-src", "'self' blob: https://challenges.cloudflare.com https://hcaptcha.com https://*.hcaptcha.com https://www.google.com"},
	{"frame-src", "https://challenges.cloudflare.com https://newassets.hcaptcha.com https://www.google.com/recaptcha/"},
	{"worker-src", "'self'"},
	{"object-src", "'none'"},
	{"base-uri", "'self'"},
	{"frame-ancestors", "'self'"},
}

// The LINE hosts are the ones the LIFF SDK addresses; LINE publishes no list.
var chatWebPolicy = appPolicy.with(map[string]string{
	"script-src":  "https://static.line-scdn.net",
	"connect-src": "https://api.line.me https://access.line.me https://liff.line.me https://liffsdk.line-scdn.net",
}, map[string]string{"frame-ancestors": "https://web.telegram.org"})

func mustSub(root fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(root, dir)
	if err != nil {
		panic(err)
	}
	return sub
}
