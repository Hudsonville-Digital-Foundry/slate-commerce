package syncing

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
)

// Patience is how long a connection may fail before staff hear about it. Most
// hiccups are over after a try or two.
const Patience = 15 * time.Minute

// Outage says that a connection stopped working, or that it works again.
type Outage struct {
	ConnectionID int64     `json:"connection_id"`
	Since        time.Time `json:"since"`
	Until        time.Time `json:"until"`
	Reason       string    `json:"reason"`
	// SignIn says that nothing happens until someone signs in again.
	SignIn bool `json:"sign_in"`
}

func (o Outage) Lasted() time.Duration { return o.Until.Sub(o.Since) }

// WatchOutages tells staff once when a connection stopped working, and once
// when it works again.
func WatchOutages(ctx context.Context) error {
	_, err := exclusively(ctx, "outages", func(ctx context.Context) error {
		connections, err := model.Query[models.SyncConnection]().OrderBy("id").
			WhereRaw("(failures > 0 and enabled) or failing_since is not null").Get(ctx)
		if err != nil {
			return err
		}

		for _, c := range connections {
			if err := watchOutage(ctx, c); err != nil {
				return err
			}
		}

		return nil
	})

	return err
}

func watchOutage(ctx context.Context, c models.SyncConnection) error {
	now := date.Now(ctx)
	over := db.Values{"failing_since": nil, "failure_told_at": nil}

	if !c.Enabled {
		// Whoever paused it knows...
		return change(ctx, c.ID, over)
	}

	if c.FailingSince == nil {
		c.FailingSince = &now
		if err := change(ctx, c.ID, db.Values{"failing_since": now}); err != nil {
			return err
		}
	}

	outage := Outage{ConnectionID: c.ID, Since: *c.FailingSince, Until: now, Reason: c.LastError, SignIn: c.LastError == signInExpired}

	if c.Failures == 0 {
		// Someone may only have asked for another try, or signed in again. Good
		// news waits until everything has arrived...
		told := c.FailureToldAt != nil
		if c.LastError != "" || told && (c.LastReadAt == nil || !c.LastReadAt.After(*c.FailingSince)) {
			return nil
		}

		return tell(ctx, c, outbox.SyncResumed, outage, over, told)
	}

	due := outage.SignIn || outage.Lasted() >= Patience
	if c.FailureToldAt != nil || !due {
		return nil
	}

	return tell(ctx, c, outbox.SyncStopped, outage, db.Values{"failure_told_at": now}, true)
}

func tell(ctx context.Context, c models.SyncConnection, topic string, outage Outage, values db.Values, worthwhile bool) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := change(ctx, c.ID, values); err != nil || !worthwhile {
			return err
		}

		return outbox.Publish(ctx, topic, outage)
	})
}
