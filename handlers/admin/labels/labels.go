// Package labels buys, prints and voids the shipping labels of an order.
package labels

import (
	"context"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

// PackingDesk is what someone needs to buy a label.
type PackingDesk struct {
	// Sells says whether a module that sells labels is on.
	Sells bool `json:"sells"`
	// Locations are the ones with an address. The first is where the order's
	// stock is, if that has one.
	Locations []models.Location `json:"locations"`
	Boxes     []models.Box      `json:"boxes"`
}

func Desk(ctx context.Context, order models.Order) (PackingDesk, error) {
	desk := PackingDesk{Locations: []models.Location{}, Boxes: []models.Box{}}

	providers, err := module.From(ctx).Labels(ctx)
	if err != nil || len(providers) == 0 || order.Origin != "" {
		return desk, err
	}
	desk.Sells = true

	desk.Locations, err = models.Kept[models.Location]().WhereNotNull("address").
		OrderByRaw(`exists (select 1 from allocations a join order_items i on i.id = a.order_item_id
			where i.order_id = ? and a.quantity > 0 and a.location_id = locations.id) desc`, order.ID).
		OrderBy("position").OrderBy("id").Get(ctx)
	if err != nil {
		return desk, err
	}

	desk.Boxes, err = model.Query[models.Box]().OrderBy("name").OrderBy("id").Get(ctx)

	return desk, err
}

type quoteForm struct {
	LocationID int64             `json:"location_id"`
	Length     float64           `json:"length"`
	Width      float64           `json:"width"`
	Height     float64           `json:"height"`
	Unit       string            `json:"unit"`
	Weight     float64           `json:"weight"`
	WeightUnit string            `json:"weight_unit"`
	Quantities orders.Quantities `json:"quantities"`
}

func (f *quoteForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.LocationID, rule.Required),
		rule.Field(&f.Length, rule.Required, rule.Between(0.01, 999.0)),
		rule.Field(&f.Width, rule.Required, rule.Between(0.01, 999.0)),
		rule.Field(&f.Height, rule.Required, rule.Between(0.01, 999.0)),
		rule.Field(&f.Unit, rule.Required, rule.In("in", "cm")),
		rule.Field(&f.Weight, rule.Required, rule.Between(0.001, 99_999.0)),
		rule.Field(&f.WeightUnit, rule.Required, rule.In("g", "kg", "oz", "lb")),
	)
}

// StoreQuote answers with what a parcel costs to send.
func StoreQuote(r *web.Request) *web.Response {
	order, err := model.FromRoute[models.Order](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[quoteForm]()
	if err != nil {
		return web.Fail(err)
	}

	quote, err := orders.QuoteLabel(r, order.ID, orders.LabelRequest{
		LocationID: f.LocationID, Quantities: f.Quantities,
		Parcel: models.Parcel{Length: f.Length, Width: f.Width, Height: f.Height, Unit: f.Unit, Weight: f.Weight, WeightUnit: f.WeightUnit},
	})
	if err != nil {
		return problems.Fail(err)
	}

	return web.Created(quote)
}

type form struct {
	Quote    string `json:"quote"`
	Provider string `json:"provider"`
	Rate     string `json:"rate"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Rate, rule.Required))
}

func Store(r *web.Request) *web.Response {
	order, err := model.FromRoute[models.Order](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	bought, err := orders.BuyLabel(r, order.ID, f.Quote, f.Provider, f.Rate, &models.CurrentUser(r).ID)
	if err == nil && bought.Status == models.LabelBuying {
		return respond.Saved(r, nil, "The label isn't ready yet. Slate keeps asking, and shows it here when it is.")
	}
	if err == nil && bought.FulfillmentID == nil {
		return respond.Saved(r, nil, "Label bought, but the order changed in the meantime.")
	}

	return respond.Saved(r, err, "Label bought. Print it below. The customer gets an email.")
}

// Show leads to the file to print.
func Show(r *web.Request) *web.Response {
	label, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	file, err := orders.LabelFile(r, label)
	if err != nil {
		return problems.Fail(err)
	}

	return web.Redirect(file)
}

func Destroy(r *web.Request) *web.Response {
	label, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	voided, err := orders.VoidLabel(r, label.OrderID, label.ID, &models.CurrentUser(r).ID)
	if err == nil && voided.Status != models.LabelVoided {
		return respond.Saved(r, nil, "The provider didn't answer. Slate keeps asking to void the label.")
	}

	return respond.Saved(r, err, "Label voided. Its items have to be sent again.")
}

func find(r *web.Request) (models.ShippingLabel, error) {
	order, err := model.FromRoute[models.Order](r)
	if err != nil {
		return models.ShippingLabel{}, err
	}

	return model.Query[models.ShippingLabel]().WhereEq("order_id", order.ID).FromRoute(r, "label")
}
