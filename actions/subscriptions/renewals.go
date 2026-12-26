package subscriptions

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	// claim is how long nobody else touches a renewal. After it, a charge whose
	// outcome isn't known is tried again.
	claim = 10 * time.Minute
	day   = 24 * time.Hour
)

// retries is how long to wait after each time that a card is declined. When it
// is declined after the last wait, the subscription pauses.
var retries = []time.Duration{day, 3 * day, 5 * day}

// due leaves the subscriptions that have to place or finish an order now.
func due(q *model.Builder[models.Subscription], now time.Time) *model.Builder[models.Subscription] {
	return q.WhereRaw("coalesce(try_at, next_at) <= ?", now).WhereRaw(`(status = 'active' or exists (
		select 1 from orders o where o.subscription_id = subscriptions.id and o.status = 'pending'))`)
}

// RenewDue places the orders whose time has come.
func RenewDue(ctx context.Context) error {
	ids, err := due(model.Query[models.Subscription](), date.Now(ctx)).OrderByRaw("coalesce(try_at, next_at)").Limit(100).Pluck[int64](ctx, "id")

	failures := []error{err}
	for _, id := range ids {
		if err := renew(ctx, id); err != nil {
			failures = append(failures, fmt.Errorf("subscription %d: %w", id, err))
		}
	}

	return errors.Join(failures...)
}

func renew(ctx context.Context, id int64) error {
	var order *models.Order
	var owed *models.Payment

	// Two versions of Slate can be running, so whoever claims it goes first...
	s, err := db.TransactionValue(ctx, func(ctx context.Context) (models.Subscription, error) {
		s, err := due(model.Query[models.Subscription](), date.Now(ctx)).LockForUpdate().Find(ctx, id)
		if err != nil {
			return s, err
		}

		if order, owed, err = checkout.PendingRenewal(ctx, id); err != nil {
			return s, err
		}

		return s, model.Update(ctx, &s, db.Values{"try_at": date.Now(ctx).Add(claim)})
	})
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	if ctx, err = store.On(ctx, s.StoreID); err != nil {
		return err
	}

	repeated := order != nil
	if !repeated {
		if order, owed, err = place(ctx, s); err != nil || order == nil {
			return err
		}
	}

	// There was nothing to pay...
	if owed == nil {
		return nil
	}

	err = checkout.ChargeRenewal(ctx, *order, *owed, repeated, func(ctx context.Context, order models.Order, refused error) error {
		s, err := lock(ctx, id)
		if err != nil {
			return err
		}

		if refused != nil {
			return refuse(ctx, s, order, refused, owed.Card)
		}

		return advance(ctx, s, order)
	})

	switch {
	case errors.Is(err, payment.ErrDeclined):
		return nil
	case errors.Is(err, payment.ErrRefused) || err == nil:
		return err
	}

	return errors.Join(err, model.Update(ctx, &s, db.Values{
		"trouble": models.TroubleOther,
		"problem": "The payment service hasn't said whether order " + order.Number + " was paid. Slate asks again every ten minutes.",
	}))
}

// place puts in the next order. It returns nil when that can't be done now.
func place(ctx context.Context, s models.Subscription) (*models.Order, *models.Payment, error) {
	providers, err := checkout.Providers(ctx, true)
	if err != nil {
		return nil, nil, err
	}

	if !slices.ContainsFunc(providers, func(o module.PaymentOption) bool { return o.ID == s.Provider }) {
		return nil, nil, postpone(ctx, s, models.TroubleOther, "The module that keeps this customer's card is switched off, so Slate can't charge it.", day)
	}

	var order models.Order
	var owed *models.Payment

	err = db.Transaction(ctx, func(ctx context.Context) error {
		// The customer may have changed their mind just now...
		now, err := lock(ctx, s.ID)
		if err != nil || now.Status != models.SubscriptionActive || !now.NextAt.Equal(s.NextAt) {
			return err
		}

		if busy, err := charging(ctx, s.ID); err != nil || busy {
			return err
		}

		if order, owed, err = checkout.PlaceRenewal(ctx, now); err != nil || owed != nil {
			return err
		}

		return advance(ctx, now, order)
	})

	if p, ok := errors.AsType[*checkout.Problem](err); ok {
		if p.Field == "tax" {
			return nil, nil, postpone(ctx, s, models.TroubleOther, "The tax for the next order couldn't be worked out.", time.Hour)
		}

		return nil, nil, postpone(ctx, s, models.TroubleGoods, p.Message, day)
	}
	if err != nil || order.ID == 0 {
		return nil, nil, err
	}

	return &order, owed, nil
}

// postpone tries again later. The customer hears once about something that keeps
// their order from coming.
func postpone(ctx context.Context, s models.Subscription, trouble, problem string, wait time.Duration) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		s, err := lock(ctx, s.ID)
		if err != nil || s.Status != models.SubscriptionActive {
			return err
		}

		known := s.Trouble == trouble && s.Problem == problem
		notice := ""
		if trouble == models.TroubleGoods && s.Trouble != trouble {
			notice = Delayed
		}

		err = model.Update(ctx, &s, db.Values{"trouble": trouble, "problem": problem, "try_at": date.Now(ctx).Add(wait)})
		if err != nil || known {
			return err
		}

		return tell(ctx, s, nil, "The next order has to wait. "+problem, notice)
	})
}

// advance goes on to the next date. Dates that went by while Slate was off, or
// while a card didn't work, don't come back.
func advance(ctx context.Context, s models.Subscription, order models.Order) error {
	later := s.NextAt
	if now := date.Now(ctx); now.After(later) {
		later = now
	}

	if err := model.Update(ctx, &s, cleared(db.Values{"next_at": s.Interval().Next(s.AnchorAt, later)})); err != nil {
		return err
	}

	return tell(ctx, s, nil, "Order "+order.Number+" was placed and paid.", "")
}

func refuse(ctx context.Context, s models.Subscription, order models.Order, refused error, card string) error {
	if s.Status != models.SubscriptionActive {
		return model.Update(ctx, &s, db.Values{"try_at": nil})
	}

	now := date.Now(ctx)

	// It isn't up to the customer when the store's account has a problem...
	if !errors.Is(refused, payment.ErrDeclined) {
		problem := "The payment service refused to charge the card: " + refused.Error()
		if err := model.Update(ctx, &s, db.Values{"trouble": models.TroubleOther, "problem": problem, "try_at": now.Add(day)}); err != nil {
			return err
		}

		return tell(ctx, s, nil, "Order "+order.Number+" was canceled. "+problem, "")
	}

	// They gave another card while this one was being charged...
	if s.Card != card {
		return model.Update(ctx, &s, cleared(db.Values{}))
	}

	values := db.Values{"trouble": models.TroubleCard, "attempts": s.Attempts + 1, "problem": "The customer's card was declined."}
	body, notice := "The card was declined, so order "+order.Number+" was canceled.", Declined

	if s.Attempts < len(retries) {
		values["try_at"] = now.Add(retries[s.Attempts])
	} else {
		values["status"], values["try_at"] = models.SubscriptionPaused, nil
		body, notice = body+" The subscription is paused until the customer gives another card.", Stopped
	}

	if err := model.Update(ctx, &s, values); err != nil {
		return err
	}

	return tell(ctx, s, nil, body, notice)
}

const (
	// Some states want people to hear of a yearly renewal 15 to 45 days ahead.
	yearlyNotice = 20
	// Whoever gets something this often doesn't need an email before every order.
	oftenDays = 14
)

// noticeDays is how many days ahead a customer hears about an order, or 0.
func noticeDays(i models.Interval, usual int) int {
	days := i.Count * map[string]int{"day": 1, "week": 7, "month": 30, "year": 365}[i.Unit]

	switch {
	case days < oftenDays:
		return 0
	case days >= 360:
		return max(usual, yearlyNotice)
	}

	return usual
}

// AnnounceUpcoming emails customers a few days before an order.
func AnnounceUpcoming(ctx context.Context, usual int) error {
	now := date.Now(ctx)

	soon, err := model.Query[models.Subscription]().WhereEq("status", models.SubscriptionActive).WhereEq("trouble", "").
		WhereGt("next_at", now).WhereLe("next_at", now.AddDate(0, 0, max(usual, yearlyNotice))).
		WhereRaw("(noticed_for is null or noticed_for <> next_at)").OrderBy("next_at").Limit(500).Get(ctx)
	if err != nil {
		return err
	}

	for _, s := range soon {
		days := noticeDays(s.Interval(), usual)
		if days == 0 || s.NextAt.After(now.AddDate(0, 0, days)) {
			continue
		}

		err := db.Transaction(ctx, func(ctx context.Context) error {
			told, err := model.Query[models.Subscription]().WhereEq("id", s.ID).WhereEq("next_at", s.NextAt).
				WhereRaw("(noticed_for is null or noticed_for <> next_at)").Update(ctx, db.Values{"noticed_for": s.NextAt})
			if err != nil || told == 0 {
				return err
			}

			return outbox.Publish(ctx, outbox.SubscriptionNotice, Notice{s.ID, Upcoming})
		})
		if err != nil {
			return err
		}
	}

	return nil
}

// Estimate is what the next order comes to, or false while nobody can tell.
func Estimate(ctx context.Context, s models.Subscription) (int64, bool, error) {
	quote, err := checkout.PriceRenewal(ctx, s)

	return quote.Total, err == nil && len(quote.Problems) == 0 && !quote.TaxPending, err
}
