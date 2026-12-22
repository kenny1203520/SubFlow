// Package adapterkit holds what the platform adapters share: outbound calls
// that never leak a credential, and text limits.
package adapterkit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const maxResponse = 64 << 10

// ErrRequest is a call that got no answer. The transport's own error is
// dropped on purpose: it quotes the URL, which may hold a token.
var ErrRequest = errors.New("chat platform request failed")

// StatusError is an answer outside 2xx. It carries no URL and no body.
type StatusError struct{ Status int }

func (e *StatusError) Error() string {
	return fmt.Sprintf("chat platform answered with status %d", e.Status)
}

// Client makes calls to one platform's API.
type Client struct{ http *http.Client }

// NewClient wraps base, which tests use to intercept requests. Redirects are
// not followed, so a call never leaves the host it was addressed to.
func NewClient(base *http.Client) Client {
	clone := http.Client{Timeout: 10 * time.Second}
	if base != nil {
		clone = *base
	}
	clone.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return Client{http: &clone}
}

// JSON sends body as JSON and decodes the answer into out, when given.
func (c Client) JSON(ctx context.Context, method, address string, header http.Header, body, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return ErrRequest
		}
		reader = bytes.NewReader(raw)
	}
	return c.do(ctx, method, address, "application/json", header, reader, out)
}

// Form posts url-encoded values.
func (c Client) Form(ctx context.Context, address string, values url.Values, out any) error {
	return c.do(ctx, http.MethodPost, address, "application/x-www-form-urlencoded", nil, strings.NewReader(values.Encode()), out)
}

func (c Client) do(ctx context.Context, method, address, contentType string, header http.Header, body io.Reader, out any) error {
	request, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return ErrRequest
	}
	for key, values := range header {
		request.Header[key] = values
	}
	if body != nil {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return ErrRequest
	}
	defer response.Body.Close()
	limited := io.LimitReader(response.Body, maxResponse)
	if response.StatusCode < 200 || response.StatusCode > 299 {
		_, _ = io.Copy(io.Discard, limited)
		return &StatusError{Status: response.StatusCode}
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, limited)
		return nil
	}
	if err := json.NewDecoder(limited).Decode(out); err != nil {
		return ErrRequest
	}
	return nil
}

// SecretEqual compares two secrets in constant time, whatever their lengths.
// An empty expectation matches nothing.
func SecretEqual(got, want string) bool {
	a, b := sha256.Sum256([]byte(got)), sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1 && want != ""
}

// Split cuts text into messages of at most limit characters, at line ends
// where it can.
func Split(text string, limit int) []string {
	var parts []string
	for utf8.RuneCountInString(text) > limit {
		head := string([]rune(text)[:limit])
		if cut := strings.LastIndexByte(head, '\n'); cut > 0 {
			parts, text = append(parts, head[:cut]), text[cut+1:]
			continue
		}
		parts, text = append(parts, head), text[len(head):]
	}
	if text != "" {
		parts = append(parts, text)
	}
	return parts
}

// Truncate shortens a label to at most limit characters.
func Truncate(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	return string([]rune(text)[:limit-1]) + "…"
}
