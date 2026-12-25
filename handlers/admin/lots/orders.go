package lots

import (
	"strconv"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/lots"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/forms"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Entered is what staff fill in before the address. It is exported so that
// forms can embed it.
type Entered struct {
	CustomerID    int64 `json:"customer_id"`
	Price         int64 `json:"price"`
	ShippingTotal int64 `json:"shipping_total"`
}

type quoteForm struct {
	Entered
	// Address may be half filled in.
	Address models.Address `json:"address"`
}

// StoreQuote says what the order for a lot comes to so far.
func StoreQuote(r *web.Request) *web.Response {
	lot, err := model.FromRoute[models.Lot](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Bind[quoteForm]()
	if err != nil {
		return web.Fail(err)
	}

	quote, err := lots.Quote(r, lot, lots.Order{
		CustomerID: f.CustomerID, Price: f.Price, ShippingTotal: f.ShippingTotal, Address: forms.Address{Address: f.Address}.Tidy(),
	})
	if err != nil {
		return problems.Fail(err)
	}

	return web.JSON(quote)
}

type orderForm struct {
	Entered
	Address  forms.Address `json:"address"`
	PONumber string        `json:"po_number"`
	Note     string        `json:"note"`
}

func (f *orderForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Price, rule.Between(int64(0), int64(100_000_000_00))),
		rule.Field(&f.PONumber, rule.Max(100)),
		rule.Field(&f.Note, rule.Max(5000)),
	)
}

// StoreOrder sells a lot to a customer with an order.
func StoreOrder(r *web.Request) *web.Response {
	lot, err := model.FromRoute[models.Lot](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[orderForm]()
	if err != nil {
		return web.Fail(err)
	}

	placed, err := lots.SellAsOrder(r, lot.ID, lots.Order{
		CustomerID: f.CustomerID, Price: f.Price, ShippingTotal: f.ShippingTotal, Address: f.Address.Tidy(),
		PONumber: f.PONumber, Note: f.Note, UserID: models.CurrentUser(r).ID,
	})

	return respond.Moved(r, err, "/admin/orders/"+strconv.FormatInt(placed.ID, 10), "The lot is sold with order "+placed.Number+". The customer gets an email about it.")
}
