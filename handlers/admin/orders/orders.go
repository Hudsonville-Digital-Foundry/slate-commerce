package orders

import (
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/labels"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/prints"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type filters struct {
	Search      string `json:"search"`
	Status      string `json:"status"`
	Payment     string `json:"payment"`
	Fulfillment string `json:"fulfillment"`
	Source      string `json:"source"`
	StoreID     int64  `json:"store_id"`
}

// overdue is a choice next to the payment statuses.
const overdue = "overdue"

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	type query = *model.Builder[models.Order]

	found, err := model.Query[models.Order]().
		When(f.Search != "", func(q query) query {
			return q.WhereGroup(func(q query) query {
				return q.WhereContains("number", f.Search).OrWhereEq("email", f.Search).OrWhereEq("po_number", f.Search).
					OrWhereGroup(func(q query) query { return q.WhereContains("external_number", f.Search) })
			})
		}).
		WhereEqIf(f.Status != "", "status", f.Status).
		WhereEqIf(f.Payment != "" && f.Payment != overdue, "payment_status", f.Payment).
		When(f.Payment == overdue, func(q query) query { return checkout.Overdue(q, date.Now(r)) }).
		WhereEqIf(f.Fulfillment != "", "fulfillment_status", f.Fulfillment).
		WhereEqIf(f.Source != "", "source", f.Source).
		WhereRaw(access.From(r).Within(f.StoreID)).
		OrderByDesc("placed_at").OrderByDesc("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	sources, err := sourcesFor(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Orders/Index", inertia.Props{"orders": found, "filters": f, "sources": sources})
}

func Show(r *web.Request) *web.Response {
	order, err := model.Query[models.Order]().With("items.components", "fulfillments.items", "fulfillments.user", "refunds.items", "refunds.user", "payments.user", "placed_by", "tax_lines", "discounts", "customer", "company", "labels.user").FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	desk, err := labels.Desk(r, order)
	if err != nil {
		return web.Fail(err)
	}

	printing, err := prints.DeskOf(r, order)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Orders/Show", inertia.Props{"order": order, "desk": desk, "prints": printing})
}

type noteForm struct {
	Note           string `json:"note"`
	ClearAttention bool   `json:"clear_attention"`
}

func (f *noteForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Note, rule.Max(5000)))
}

func Update(r *web.Request) *web.Response {
	order, err := model.FromRoute[models.Order](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[noteForm]()
	if err != nil {
		return web.Fail(err)
	}

	values := map[string]any{"note": f.Note}
	if f.ClearAttention {
		values["attention"] = ""
	}

	return respond.Saved(r, model.Update(r, &order, values), "Order saved.")
}

type shipment struct {
	TrackingCompany string            `json:"tracking_company"`
	Service         string            `json:"service"`
	TrackingNumber  string            `json:"tracking_number"`
	TrackingURL     string            `json:"tracking_url"`
	Quantities      orders.Quantities `json:"quantities"`
}

func (f *shipment) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.TrackingCompany, rule.Max(100)),
		rule.Field(&f.Service, rule.Max(100)),
		rule.Field(&f.TrackingNumber, rule.Max(100)),
		rule.Field(&f.TrackingURL, rule.URLSchemes("http", "https")),
	)
}

func StoreFulfillment(r *web.Request) *web.Response {
	order, err := model.FromRoute[models.Order](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[shipment]()
	if err != nil {
		return web.Fail(err)
	}

	_, err = orders.Fulfill(r, order.ID, orders.Shipment(f), &models.CurrentUser(r).ID)

	return respond.Saved(r, err, "Marked as sent. The customer gets an email.")
}

type refundForm struct {
	Key     string            `json:"key"`
	Amount  int64             `json:"amount"`
	Reason  string            `json:"reason"`
	Restock orders.Quantities `json:"restock"`
	// AsCredit gives store credit instead of money.
	AsCredit bool `json:"as_credit"`
}

func (f *refundForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Reason, rule.Max(255)), rule.Field(&f.Key, rule.Max(100)))
}

func StoreRefund(r *web.Request) *web.Response {
	order, err := model.FromRoute[models.Order](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[refundForm]()
	if err != nil {
		return web.Fail(err)
	}

	refund, err := orders.Refund(r, order.ID, orders.RefundRequest{
		Key: f.Key, Amount: f.Amount, Reason: f.Reason, Restock: f.Restock, AsCredit: f.AsCredit, UserID: &models.CurrentUser(r).ID,
	})
	if err != nil {
		return problems.Fail(err)
	}

	if refund.Status == models.RefundPending {
		return respond.Saved(r, nil, "The payment provider didn't answer. Slate will keep trying to send this refund.")
	}

	return respond.Saved(r, nil, "Refund sent.")
}

// Cancel stops an order. When it was paid, the money goes back.
func Cancel(r *web.Request) *web.Response {
	order, err := model.FromRoute[models.Order](r)
	if err != nil {
		return web.Fail(err)
	}

	if order.Status == models.OrderPending {
		order, err = checkout.CancelPending(r, order)
		if err == nil && order.Collected() {
			return respond.Saved(r, nil, "The customer paid just now, so the order wasn't canceled.")
		}
	} else {
		if order, err = checkout.StopPaying(r, order); err != nil {
			return problems.Fail(err)
		}

		order, err = orders.Cancel(r, order.ID, &models.CurrentUser(r).ID)
		if err == nil && order.Status != models.OrderCanceled {
			return respond.Saved(r, nil, "The payment provider didn't answer. Slate will keep trying to send the refund, and cancels the order then.")
		}
	}

	return respond.Saved(r, err, "Order canceled.")
}
