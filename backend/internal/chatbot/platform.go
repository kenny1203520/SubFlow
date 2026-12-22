// Package chatbot is the platform-neutral chat bot: the platform port, the
// commands and the chain that runs them. What a chat identity may do is decided
// by application.ChatService.
//
// A platform adapter lives in its own package, implements Platform and calls
// Register from init. Nothing in this package names a particular platform.
package chatbot

import (
	"context"
	"errors"
	"net/http"

	"subflow/internal/domain"
)

var (
	// ErrUnauthorized is returned by Receive for a missing or wrong
	// signature. Adapters compare signatures in constant time.
	ErrUnauthorized = errors.New("webhook signature is invalid")
	// ErrDisabled means the platform is unknown or not enabled.
	ErrDisabled = errors.New("chat platform is not enabled")
	ErrTooLarge = errors.New("webhook request is too large")
)

// Inbound is one raw webhook request. Body is already size-limited.
type Inbound struct {
	Header http.Header
	Body   []byte
}

// Event is one message or button press, stripped of platform detail.
type Event struct {
	// ID is unique per platform and stable across redeliveries.
	ID     string
	ChatID string
	// UserID is the platform's id of the person who acted.
	UserID   string
	UserName string
	// Text is a command line such as "/add 120 lunch". A button press
	// carries the button's Command here.
	Text string
	// Locale is the user's language tag, when the platform reports one.
	Locale string
	// Private marks a one-to-one chat with the bot.
	Private bool
	// ReplyToken is whatever the adapter needs to answer this event.
	ReplyToken string
	// MovedTo is set when the platform replaced ChatID with another id, as
	// Telegram does when a group becomes a supergroup. Such an event carries
	// no command and its binding follows the chat.
	MovedTo string
}

// Button either sends Command back to the bot or opens URL.
type Button struct {
	Label   string
	Command string
	URL     string
	// WebApp asks for the platform's embedded web view, when it has one.
	WebApp bool
}

// Reply is a neutral answer. An empty Text means there is nothing to say.
type Reply struct {
	Text    string
	Buttons []Button
	// Private replies must be shown only to the sender: they carry links
	// that act as that person.
	Private bool
}

// Response is the HTTP answer to a webhook request.
type Response struct {
	Status      int
	ContentType string
	Body        []byte
}

// Delivery is a verified and parsed webhook request.
type Delivery struct {
	Events []Event
	// Response, when set with no events, is returned as is (a Discord PING,
	// a platform's verification challenge).
	Response *Response
	// State is the adapter's own data, handed back to Respond.
	State any
}

// Outcome pairs an event with its answer. The reply is empty for ignored and
// redelivered events.
type Outcome struct {
	Event Event
	Reply Reply
}

// Capabilities are the facts commands need about a platform.
type Capabilities struct {
	// PrivateReplies means a Private reply can be shown to the sender alone
	// inside a group chat. Without it, links are only given in private chats.
	PrivateReplies bool
	// OAuthProvider names the PocketBase OAuth provider whose user ids equal
	// this platform's chat user ids, or is empty. Name one only when that
	// equality always holds.
	OAuthProvider string
}

// Platform adapts one chat service.
type Platform interface {
	Name() string
	Capabilities() Capabilities
	// Receive verifies the signature and parses the request. It must not act
	// on anything unverified.
	Receive(ctx context.Context, inbound Inbound) (Delivery, error)
	// Respond delivers the replies, by API calls or in the response body,
	// and returns the webhook's HTTP response.
	Respond(ctx context.Context, delivery Delivery, outcomes []Outcome) (Response, error)
}

// Pusher is implemented by platforms that can message a chat unprompted.
type Pusher interface {
	Push(ctx context.Context, chatID string, reply Reply) error
}

// Abandoner is implemented by platforms that acknowledge a request before the
// command runs. Abandon replaces what they already showed when it cannot run.
type Abandoner interface {
	Abandon(ctx context.Context, delivery Delivery, reply Reply) error
}

// CredentialVerifier is implemented by platforms whose embedded web view
// proves who opened it, such as Telegram initData or a LINE ID token.
type CredentialVerifier interface {
	VerifyCredential(ctx context.Context, credential string) (domain.ChatIdentity, error)
}

// MiniAppLinker is implemented by platforms that open the web page as a mini
// app. The returned address must hold no secret.
type MiniAppLinker interface {
	// MiniAppAddress turns the web page URL for a binding into the address
	// the platform opens, or reports false when mini apps are not set up.
	MiniAppAddress(webURL, bindingID string) (string, bool)
}
