package chatbot

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"subflow/internal/application"
	"subflow/internal/auditflood"
	"subflow/internal/domain"
)

// step handles an invocation; a link wraps a step with one responsibility and
// either passes the invocation on or answers itself.
type (
	step func(context.Context, *Invocation) (Reply, error)
	link func(next step) step
)

// chain applies links so the first one listed runs first.
func chain(last step, links ...link) step {
	for i := len(links) - 1; i >= 0; i-- {
		last = links[i](last)
	}
	return last
}

func execute(ctx context.Context, invocation *Invocation) (Reply, error) {
	return invocation.Command.Execute(ctx, invocation)
}

var errUnclaimed = errors.New("chat event could not be recorded")

// deduplicate runs a platform event at most once, across restarts.
func deduplicate(facade Facade) link {
	return func(next step) step {
		return func(ctx context.Context, i *Invocation) (Reply, error) {
			fresh, err := facade.ClaimEvent(ctx, i.Identity.Platform, i.Event.ID)
			if err != nil {
				return Reply{}, errors.Join(errUnclaimed, err)
			}
			if !fresh {
				return Reply{}, nil
			}
			return next(ctx, i)
		}
	}
}

// limitRate caps each identity's commands. The first one over the limit is
// answered and audited; the rest of the window is dropped.
func limitRate(facade Facade, limiter *auditflood.Limiter, now func() time.Time) link {
	return func(next step) step {
		return func(ctx context.Context, i *Invocation) (Reply, error) {
			switch limiter.Admit(i.Identity.Platform+"|"+i.Identity.ExternalID, now()) {
			case auditflood.Write:
				return next(ctx, i)
			case auditflood.Mark:
				details := auditDetails(facade, i)
				details["reason"] = "rate_limited"
				if err := facade.Audit(ctx, "", "", application.AuditChatRejected, "failure", details); err != nil {
					slog.ErrorContext(ctx, "chat rate limit audit failed", "error", err)
				}
				return i.say("rate_limited"), nil
			}
			return Reply{}, nil
		}
	}
}

// auditDetails never holds the message text.
func auditDetails(facade Facade, i *Invocation) map[string]any {
	return map[string]any{
		"command":  i.Command.Name(),
		"platform": i.Identity.Platform,
		"identity": facade.Reference(i.Identity.Platform, i.Identity.ExternalID),
		"chat":     facade.Reference(i.Identity.Platform, i.Event.ChatID),
	}
}

// audited is the decorator recording every command's outcome.
func audited(facade Facade) link {
	return func(next step) step {
		return func(ctx context.Context, i *Invocation) (Reply, error) {
			reply, err := next(ctx, i)
			actorID, groupID := i.auditIdentity()
			details := auditDetails(facade, i)
			if err != nil {
				details["reason"] = application.FailureReason(err)
				if auditErr := facade.Audit(ctx, actorID, groupID, application.AuditChatRejected, "failure", details); auditErr != nil {
					slog.ErrorContext(ctx, "chat failure audit could not be written", "command", i.Command.Name(), "error", auditErr)
				}
				return reply, err
			}
			if auditErr := facade.Audit(ctx, actorID, groupID, application.AuditChatExecuted, "success", details); auditErr != nil {
				slog.ErrorContext(ctx, "chat command audit could not be written", "command", i.Command.Name(), "error", auditErr)
				// A write is already committed with its own audit row, so it
				// is still reported; a read is withheld.
				if !i.Command.Requires().Writes {
					return Reply{}, errors.Join(domain.ErrAuditUnavailable, auditErr)
				}
			}
			return reply, nil
		}
	}
}

// identify resolves the account, the binding and, for commands that act in a
// group, the actor.
func identify(facade Facade) link {
	return func(next step) step {
		return func(ctx context.Context, i *Invocation) (Reply, error) {
			if err := facade.AutoLink(ctx, i.Identity, i.Platform.Capabilities().OAuthProvider); err != nil {
				slog.WarnContext(ctx, "chat identity could not be linked automatically", "platform", i.Identity.Platform, "error", err)
			}
			var err error
			if i.Account, err = facade.Account(ctx, i.Identity); err != nil {
				return Reply{}, err
			}
			if i.Binding, err = facade.Binding(ctx, i.Identity.Platform, i.Event.ChatID); err != nil {
				return Reply{}, err
			}
			if i.Binding != nil && i.Command.Requires().Binding {
				if i.Actor, err = facade.Actor(ctx, i.Identity, i.Event.ChatID, i.Binding.GroupID); err != nil {
					return Reply{}, err
				}
				if err := facade.Seen(ctx, i.Actor); err != nil {
					return Reply{}, err
				}
			}
			return next(ctx, i)
		}
	}
}

// authorize stops commands whose preconditions are not met. The application
// layer enforces the permissions again.
func authorize() link {
	return func(next step) step {
		return func(ctx context.Context, i *Invocation) (Reply, error) {
			required := i.Command.Requires()
			if required.Binding && i.Binding == nil {
				return Reply{}, application.ChatReasonError("not_bound", domain.ErrNotFound)
			}
			if required.Account && i.Account == "" {
				return Reply{}, application.ChatReasonError("account_required", domain.ErrForbidden)
			}
			return next(ctx, i)
		}
	}
}
