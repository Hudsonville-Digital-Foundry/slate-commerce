// Package subscriptions holds the page where customers look after what they get
// again and again. It works for whoever has its address, also while the module
// is switched off, so that they can always cancel.
package subscriptions

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/subscriptions"
	pages "github.com/hudsonville-digital-foundry/slate-commerce/handlers/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/forms"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/regions"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func find(r *web.Request) (models.Subscription, error) {
	return model.Query[models.Subscription]().WhereEq("store_id", store.From(r).ID).FromRouteBy(r, "subscription", "token")
}

func Show(r *web.Request) *web.Response {
	s, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	// They may come back from giving another card...
	if s.CardSession != "" && s.Status != models.SubscriptionCanceled {
		if err := subscriptions.FinishCard(r, s); err != nil {
			r.Report(err)
		}
		if s, err = find(r); err != nil {
			return web.Fail(err)
		}
	}

	if err := model.Load(r, &s, "items.variant.product"); err != nil {
		return web.Fail(err)
	}

	charging, _, err := checkout.PendingRenewal(r, s.ID)
	if err != nil {
		return web.Fail(err)
	}

	var total *int64
	if s.Status != models.SubscriptionCanceled {
		amount, known, err := subscriptions.Estimate(r, s)
		if err != nil {
			return web.Fail(err)
		}
		if known {
			total = &amount
		}
	}

	countries, err := pages.Countries(r)
	if err != nil {
		return web.Fail(err)
	}

	shop := store.From(r)

	return inertia.Render("Subscriptions/Show", inertia.Props{
		"token": s.Token, "subscription": describe(s), "total": total, "charging": charging != nil,
		"countries": countries, "regions": regions.ByCountry,
		"store": map[string]string{"name": shop.Name, "url": shop.SiteURL},
	}).WithHeader("Cache-Control", "private, no-store").
		WithHeader("X-Robots-Tag", "noindex").
		WithHeader("Referrer-Policy", "no-referrer")
}

// describe leaves out what only staff should see.
func describe(s models.Subscription) map[string]any {
	trouble, problem := s.Trouble, s.Problem
	if trouble == models.TroubleOther {
		trouble, problem = "", ""
	}

	return map[string]any{
		"status": s.Status, "every": s.Interval().String(), "email": s.Email, "currency": s.Currency, "address": s.Address.V,
		"card_label": s.CardLabel, "next_at": s.NextAt, "try_at": s.TryAt, "trouble": trouble, "problem": problem,
		"subtotal": s.Subtotal(), "taxes_included": s.TaxesIncluded, "items": subscriptions.Lines(s),
	}
}

func change(r *web.Request, message string, act func(ctx context.Context, id int64, userID *int64) error) *web.Response {
	s, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, act(r, s.ID, nil), message)
}

func StoreSkip(r *web.Request) *web.Response {
	return change(r, "We'll skip that order.", subscriptions.Skip)
}

func StorePause(r *web.Request) *web.Response {
	return change(r, "Your subscription is paused.", subscriptions.Pause)
}

func DestroyPause(r *web.Request) *web.Response {
	return change(r, "Your subscription is back on.", subscriptions.Resume)
}

func StoreCancellation(r *web.Request) *web.Response {
	return change(r, "Your subscription is canceled.", subscriptions.Cancel)
}

func UpdateAddress(r *web.Request) *web.Response {
	f, err := r.Validate[addressForm]()
	if err != nil {
		return web.Fail(err)
	}

	return change(r, "Address saved.", func(ctx context.Context, id int64, userID *int64) error {
		return subscriptions.SetAddress(ctx, id, f.Address.Tidy(), userID)
	})
}

type addressForm struct {
	Address forms.Address `json:"address"`
}

// StoreCard sends the customer to the page where they give another card.
func StoreCard(r *web.Request) *web.Response {
	s, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	next, err := subscriptions.AskCard(r, s)
	if err != nil {
		return problems.Fail(err)
	}

	return inertia.Location(next)
}
