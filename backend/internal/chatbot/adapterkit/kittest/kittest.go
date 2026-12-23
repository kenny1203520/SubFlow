// Package kittest lets adapter tests record outbound calls and run a platform
// through the dispatcher without a database.
package kittest

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"subflow/internal/application"
	"subflow/internal/chatbot"
	"subflow/internal/domain"
)

// Call is one outbound request.
type Call struct {
	Method string
	URL    string
	Header http.Header
	Body   string
}

// JSON decodes the request body.
func (c Call) JSON(t testing.TB) map[string]any {
	t.Helper()
	value := map[string]any{}
	if err := json.Unmarshal([]byte(c.Body), &value); err != nil {
		t.Fatalf("%s %s: body %q: %v", c.Method, c.URL, c.Body, err)
	}
	return value
}

type answer struct {
	status int
	body   string
}

// Recorder is an HTTP transport that answers from a script.
type Recorder struct {
	mu      sync.Mutex
	calls   []Call
	answers map[string]answer
}

func NewRecorder() *Recorder { return &Recorder{answers: map[string]answer{}} }

func (r *Recorder) Client() *http.Client { return &http.Client{Transport: r} }

// Answer sets the response for URLs containing fragment.
func (r *Recorder) Answer(fragment string, status int, body string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.answers[fragment] = answer{status, body}
}

// Fail makes matching calls fail; status 0 is a transport error.
func (r *Recorder) Fail(fragment string, status int) { r.Answer(fragment, status, `{}`) }

func (r *Recorder) Calls() []Call {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Call(nil), r.calls...)
}

func (r *Recorder) RoundTrip(request *http.Request) (*http.Response, error) {
	var body []byte
	if request.Body != nil {
		body, _ = io.ReadAll(request.Body)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	address := request.URL.String()
	r.calls = append(r.calls, Call{Method: request.Method, URL: address, Header: request.Header.Clone(), Body: string(body)})
	reply := answer{http.StatusOK, `{}`}
	for fragment, value := range r.answers {
		if strings.Contains(address, fragment) {
			reply = value
		}
	}
	if reply.status == 0 {
		return nil, errors.New("connection refused to " + address)
	}
	header := http.Header{"Location": {"https://elsewhere.test/"}}
	return &http.Response{StatusCode: reply.status, Header: header, Body: io.NopCloser(strings.NewReader(reply.body)), Request: request}, nil
}

// Facade knows only what an unbound chat needs: claiming events, codes and
// audit rows. Anything else panics.
type Facade struct {
	chatbot.Facade
	Config application.ChatPlatformConfig
	// Exposed marks text that holds a linking code.
	Exposed string
	// ClaimError makes recording an event fail.
	ClaimError error

	mu     sync.Mutex
	seen   map[string]bool
	Audits []string
}

func (f *Facade) PlatformConfig(context.Context, string) (application.ChatPlatformConfig, error) {
	return f.Config, nil
}

func (f *Facade) ClaimEvent(_ context.Context, platform, eventID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.seen == nil {
		f.seen = map[string]bool{}
	}
	if f.ClaimError != nil {
		return false, f.ClaimError
	}
	fresh := !f.seen[platform+"|"+eventID]
	f.seen[platform+"|"+eventID] = true
	return fresh, nil
}

func (f *Facade) Audit(_ context.Context, _, _, action, outcome string, _ map[string]any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Audits = append(f.Audits, action+":"+outcome)
	return nil
}

func (f *Facade) RevokeExposedCodes(_ context.Context, _ domain.ChatIdentity, text string) (bool, error) {
	return f.Exposed != "" && strings.Contains(text, f.Exposed), nil
}

func (f *Facade) Reference(_, id string) string { return "ref" }

func (f *Facade) AutoLink(context.Context, domain.ChatIdentity, string) error { return nil }

func (f *Facade) Account(context.Context, domain.ChatIdentity) (string, error) { return "", nil }

func (f *Facade) Binding(context.Context, string, string) (*domain.ChatBinding, error) {
	return nil, nil
}

// Dispatcher runs one adapter with its outbound calls recorded.
func Dispatcher(facade *Facade, recorder *Recorder, descriptor chatbot.Descriptor) *chatbot.Dispatcher {
	build := descriptor.New
	descriptor.New = func(config chatbot.Config) (chatbot.Platform, error) {
		config.HTTPClient = recorder.Client()
		return build(config)
	}
	registry := chatbot.NewRegistry()
	registry.Register(descriptor)
	return chatbot.NewDispatcher(facade, registry, nil)
}
