// Package subscriptions holds the pages where staff look after subscriptions.
package subscriptions

import (
	"cmp"
	"context"
	"slices"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/subscriptions"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type filters struct {
	Search  string `json:"search"`
	Status  string `json:"status"`
	StoreID int64  `json:"store_id"`
}

// troubled is a filter for subscriptions whose next order can't be placed.
const troubled = "troubled"

type row struct {
	models.Subscription
	Every    string               `json:"every"`
	Subtotal int64                `json:"subtotal"`
	Lines    []subscriptions.Line `json:"lines"`
}

func describe(s models.Subscription) row {
	lines, subtotal := subscriptions.Lines(s), s.Subtotal()
	s.Items = nil

	return row{s, s.Interval().String(), subtotal, lines}
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	type query = *model.Builder[models.Subscription]

	found, err := model.Query[models.Subscription]().With("customer", "items.variant.product").
		WhereRaw(access.From(r).Within(f.StoreID)).
		WhereEqIf(f.Status != "" && f.Status != troubled, "status", f.Status).
		When(f.Status == troubled, func(q query) query {
			return q.WhereNe("trouble", "").WhereNe("status", models.SubscriptionCanceled)
		}).
		When(f.Search != "", func(q query) query {
			return q.WhereGroup(func(q query) query {
				return q.WhereContains("email", f.Search).
					OrWhereRaw("customer_id in (select id from customers where strpos(lower(first_name || ' ' || last_name), lower(?)) > 0)", f.Search)
			})
		}).
		OrderByDesc("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	rows := make([]row, len(found.Items()))
	for i, s := range found.Items() {
		rows[i] = describe(s)
	}

	return inertia.Render("Admin/Subscriptions/Index", inertia.Props{"rows": rows, "page": found, "filters": f})
}

type placed struct {
	ID            int64     `json:"id"`
	Number        string    `json:"number"`
	Status        string    `json:"status"`
	PaymentStatus string    `json:"payment_status"`
	Total         int64     `json:"total"`
	PlacedAt      time.Time `json:"placed_at"`
}

func Show(r *web.Request) *web.Response {
	s, err := model.Query[models.Subscription]().With("customer", "items.variant.product", "events.user").FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	slices.SortFunc(s.Events, func(a, b models.SubscriptionEvent) int { return cmp.Compare(b.ID, a.ID) })

	found, err := model.Query[models.Order]().WhereRaw("(id = ? or subscription_id = ?)", s.OrderID, s.ID).OrderByDesc("id").Limit(50).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	orders := make([]placed, len(found))
	for i, o := range found {
		orders[i] = placed{o.ID, o.Number, o.Status, o.PaymentStatus, o.Total, o.PlacedAt}
	}

	return inertia.Render("Admin/Subscriptions/Show", inertia.Props{"subscription": describe(s), "orders": orders})
}

func change(r *web.Request, message string, act func(ctx context.Context, id int64, userID *int64) error) *web.Response {
	s, err := model.FromRoute[models.Subscription](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, act(r, s.ID, &models.CurrentUser(r).ID), message)
}

func StoreSkip(r *web.Request) *web.Response {
	return change(r, "Skipped. The customer gets an email.", subscriptions.Skip)
}

func StorePause(r *web.Request) *web.Response {
	return change(r, "Paused. The customer gets an email.", subscriptions.Pause)
}

func DestroyPause(r *web.Request) *web.Response {
	return change(r, "Resumed. The customer gets an email.", subscriptions.Resume)
}

func StoreCancellation(r *web.Request) *web.Response {
	return change(r, "Canceled. The customer gets an email.", subscriptions.Cancel)
}
