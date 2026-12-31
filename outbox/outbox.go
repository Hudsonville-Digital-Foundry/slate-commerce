// Package outbox announces changes to the rest of Slate and to other systems.
// An event is saved in the same transaction as the change it describes, then
// delivered to each subscriber at least once, with retries.
package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
)

const (
	ProductCreated   = "product.created"
	ProductUpdated   = "product.updated"
	ProductDeleted   = "product.deleted"
	InventoryChanged = "inventory.changed"
	OrderPlaced      = "order.placed"
	OrderPaid        = "order.paid"
	OrderCanceled    = "order.canceled"
	OrderFulfilled   = "order.fulfilled"
	OrderRefunded    = "order.refunded"
	RepairReceived   = "repair.received"
	RepairEstimated  = "repair.estimated"
	RepairReady      = "repair.ready"

	CollectionCreated = "collection.created"
	CollectionUpdated = "collection.updated"
	CollectionDeleted = "collection.deleted"

	ArticlePublished   = "article.published"
	ArticleUnpublished = "article.unpublished"
)

// Only Slate itself follows these.
const (
	// OrderOwed is for an order that the customer pays later.
	OrderOwed = "order.owed"
	// OrderWaived is for one that was canceled before they paid.
	OrderWaived = "order.waived"

	ApplicationReceived = "company_application.received"
	ApplicationDecided  = "company_application.decided"

	// RepairAnswered is a customer's answer to an estimate.
	RepairAnswered = "repair.answered"
	StockLow       = "inventory.low"

	// SubscriptionNotice emails a customer about their subscription.
	SubscriptionNotice = "subscription.notice"

	// These tell staff that a connection stopped syncing, and that it works again.
	SyncStopped = "sync.stopped"
	SyncResumed = "sync.resumed"

	// BackupFailed tells staff that a backup wasn't made or copied.
	BackupFailed = "backup.failed"

	// ReportDue emails a report to one person.
	ReportDue = "report.due"

	StaffInvited       = "staff.invited"
	StaffPasswordAsked = "staff.password_asked"

	// These email someone who has tickets.
	BookingConfirmed = "booking.confirmed"
	BookingMoved     = "booking.moved"
	BookingCanceled  = "booking.canceled"
)

// Topics lists every event that other systems can follow.
var Topics = []string{
	ProductCreated, ProductUpdated, ProductDeleted, InventoryChanged,
	OrderPlaced, OrderPaid, OrderCanceled, OrderFulfilled, OrderRefunded,
	RepairReceived, RepairEstimated, RepairReady,
	CollectionCreated, CollectionUpdated, CollectionDeleted,
	ArticlePublished, ArticleUnpublished,
}

// Backoff is how long to wait after each failed attempt. A delivery that
// fails after the last wait needs a person.
var Backoff = []time.Duration{
	10 * time.Second, time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 8 * time.Hour, 24 * time.Hour,
}

const (
	batch = 20
	// A delivery that is still running after its lease may be started again...
	lease = 5 * time.Minute
)

type Event struct {
	ID         int64           `json:"id"`
	Topic      string          `json:"topic"`
	OccurredAt time.Time       `json:"occurred_at"`
	Data       json.RawMessage `json:"data"`
}

// Subscriber handles events. Handle may run more than once for the same
// event, so it must be safe to repeat; Event.ID stays the same.
type Subscriber struct {
	Name   string
	Topics []string
	// Active reports whether to deliver new events. Nil means always.
	Active func(ctx context.Context) (bool, error)
	Handle func(ctx context.Context, event Event) error
}

// Source finds subscribers that are stored in the database.
type Source struct {
	Prefix    string
	Listening func(ctx context.Context, topic string) (names []string, err error)
	Handle    func(ctx context.Context, name string, event Event) error
}

type Registry struct {
	subscribers []Subscriber
	sources     []Source
}

func (r *Registry) Subscribe(s Subscriber) { r.subscribers = append(r.subscribers, s) }
func (r *Registry) AddSource(s Source)     { r.sources = append(r.sources, s) }

// Publish saves an event for everyone who subscribes to its topic. Call it in
// the transaction that makes the change.
func Publish(ctx context.Context, topic string, data any) error {
	names, err := laravel.ServicesOf[*Registry](ctx).listening(ctx, topic)
	if err != nil || len(names) == 0 {
		return err
	}

	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		event := models.OutboxEvent{Topic: topic, Payload: db.NewJSON(json.RawMessage(payload)), CreatedAt: now}

		if err := model.Create(ctx, &event); err != nil {
			return err
		}

		deliveries := make([]models.OutboxDelivery, len(names))
		for i, name := range names {
			deliveries[i] = models.OutboxDelivery{
				OutboxEventID: event.ID,
				Subscriber:    name,
				Status:        "pending",
				NextAttemptAt: now,
			}
		}

		return model.InsertMany(ctx, deliveries)
	})
}

func (r *Registry) listening(ctx context.Context, topic string) ([]string, error) {
	var names []string

	for _, s := range r.subscribers {
		if !slices.Contains(s.Topics, topic) {
			continue
		}

		active := true
		if s.Active != nil {
			var err error
			if active, err = s.Active(ctx); err != nil {
				return nil, err
			}
		}

		if active {
			names = append(names, s.Name)
		}
	}

	for _, source := range r.sources {
		found, err := source.Listening(ctx, topic)
		if err != nil {
			return nil, err
		}

		for _, name := range found {
			names = append(names, source.Prefix+name)
		}
	}

	return names, nil
}

// DeliverDue makes every delivery that is due and returns how many it tried.
// Several processes may run it at once.
func DeliverDue(ctx context.Context) (int, error) {
	tried := 0

	for {
		deliveries, err := claim(ctx)
		if err != nil || len(deliveries) == 0 {
			return tried, err
		}

		for _, delivery := range deliveries {
			if err := ctx.Err(); err != nil {
				return tried, err
			}

			if err := deliver(ctx, delivery); err != nil {
				return tried, err
			}

			tried++
		}
	}
}

func claim(ctx context.Context) ([]models.OutboxDelivery, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) ([]models.OutboxDelivery, error) {
		now := date.Now(ctx)

		due, err := model.Query[models.OutboxDelivery]().
			WhereEq("status", "pending").
			WhereLe("next_attempt_at", now).
			OrderBy("next_attempt_at").OrderBy("id").
			Limit(batch).LockForUpdate().SkipLocked().
			Get(ctx)
		if err != nil || len(due) == 0 {
			return nil, err
		}

		_, err = model.Query[models.OutboxDelivery]().
			WhereIn("id", model.Keys(due)).
			Update(ctx, db.Values{"next_attempt_at": now.Add(lease)})
		if err != nil {
			return nil, err
		}

		return due, model.LoadMany(ctx, due, "outbox_event")
	})
}

func deliver(ctx context.Context, delivery models.OutboxDelivery) error {
	err := laravel.ServicesOf[*Registry](ctx).handle(ctx, delivery.Subscriber, Event{
		ID:         delivery.OutboxEvent.ID,
		Topic:      delivery.OutboxEvent.Topic,
		OccurredAt: delivery.OutboxEvent.CreatedAt,
		Data:       delivery.OutboxEvent.Payload.V,
	})

	values := db.Values{"attempts": delivery.Attempts + 1}

	switch {
	case err == nil:
		values["status"], values["last_error"] = "delivered", ""
	case ctx.Err() != nil:
		return ctx.Err()
	case delivery.Attempts >= len(Backoff):
		values["status"], values["last_error"] = "failed", err.Error()
	default:
		values["last_error"] = err.Error()
		values["next_attempt_at"] = date.Now(ctx).Add(Backoff[delivery.Attempts])
	}

	return model.Update(ctx, &delivery, values)
}

func (r *Registry) handle(ctx context.Context, name string, event Event) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()

	for _, s := range r.subscribers {
		if s.Name == name {
			return s.Handle(ctx, event)
		}
	}

	for _, source := range r.sources {
		if rest, ok := strings.CutPrefix(name, source.Prefix); ok {
			return source.Handle(ctx, rest, event)
		}
	}

	return errors.New("nothing handles this subscriber anymore")
}

// Backlog counts the deliveries that still have to be made.
func Backlog(ctx context.Context) (monitor.Counts, error) {
	return db.SelectOne[monitor.Counts](ctx, `
		select count(*) filter (where status = 'pending') as waiting, 0 as running, count(*) filter (where status = 'failed') as failed,
			min(next_attempt_at) filter (where status = 'pending' and next_attempt_at <= ?) as oldest
		from outbox_deliveries where status <> 'delivered'`, date.Now(ctx))
}

// Prune forgets events that were delivered a while ago.
func Prune(ctx context.Context, before time.Time) error {
	_, err := db.Exec(ctx, `
		delete from outbox_events e
		where e.created_at < ? and not exists (
			select 1 from outbox_deliveries d where d.outbox_event_id = e.id and d.status <> 'delivered'
		)`, before)

	return err
}
