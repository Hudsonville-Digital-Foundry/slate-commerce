// Package social posts on the store's social media accounts, right away or at
// a time that staff chose.
package social

import (
	"context"
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/network"
)

// Problem is something that staff have to correct.
type Problem struct{ Field, Message string }

func (p *Problem) Error() string { return p.Message }

// Work posts what is due, and keeps accounts signed in.
func Work(ctx context.Context) error {
	return errors.Join(postDue(ctx), checkAccounts(ctx))
}

// Backlog counts what is due for the system monitor. Posts that wait for the
// time that staff chose aren't behind.
func Backlog(ctx context.Context) (monitor.Counts, error) {
	now := date.Now(ctx)

	return db.SelectOne[monitor.Counts](ctx, `
		select count(*) filter (where status = 'waiting') as waiting, 0 as running,
			count(*) filter (where status = 'failed') as failed,
			min(due_at) filter (where status = 'waiting') as oldest
		from social_deliveries where status = 'waiting' and due_at <= ? or status = 'failed' and updated_at > ?`,
		now, now.AddDate(0, 0, -1))
}

// explain says what went wrong in words for staff.
func explain(err error) string {
	if refused, ok := errors.AsType[*network.Refused](err); ok {
		return refused.Message
	}

	if errors.Is(err, network.ErrSignIn) {
		return "The network didn't accept the sign-in."
	}

	return err.Error()
}
