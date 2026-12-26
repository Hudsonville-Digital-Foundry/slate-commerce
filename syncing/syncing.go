// Package syncing keeps products and stock the same in every system that a
// store is connected to, and copies the orders of those systems into Slate.
//
// Slate's own catalog is one of those systems. It leads the others because the
// first rules say so (see Connect), and not because the engine treats it
// differently.
//
// The engine remembers what each connection had when it last looked (a
// record), and what they should all have (a product). A read finds what
// changed since, the rules decide whether the change counts, and whatever a
// connection doesn't have yet is sent to it.
package syncing

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"sync/atomic"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/routing"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/pause"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// SlateConnector is the module that connects Slate's own catalog.
const SlateConnector = "slate"

const (
	// lanes is how many connections can sync at the same time in one server.
	lanes = 4
	// Systems list changes late and their clocks differ, so each read looks
	// back a little...
	overlap = 5 * time.Minute
	// Everything is read again now and then, to find what was deleted and what
	// a system forgot to mention.
	fullEvery = 6 * time.Hour
	// sendFor limits how long sending can keep a connection from reading.
	sendFor = time.Minute
	// A read of everything pauses this often for what can't wait, and sends
	// for no longer than that, so that it still gets there.
	interludeEvery = 15 * time.Second
	// ordersFor limits how long copying orders can do that.
	ordersFor = 30 * time.Second
	lease     = 2 * time.Minute
)

// backoff is how long to wait after a connection or a product failed.
var backoff = []time.Duration{
	30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour,
}

func retryAt(ctx context.Context, attempts int) time.Time {
	return date.Now(ctx).Add(backoff[min(attempts, len(backoff)-1)])
}

type Package struct{}

func (Package) Register(app *laravel.Registrar) error {
	for lane := range lanes {
		app.Ticks(pause.Quiet(laravel.Tick{
			Name:   "sync-" + strconv.Itoa(lane+1),
			Every:  3 * time.Second,
			Jitter: time.Second,
			When:   func(host laravel.Host) bool { return host.IsServer() },
			Run:    Work,
		})...)
	}

	app.Ticks(pause.Quiet(laravel.Tick{
		Name:   "sync-comparison",
		Every:  time.Minute,
		Jitter: 5 * time.Second,
		When:   func(host laravel.Host) bool { return host.IsServer() },
		Run:    Compare,
	})...)

	app.Ticks(pause.Quiet(laravel.Tick{
		Name:   "sync-outages",
		Every:  time.Minute,
		Jitter: 5 * time.Second,
		When:   func(host laravel.Host) bool { return host.IsServer() },
		Run:    WatchOutages,
	})...)

	laravel.Builder[outbox.Registry](app).Subscribe(outbox.Subscriber{
		Name:   "sync",
		Topics: []string{outbox.ProductCreated, outbox.ProductUpdated, outbox.ProductDeleted, outbox.InventoryChanged},
		Active: func(ctx context.Context) (bool, error) {
			return model.Query[models.SyncConnection]().WhereEq("connector", SlateConnector).WhereEq("enabled", true).Exists(ctx)
		},
		Handle: func(ctx context.Context, event outbox.Event) error {
			values := db.Values{"due_at": date.Now(ctx)}
			if event.Topic == outbox.ProductDeleted {
				values = afresh(values)
			}

			_, err := model.Query[models.SyncConnection]().WhereEq("connector", SlateConnector).Update(ctx, values)

			return err
		},
	})

	app.API(func(route *routing.Router, _ *config.Config) {
		route.Post("/sync/{connection}/notifications", notified)
	})

	return nil
}

// Work syncs every connection that has something to do and isn't being synced
// already.
func Work(ctx context.Context) error {
	if _, err := exclusively(ctx, "rules", reseed); err != nil {
		return err
	}

	connections, err := model.Query[models.SyncConnection]().WhereEq("enabled", true).OrderBy("due_at").OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	for _, c := range connections {
		needed, err := hasWork(ctx, c)
		if err != nil {
			return err
		}
		if !needed {
			continue
		}

		if _, err := Exclusively(ctx, c.ID, func(ctx context.Context) error { return syncNow(ctx, c.ID) }); err != nil {
			return err
		}
	}

	return nil
}

func hasWork(ctx context.Context, c models.SyncConnection) (bool, error) {
	if !c.DueAt.After(date.Now(ctx)) {
		return true, nil
	}

	if c.Failures > 0 {
		return false, nil
	}

	if c.OrdersBehind || !maySend(c) {
		return c.OrdersBehind, nil
	}

	levels, err := waitingLevels(ctx, c, 1)
	if err != nil || len(levels) > 0 {
		return len(levels) > 0, err
	}

	listings, err := waitingListings(ctx, c, 1)
	if err != nil || len(listings) > 0 || c.Held {
		return len(listings) > 0, err
	}

	products, err := waitingProducts(ctx, c, 1)
	if err != nil || len(products) > 0 {
		return len(products) > 0, err
	}

	additions, err := waitingAdditions(ctx, c, 1)

	return len(additions) > 0, err
}

// Backlog counts the connections that are due, being synced or not working.
func Backlog(ctx context.Context) (monitor.Counts, error) {
	now := date.Now(ctx)

	return db.SelectOne[monitor.Counts](ctx, `
		select count(*) filter (where not running and failures = 0 and due_at <= ?) as waiting, count(*) filter (where running) as running,
			count(*) filter (where failures > 0) as failed,
			min(due_at) filter (where not running and failures = 0 and due_at <= ?) as oldest
		from (
			select c.due_at, c.failures, exists (select 1 from sync_jobs j where j.sync_connection_id = c.id and j.status = ?) as running
			from sync_connections c where c.enabled
		) connections`, now, now, models.SyncRunning)
}

// Exclusively runs work while nothing else uses the connection, and reports
// whether it could.
func Exclusively(ctx context.Context, connectionID int64, work func(ctx context.Context) error) (bool, error) {
	return exclusively(ctx, strconv.FormatInt(connectionID, 10), work)
}

func exclusively(ctx context.Context, name string, work func(ctx context.Context) error) (bool, error) {
	lock := cache.Lock("sync:"+name, lease)

	acquired, err := lock.Acquire(ctx)
	if err != nil || !acquired {
		return false, err
	}

	working, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	var lost atomic.Bool

	go func() {
		defer close(done)

		ticker := time.NewTicker(lease / 4)
		defer ticker.Stop()

		for {
			select {
			case <-working.Done():
				return
			case <-ticker.C:
				if kept, err := lock.Refresh(db.Outside(working)); working.Err() == nil && (err != nil || !kept) {
					lost.Store(true)
					cancel()

					return
				}
			}
		}
	}()

	err = work(working)

	cancel()
	<-done

	if lost.Load() {
		return true, errors.New("syncing: another process took over the lock on " + name)
	}

	_, releaseErr := lock.Release(context.WithoutCancel(ctx))

	return true, errors.Join(err, releaseErr)
}

// engine is what deciding about changes takes: the rules, and what each
// connection can do.
type engine struct {
	rules       map[connector.Field]models.SyncRule
	directions  map[connector.Field]map[int64]string
	connections map[int64]models.SyncConnection
	traits      map[int64]connector.Traits
	jobID       *int64
}

func load(ctx context.Context) (*engine, error) {
	e := &engine{
		rules:       map[connector.Field]models.SyncRule{},
		connections: map[int64]models.SyncConnection{},
		traits:      map[int64]connector.Traits{},
	}

	rules, err := model.Query[models.SyncRule]().Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, rule := range rules {
		e.rules[rule.Field] = rule
	}

	if e.directions, err = loadDirections(ctx); err != nil {
		return nil, err
	}

	connections, err := model.Query[models.SyncConnection]().Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range connections {
		e.connections[c.ID] = c

		if _, found, ok := module.From(ctx).Connector(c.Connector); ok {
			e.traits[c.ID] = found.Traits()
		}
	}

	return e, nil
}

func (e *engine) mode(f connector.Field) string {
	if rule, ok := e.rules[f]; ok {
		return rule.Mode
	}

	return models.SyncOff
}

func (e *engine) isSource(f connector.Field, connectionID int64) bool {
	rule := e.rules[f]

	return rule.SyncConnectionID != nil && *rule.SyncConnectionID == connectionID
}

// Open prepares a client for a connection.
func Open(ctx context.Context, c models.SyncConnection) (connector.Client, error) {
	return open(ctx, c, func(ctx context.Context, renew func(ctx context.Context, secrets map[string]string) error) error {
		return changeSecrets(ctx, c.ID, renew)
	})
}

func open(ctx context.Context, c models.SyncConnection, keep func(ctx context.Context, renew func(ctx context.Context, secrets map[string]string) error) error) (connector.Client, error) {
	_, found, ok := module.From(ctx).Connector(c.Connector)
	if !ok {
		return nil, fmt.Errorf("the module %q isn't installed", c.Connector)
	}

	return found.Open(&connector.Account{
		ID: c.ID, Settings: c.Settings.Value, Currency: store.From(ctx).Currency, Secrets: c.Secrets.Value, Public: store.From(ctx).Production,
		Store: keep,
	}), nil
}

func changeSecrets(ctx context.Context, connectionID int64, change func(ctx context.Context, secrets map[string]string) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		c, err := model.Query[models.SyncConnection]().LockForUpdate().Find(ctx, connectionID)
		if err != nil {
			return err
		}

		// Update only saves what differs from the record, so that one has to
		// stay as it was...
		secrets := map[string]string{}
		maps.Copy(secrets, c.Secrets.Value)

		if err := change(ctx, secrets); err != nil {
			return err
		}

		return model.Update(ctx, &c, db.Values{"secrets": crypt.NewEncrypted(secrets)})
	})
}

// changing runs a change to what the connections should agree on. Only one
// runs at a time, because two connections may bring the same product at the
// same moment.
func changing(ctx context.Context, jobID *int64, change func(ctx context.Context, e *engine) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "select pg_advisory_xact_lock(hashtext('slate-sync'))"); err != nil {
			return err
		}

		e, err := load(ctx)
		if err != nil {
			return err
		}

		e.jobID = jobID

		return change(ctx, e)
	})
}

// Prune forgets old history.
func Prune(ctx context.Context) error {
	now := date.Now(ctx)

	if _, err := model.Query[models.SyncChange]().WhereLt("created_at", now.AddDate(0, 0, -90)).Delete(ctx); err != nil {
		return err
	}

	if _, err := db.Table("sync_differences").WhereLt("ended_at", now.AddDate(0, 0, -differencesKept)).Delete(ctx); err != nil {
		return err
	}

	_, err := model.Query[models.SyncJob]().WhereLt("started_at", now.AddDate(0, 0, -30)).Delete(ctx)

	return err
}
