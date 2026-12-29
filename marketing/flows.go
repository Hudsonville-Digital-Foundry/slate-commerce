package marketing

import (
	"context"
	"crypto/rand"
	"fmt"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	// An email that is this late isn't sent anymore, such as after the server
	// was off or when a step was added for carts from last week.
	latest = 24 * time.Hour
	// A campaign may take days at a provider that allows few emails a day.
	latestCampaign = 3 * 24 * time.Hour
	// Nobody gets the same step again within this time, whatever they do.
	quiet = 7 * 24 * time.Hour

	enrolled = 500

	maxSteps = 10
	day      = 24 * 60

	// birthdayDays is how long after a birthday an email can still be about it.
	birthdayDays = 30
)

// Active reports whether a flow is on in the store that ctx is about.
func Active(ctx context.Context, kind string) (bool, error) {
	return active(ctx, kind).Exists(ctx)
}

func active(ctx context.Context, kind string) *model.Builder[models.MarketingFlow] {
	return model.Query[models.MarketingFlow]().WhereEq("store_id", store.From(ctx).ID).WhereEq("kind", kind).WhereEq("active", true)
}

// SaveFlow switches a flow on or off and says who it writes to.
func SaveFlow(ctx context.Context, flow models.MarketingFlow, active bool, audience string) error {
	if !ChoosesAudience(flow.Kind) {
		audience = models.AudienceSubscribers
	}

	values := db.Values{"active": active, "audience": audience}

	if active && !flow.Active {
		settings, err := LoadSettings(ctx)
		if err != nil {
			return err
		}
		if settings.PostalAddress == "" {
			return &Problem{"active", "Add your store's postal address first, under Marketing, then Settings. Marketing emails have to show it."}
		}

		values["activated_at"] = date.Now(ctx)
	}

	return model.Update(ctx, &flow, values)
}

// ChoosesAudience reports whether staff can let a flow write to people who
// didn't agree to marketing emails. Those who sign up did, and those who wait
// for a product asked for that one email.
func ChoosesAudience(kind string) bool {
	return kind != models.FlowWelcome && !asked(kind)
}

// SaveStep adds an email to a flow, or changes one.
func SaveStep(ctx context.Context, flow models.MarketingFlow, step models.MarketingFlowStep) error {
	switch shortest, longest := delays(flow.Kind); {
	case asked(flow.Kind):
		step.DelayMinutes = 0
	case step.DelayMinutes < shortest || step.DelayMinutes > longest:
		return &Problem{"delay_minutes", fmt.Sprintf("Choose between %d minutes and %d days.", shortest, longest/day)}
	}

	if step.DiscountCode = checkout.NormalizeCode(step.DiscountCode); step.DiscountCode != "" {
		exists, err := model.Query[models.DiscountCode]().WhereRelationEq("discount", "store_id", flow.StoreID).WhereEq("code", step.DiscountCode).Exists(ctx)
		if err != nil {
			return err
		}
		if !exists {
			return &Problem{"discount_code", "There is no discount with this code. Add it under Discounts first."}
		}
	}

	if step.ID == 0 {
		count, err := model.Query[models.MarketingFlowStep]().WhereEq("marketing_flow_id", flow.ID).Count(ctx)
		switch {
		case err != nil:
			return err
		case asked(flow.Kind) && count > 0:
			return &Problem{"subject", "This sends one email."}
		case count >= maxSteps:
			return &Problem{"subject", "This can send up to 10 emails."}
		}
	}

	step.MarketingFlowID = flow.ID

	return models.Save(ctx, step.ID, &step)
}

// asked reports whether a flow sends the one email that someone asked for.
func asked(kind string) bool { return kind == models.FlowBackInStock || kind == models.FlowNewCopy }

func delays(kind string) (shortest, longest int) {
	if kind == models.FlowAbandonedCart {
		// Carts are kept for 60 days, and nobody wants to hear about one that long...
		return 15, 30 * day
	}

	if kind == models.FlowBirthday {
		return 0, birthdayDays * day
	}

	return 0, 365 * day
}

// Work finds who should get an email now, and sends what is due.
func Work(ctx context.Context) error {
	stores, err := store.All(ctx)
	if err != nil {
		return err
	}

	for _, s := range stores {
		if err := enrollAll(store.With(ctx, s)); err != nil {
			return err
		}
	}

	if err := startCampaigns(ctx); err != nil {
		return err
	}

	if err := sendDue(ctx); err != nil {
		return err
	}

	return finishCampaigns(ctx)
}

// enrollAll plans the emails of one store's flows.
func enrollAll(ctx context.Context) error {
	if err := enrollCarts(ctx); err != nil {
		return err
	}

	for kind, moments := range occasions(store.From(ctx).ID) {
		if err := enroll(ctx, kind, moments); err != nil {
			return err
		}
	}

	if err := enrollAlerts(ctx); err != nil {
		return err
	}

	return enrollCopyAlerts(ctx)
}

// enrollCarts plans an email for each cart that was left behind long enough
// ago. When several steps are due, only the last one is sent.
func enrollCarts(ctx context.Context) error {
	flow, active, err := running(ctx, models.FlowAbandonedCart)
	if err != nil || !active {
		return err
	}

	now, storeID := date.Now(ctx), store.From(ctx).ID

	due, err := db.Select[struct {
		CartID int64
		StepID int64
		Email  string
	}](ctx, `
		with known as (
			select id, email, accepts_marketing, updated_at from carts where store_id = ? and email <> ''
			union all
			select k.id, p.email, k.accepts_marketing, k.updated_at
			from carts k join customers p on p.id = k.customer_id where k.store_id = ? and k.email = '' and p.email <> ''
		), newest as (
			select distinct on (email) id, email, accepts_marketing, updated_at
			from known order by email, updated_at desc, id desc
		)
		select c.id as cart_id, s.id as step_id, c.email
		from newest c
		cross join lateral (
			select id, c.updated_at + make_interval(mins => delay_minutes) as due_at from marketing_flow_steps
			where marketing_flow_id = ? and c.updated_at + make_interval(mins => delay_minutes) <= ?
			order by delay_minutes desc, id desc limit 1
		) s
		where s.due_at > ? and c.updated_at >= ?
			and (? or c.accepts_marketing or exists (select 1 from customers p where p.email = c.email and `+agreed(storeID, "p")+`))
			and exists (select 1 from cart_items i where i.cart_id = c.id)
			and not `+suppressed(storeID, "c.email")+`
			and not exists (select 1 from orders o where o.cart_id = c.id and o.status <> 'canceled')
			and not exists (select 1 from orders o where o.email = c.email and o.store_id = ? and coalesce(o.paid_at, case when o.due_at is not null then o.placed_at end) >= c.updated_at)
			and not exists (
				select 1 from marketing_messages m where m.marketing_flow_step_id = s.id
				and (m.cart_id = c.id or m.email = c.email and m.created_at > ?)
			)
		order by s.due_at limit ?`,
		storeID, storeID, flow.ID, now, now.Add(-latest), flow.ActivatedAt, flow.Audience == models.AudienceEveryone, storeID, now.Add(-quiet), enrolled)
	if err != nil {
		return err
	}

	for _, d := range due {
		// Another server may have planned the same email at this moment...
		_, err := db.Exec(ctx, `
			insert into marketing_messages (store_id, token, email, marketing_flow_id, marketing_flow_step_id, cart_id, next_attempt_at, created_at, updated_at)
			values (?, ?, ?, ?, ?, ?, ?, ?, ?) on conflict (marketing_flow_step_id, cart_id) do nothing`,
			storeID, rand.Text(), d.Email, flow.ID, d.StepID, d.CartID, now, now, now)
		if err != nil {
			return err
		}
	}

	return nil
}

func running(ctx context.Context, kind string) (flow models.MarketingFlow, on bool, err error) {
	flow, err = active(ctx, kind).With("steps").First(ctx)
	if db.IsNotFound(err) {
		return flow, false, nil
	}

	return flow, len(flow.Steps) > 0, err
}

// occasions find what the steps of each flow count from: what it is about,
// who to write to, and when it happened. They take the oldest moment that
// still matters.
func occasions(storeID int64) map[string]string {
	id := strconv.FormatInt(storeID, 10)

	return map[string]string{
		// Someone whom staff subscribed didn't sign up just now...
		models.FlowWelcome: `
		select id as about_id, email, created_at as at from marketing_consents
		where store_id = ` + id + ` and granted and source in ('checkout', 'account', 'signup') and created_at > ?`,
		models.FlowAfterPurchase: `
		select id as about_id, lower(email) as email, paid_at as at from orders
		where store_id = ` + id + ` and source = 'online' and status <> 'canceled' and payment_status <> 'refunded' and email <> '' and paid_at > ?`,
		models.FlowReviewRequest: `
		select o.id as about_id, lower(o.email) as email, max(f.created_at) as at
		from fulfillments f join orders o on o.id = f.order_id
		where f.status <> 'canceled' and o.store_id = ` + id + ` and o.source = 'online' and o.fulfillment_status = 'fulfilled' and o.customer_id is not null
			and o.payment_status in ('paid', 'partially_refunded') and o.email <> '' and f.created_at > ?
		group by o.id`,
		// Orders in person or in another shop count too...
		models.FlowWinBack: `
		select o.id as about_id, c.email, o.paid_at as at from orders o join customers c on c.id = o.customer_id
		where o.store_id = ` + id + ` and o.status <> 'canceled' and c.email <> '' and o.paid_at > ? and not exists (
			select 1 from orders n where n.customer_id = o.customer_id and n.store_id = ` + id + ` and n.status <> 'canceled' and (n.paid_at, n.id) > (o.paid_at, o.id)
		)`,
		// It is about a customer in a year, because each step writes only once about
		// the same thing. Emails go out from nine in the morning on...
		models.FlowBirthday: `
		select c.id * 10000 + extract(year from b.day)::bigint as about_id, lower(c.email) as email, (b.day + interval '9 hours') at time zone z.name as at
		from ` + models.StoreTimeZone(storeID) + ` z
		cross join (select ?::timestamptz as moment) oldest
		cross join lateral generate_series(
			date_trunc('day', oldest.moment at time zone z.name), oldest.moment at time zone z.name + interval '` + strconv.Itoa(birthdayDays+2) + ` days', interval '1 day'
		) b(day)
		join customers c on c.email <> '' and ` + models.OnBirthday,
	}
}

// enroll plans an email for everyone for whom a step of a flow is due. When
// several are, only the last one is sent.
func enroll(ctx context.Context, kind, moments string) error {
	flow, active, err := running(ctx, kind)
	if err != nil || !active {
		return err
	}

	longest := 0
	for _, step := range flow.Steps {
		longest = max(longest, step.DelayMinutes)
	}

	now, storeID := date.Now(ctx), store.From(ctx).ID

	// Nobody is welcomed twice...
	repeated := now.Add(-quiet)
	if kind == models.FlowWelcome {
		repeated = time.Time{}
	}

	// Customers whose last order was before a win-back flow was switched on count
	// too, but only from the day that they have been away for long enough...
	since := "h.at"
	if kind == models.FlowWinBack {
		since = "s.due_at"
	}

	_, err = db.Exec(ctx, `
		insert into marketing_messages (store_id, token, email, marketing_flow_id, marketing_flow_step_id, about_id, status, next_attempt_at, created_at, updated_at)
		select ?, replace(gen_random_uuid()::text, '-', ''), h.email, ?, s.id, h.about_id, ?, ?, ?, ?
		from (`+moments+`) h
		cross join lateral (
			select id, h.at + make_interval(mins => delay_minutes) as due_at from marketing_flow_steps
			where marketing_flow_id = ? and h.at + make_interval(mins => delay_minutes) <= ?
			order by delay_minutes desc, id desc limit 1
		) s
		where s.due_at > ? and `+since+` >= ?
			and (? or exists (select 1 from customers p where p.email = h.email and `+agreed(storeID, "p")+`))
			and not `+suppressed(storeID, "h.email")+`
			and not exists (
				select 1 from marketing_messages m where m.marketing_flow_step_id = s.id
				and (m.about_id = h.about_id or m.email = h.email and m.created_at > ?)
			)
		order by s.due_at limit ?
		on conflict (marketing_flow_step_id, about_id) do nothing`,
		storeID, flow.ID, models.MessagePlanned, now, now, now,
		now.Add(-latest-time.Duration(longest)*time.Minute),
		flow.ID, now, now.Add(-latest), flow.ActivatedAt, flow.Audience == models.AudienceEveryone, repeated, enrolled)

	return err
}
