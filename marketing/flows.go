package marketing

import (
	"context"
	"crypto/rand"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
)

const (
	// An email that is this late isn't sent anymore, such as after the server
	// was off or when a step was added for carts from last week.
	latest = 24 * time.Hour
	// Nobody gets the same step again within this time, whatever they do.
	quiet = 7 * 24 * time.Hour

	enrolled = 500
)

// Active reports whether a flow is on.
func Active(ctx context.Context, kind string) (bool, error) {
	return model.Query[models.MarketingFlow]().WhereEq("kind", kind).WhereEq("active", true).Exists(ctx)
}

// SaveFlow switches a flow on or off and says who it writes to.
func SaveFlow(ctx context.Context, flow models.MarketingFlow, active bool, audience string) error {
	values := db.Values{"active": active, "audience": audience}

	if active && !flow.Active {
		settings, err := LoadSettings(ctx)
		if err != nil {
			return err
		}
		if settings.PostalAddress == "" {
			return &Problem{"active", "Add your store's postal address first, under Marketing. Marketing emails have to show it."}
		}

		values["activated_at"] = date.Now(ctx)
	}

	return model.Update(ctx, &flow, values)
}

// Work finds who should get an email now, and sends what is due.
func Work(ctx context.Context) error {
	if err := enrollCarts(ctx); err != nil {
		return err
	}

	return sendDue(ctx)
}

// enrollCarts plans an email for each cart that was left behind long enough
// ago. When several steps are due, only the last one is sent.
func enrollCarts(ctx context.Context) error {
	flow, err := model.Query[models.MarketingFlow]().WhereEq("kind", models.FlowAbandonedCart).WhereEq("active", true).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	now := date.Now(ctx)

	due, err := db.Select[struct {
		CartID int64
		StepID int64
		Email  string
	}](ctx, `
		with newest as (
			select distinct on (email) id, email, accepts_marketing, updated_at
			from carts where email <> '' order by email, updated_at desc, id desc
		)
		select c.id as cart_id, s.id as step_id, c.email
		from newest c
		cross join lateral (
			select id, c.updated_at + make_interval(mins => delay_minutes) as due_at from marketing_flow_steps
			where marketing_flow_id = ? and c.updated_at + make_interval(mins => delay_minutes) <= ?
			order by delay_minutes desc, id desc limit 1
		) s
		where s.due_at > ? and c.updated_at >= ?
			and (? or c.accepts_marketing or exists (select 1 from customers p where p.email = c.email and p.accepts_marketing))
			and exists (select 1 from cart_items i where i.cart_id = c.id)
			and not exists (select 1 from email_suppressions x where x.email = c.email)
			and not exists (select 1 from orders o where o.cart_id = c.id and o.status <> 'canceled')
			and not exists (select 1 from orders o where o.email = c.email and o.paid_at >= c.updated_at)
			and not exists (
				select 1 from marketing_messages m where m.marketing_flow_step_id = s.id
				and (m.cart_id = c.id or m.email = c.email and m.created_at > ?)
			)
		order by s.due_at limit ?`,
		flow.ID, now, now.Add(-latest), flow.ActivatedAt, flow.Audience == models.AudienceEveryone, now.Add(-quiet), enrolled)
	if err != nil {
		return err
	}

	for _, d := range due {
		// Another server may have planned the same email at this moment...
		_, err := db.Exec(ctx, `
			insert into marketing_messages (token, email, marketing_flow_id, marketing_flow_step_id, cart_id, next_attempt_at, created_at, updated_at)
			values (?, ?, ?, ?, ?, ?, ?, ?) on conflict (marketing_flow_step_id, cart_id) do nothing`,
			rand.Text(), d.Email, flow.ID, d.StepID, d.CartID, now, now, now)
		if err != nil {
			return err
		}
	}

	return nil
}

// Backlog counts the emails that still have to be sent.
func Backlog(ctx context.Context) (monitor.Counts, error) {
	return db.SelectOne[monitor.Counts](ctx, `
		select count(*) filter (where status = 'waiting') as waiting, 0 as running,
			count(*) filter (where status = 'failed') as failed,
			min(next_attempt_at) filter (where status = 'waiting' and next_attempt_at <= ?) as oldest
		from marketing_messages where status = 'waiting' or status = 'failed' and updated_at > ?`,
		date.Now(ctx), date.Now(ctx).AddDate(0, 0, -1))
}

// Results is what came of a flow's emails, or of one of its steps.
type Results struct {
	StepID       *int64 `json:"step_id"`
	Sent         int64  `json:"sent"`
	Clicked      int64  `json:"clicked"`
	Unsubscribed int64  `json:"unsubscribed"`
	Orders       int64  `json:"orders"`
	Sales        int64  `json:"sales"`
}

// ResultsOf adds up what was sent since a moment, for each step that still
// exists and together for the ones that don't.
func ResultsOf(ctx context.Context, flowID int64, since time.Time) ([]Results, error) {
	return db.Select[Results](ctx, `
		select m.marketing_flow_step_id as step_id, count(*) as sent, count(m.clicked_at) as clicked, count(m.unsubscribed_at) as unsubscribed,
			count(o.id) as orders, coalesce(sum(o.total - o.refunded_total), 0)::bigint as sales
		from marketing_messages m left join orders o on o.id = m.order_id
		where m.marketing_flow_id = ? and m.status = 'sent' and m.sent_at > ?
		group by m.marketing_flow_step_id`, flowID, since)
}
