package chatbot

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"subflow/internal/application"
	"subflow/internal/auditflood"
	"subflow/internal/domain"
)

const (
	// MaxWebhookBytes is the largest webhook request accepted.
	MaxWebhookBytes   = 256 << 10
	maxEvents         = 100
	maxEventText      = 2000
	maxEventID        = 200
	rateLimitCommands = 20
	rateLimitWindow   = time.Minute
	abandonTimeout    = 5 * time.Second
)

// Dispatcher takes a webhook request from a platform to its HTTP response:
// size limit, signature, then for each command event deduplication, rate
// limit, identity, authorization and execution under an audit decorator.
type Dispatcher struct {
	facade  Facade
	factory Factory
	router  *Router
	handle  step
	now     func() time.Time
}

// NewDispatcher builds a dispatcher with the standard commands.
func NewDispatcher(facade Facade, registry *Registry, now func() time.Time) *Dispatcher {
	if now == nil {
		now = time.Now
	}
	d := &Dispatcher{facade: facade, factory: Factory{Registry: registry, Configs: facade}, now: now}
	d.router = NewRouter(Commands(facade)...)
	d.handle = chain(execute,
		deduplicate(facade),
		limitRate(facade, auditflood.New(rateLimitCommands, rateLimitWindow), now),
		audited(facade),
		identify(facade),
		authorize(),
	)
	return d
}

// Factory gives transports the enabled adapters.
func (d *Dispatcher) Factory() Factory { return d.factory }

// Handle processes one webhook request. It returns ErrDisabled, ErrTooLarge or
// ErrUnauthorized for requests to refuse.
func (d *Dispatcher) Handle(ctx context.Context, name string, inbound Inbound) (Response, error) {
	platform, settings, err := d.factory.Platform(ctx, name)
	if err != nil {
		return Response{}, err
	}
	if len(inbound.Body) > MaxWebhookBytes {
		return Response{}, d.refuse(ctx, name, "too_large", ErrTooLarge)
	}
	delivery, err := platform.Receive(ctx, inbound)
	if errors.Is(err, ErrUnauthorized) {
		return Response{}, d.refuse(ctx, name, "bad_signature", ErrUnauthorized)
	}
	if err != nil {
		return Response{}, d.refuse(ctx, name, "unreadable", errors.Join(domain.ErrInvalid, err))
	}
	if len(delivery.Events) == 0 && delivery.Response != nil {
		return *delivery.Response, nil
	}
	if len(delivery.Events) > maxEvents {
		return Response{}, d.refuse(ctx, name, "too_many_events", ErrTooLarge)
	}
	ctx = application.VerifiedChatContext(ctx, name)
	outcomes := make([]Outcome, 0, len(delivery.Events))
	for _, event := range delivery.Events {
		reply, err := d.event(ctx, platform, settings, event)
		if err != nil {
			abandon(ctx, platform, delivery, event)
			return Response{}, err
		}
		outcomes = append(outcomes, Outcome{Event: event, Reply: reply})
	}
	response, err := platform.Respond(ctx, delivery, outcomes)
	if err != nil {
		// The writes are done and recorded as seen, so a redelivery could
		// not help. Errors may quote API URLs holding tokens: log no detail.
		slog.ErrorContext(ctx, "chat reply could not be delivered", "platform", name)
		return Response{Status: http.StatusOK}, nil
	}
	return response, nil
}

// abandon tells the sender the command did not run, on platforms already
// showing that it is in progress.
func abandon(ctx context.Context, platform Platform, delivery Delivery, event Event) {
	abandoner, ok := platform.(Abandoner)
	if !ok {
		return
	}
	// The request may be what was cancelled.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), abandonTimeout)
	defer cancel()
	if err := abandoner.Abandon(ctx, delivery, Reply{Text: translate(language(event.Locale, LangZH), "failed")}); err != nil {
		slog.ErrorContext(ctx, "chat failure reply could not be delivered", "platform", platform.Name())
	}
}

func (d *Dispatcher) refuse(ctx context.Context, platform, reason string, cause error) error {
	if err := d.facade.Audit(ctx, "", "", application.AuditChatWebhookRefused, "failure", map[string]any{"platform": platform, "reason": reason}); err != nil {
		return errors.Join(domain.ErrAuditUnavailable, err, cause)
	}
	return cause
}

// event answers one event. The error is for failures that a redelivery should
// retry, which only happen before the event is claimed.
func (d *Dispatcher) event(ctx context.Context, platform Platform, settings map[string]string, event Event) (Reply, error) {
	if event.MovedTo != "" {
		if event.ChatID == "" || len(event.ChatID) > maxEventID || len(event.MovedTo) > maxEventID {
			return Reply{}, nil
		}
		// Moving twice changes nothing, so it needs no claim and a failure
		// is left for the platform to redeliver.
		return Reply{}, d.facade.MigrateChat(ctx, platform.Name(), event.ChatID, event.MovedTo)
	}
	identity := domain.ChatIdentity{Platform: platform.Name(), ExternalID: event.UserID, DisplayName: event.UserName}
	if !event.Private {
		// Before anything can drop the event, over-long or incomplete ones
		// included: a code others have seen must stop working.
		exposed, err := d.facade.RevokeExposedCodes(ctx, identity, event.Text)
		if err != nil {
			return Reply{}, err
		}
		if exposed {
			return Reply{Text: translate(language(event.Locale, LangZH), "code_exposed")}, nil
		}
	}
	if event.ID == "" || event.ChatID == "" || event.UserID == "" || len(event.ID) > maxEventID || len(event.ChatID) > maxEventID || len(event.UserID) > maxEventID || len(event.Text) > maxEventText {
		return Reply{}, nil
	}
	command, args, lang, ok := d.router.Match(event.Text, event.Locale, event.Private)
	if !ok {
		if event.Private {
			return Reply{Text: translate(lang, "help")}, nil
		}
		return Reply{}, nil
	}
	invocation := &Invocation{Event: event, Platform: platform, Settings: settings, Command: command, Args: args, Lang: lang,
		Identity: identity}
	reply, err := d.handle(ctx, invocation)
	if errors.Is(err, errUnclaimed) {
		return Reply{}, err
	}
	if err != nil {
		return errorReply(invocation, err), nil
	}
	return reply, nil
}
