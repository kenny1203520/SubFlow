package chatbot

import (
	"context"
	"log/slog"
	"time"

	"subflow/internal/application"
	"subflow/internal/domain"
)

// pushDelay lets the command that created a record finish remembering which
// chat it came from, so that chat is not told twice.
const pushDelay = 2 * time.Second

var recordKinds = map[string]string{"expenses": domain.ChatRecordExpense, "settlements": domain.ChatRecordSettlement}

// Observer announces new records in the chats that opted in. It reads a
// buffered subscription, so publishers never wait for a platform.
type Observer struct {
	Facade  Facade
	Factory Factory
	Delay   time.Duration
}

func NewObserver(facade Facade, factory Factory) *Observer {
	return &Observer{Facade: facade, Factory: factory, Delay: pushDelay}
}

// Run consumes events until the channel closes or ctx ends.
func (o *Observer) Run(ctx context.Context, events <-chan domain.Event) {
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-events:
			if !ok {
				return
			}
			kind := recordKinds[event.Resource]
			if event.Type != "created" || kind == "" || event.GroupID == "" {
				continue
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Until(event.OccurredAt.Add(o.Delay))):
			}
			o.Announce(ctx, kind, event.ResourceID, event.GroupID)
		}
	}
}

// Announce pushes one new record. Failures are logged and dropped.
func (o *Observer) Announce(ctx context.Context, kind, recordID, groupID string) {
	notices, err := o.Facade.Notices(ctx, kind, recordID, groupID)
	if err != nil {
		slog.WarnContext(ctx, "chat notice could not be prepared", "group_id", groupID, "error", err)
		return
	}
	for _, notice := range notices {
		platform, _, err := o.Factory.Platform(ctx, notice.Platform)
		if err != nil {
			continue
		}
		pusher, ok := platform.(Pusher)
		if !ok {
			continue
		}
		if err := pusher.Push(ctx, notice.ChatID, Reply{Text: noticeText(notice)}); err != nil {
			slog.WarnContext(ctx, "chat notice could not be pushed", "platform", notice.Platform)
		}
	}
}

func noticeText(n application.ChatNotice) string {
	amount := application.FormatAmount(n.AmountMinor, n.Currency)
	if n.Kind == domain.ChatRecordSettlement {
		return translate(LangZH, "notice_settlement", n.Actor, n.Counterparty, amount, n.Currency)
	}
	return translate(LangZH, "notice_expense", n.Title, amount, n.Currency, n.Actor)
}
