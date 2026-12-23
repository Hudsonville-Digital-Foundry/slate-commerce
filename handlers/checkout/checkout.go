// Package checkout holds the pages where shoppers pay.
package checkout

import (
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func Show(r *web.Request) *web.Response {
	cart, err := findCart(r)
	if err != nil {
		return web.Fail(err)
	}

	order, err := checkout.CompletedOrder(r, cart)
	if err != nil {
		return web.Fail(err)
	}

	if order != nil {
		return web.Redirect(checkout.OrderURL(r, *order))
	}

	quote, err := checkout.Price(r, cart, checkout.Destination{})
	if err != nil {
		return web.Fail(err)
	}

	payments, err := module.From(r).Payments(r)
	if err != nil {
		return web.Fail(err)
	}

	countries, err := countries(r)
	if err != nil {
		return web.Fail(err)
	}

	return private(inertia.Render("Checkout/Show", inertia.Props{
		"cart":      cart.Token,
		"quote":     quote,
		"payments":  payments,
		"countries": countries,
		"store":     storeProps(r),
	}))
}

// countries lists where the flat rates deliver. An empty list means that
// shoppers may enter any country.
func countries(r *web.Request) ([]string, error) {
	rates, err := model.Query[models.ShippingRate]().WhereEq("active", true).OrderBy("id").Get(r)
	seen, found := map[string]bool{}, []string{}

	for _, rate := range rates {
		if len(rate.Countries.V) == 0 {
			return []string{}, err
		}

		for _, country := range rate.Countries.V {
			if !seen[country] {
				seen[country] = true
				found = append(found, country)
			}
		}
	}

	return found, err
}

type form struct {
	Email          string         `json:"email"`
	Address        models.Address `json:"address"`
	ShippingRateID string         `json:"shipping_rate_id"`
	Provider       string         `json:"provider"`
	ExpectedTotal  int64          `json:"expected_total"`
}

func (f *form) Rules() validation.Rules {
	a := &f.Address

	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&a.FirstName, rule.Required, rule.Max(100)),
		rule.Field(&a.LastName, rule.Required, rule.Max(100)),
		rule.Field(&a.Company, rule.Max(100)),
		rule.Field(&a.Address1, rule.Required, rule.Max(255)),
		rule.Field(&a.Address2, rule.Max(255)),
		rule.Field(&a.City, rule.Required, rule.Max(100)),
		rule.Field(&a.Region, rule.Max(100)),
		rule.Field(&a.PostalCode, rule.Max(20)),
		rule.Field(&a.Country, rule.Required, rule.Regex(`^[A-Za-z]{2}$`)),
		rule.Field(&a.Phone, rule.Max(30)),
	)
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	cart, err := findCart(r)
	if err != nil {
		return web.Fail(err)
	}

	f.Address.Country = strings.ToUpper(f.Address.Country)
	f.Address.Region = strings.ToUpper(f.Address.Region)

	next, err := checkout.Place(r, cart, checkout.Details{
		Destination:   checkout.Destination{Address: f.Address, ShippingRateID: f.ShippingRateID},
		Email:         f.Email,
		Provider:      f.Provider,
		ExpectedTotal: f.ExpectedTotal,
	})
	if err != nil {
		return problems.Fail(err)
	}

	return inertia.Location(next)
}

// ShowOrder is where shoppers land after paying, and what the emails link to.
func ShowOrder(r *web.Request) *web.Response {
	order, err := model.Query[models.Order]().FromRouteBy(r, "order", "token")
	if err != nil {
		return web.Fail(err)
	}

	// The provider may say paid before its webhook arrives. If it can't be
	// reached, the page still shows what is known...
	if settled, err := checkout.Settle(r, order); err != nil {
		r.Report(err)
	} else {
		order = settled
	}

	if err := model.Load(r, &order, "items", "fulfillments"); err != nil {
		return web.Fail(err)
	}

	cartURL := ""
	if order.CartID != nil && !order.Collected() {
		cart, err := model.Find[models.Cart](r, *order.CartID)
		if err != nil && !db.IsNotFound(err) {
			return web.Fail(err)
		}
		if err == nil {
			cartURL = "/checkout/" + cart.Token
		}
	}

	downloads, err := orders.Downloads(r, order)
	if err != nil {
		return web.Fail(err)
	}

	files := []file{}
	for _, d := range downloads {
		files = append(files, file{d.Filename(), d.Size, checkout.DownloadURL(checkout.OrderURL(r, order), d)})
	}

	return private(inertia.Render("Checkout/Order", inertia.Props{
		"downloads":   files,
		"order":       describe(order),
		"cart_url":    cartURL,
		"payment_url": pendingURL(order),
		"store":       storeProps(r),
	}))
}

type file struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"url"`
}

// ShowDownload sends a file to whoever has the address of an order it came with.
func ShowDownload(r *web.Request) *web.Response {
	order, err := model.Query[models.Order]().FromRouteBy(r, "order", "token")
	if err != nil {
		return web.Fail(err)
	}

	downloads, err := orders.Downloads(r, order)
	if err != nil {
		return web.Fail(err)
	}

	for _, d := range downloads {
		if strconv.FormatInt(d.ID, 10) == r.PathValue("download") {
			return private(web.DiskDownload(catalog.DownloadDisk(), d.Path, d.Filename()))
		}
	}

	return web.Abort(http.StatusNotFound)
}

// describe leaves out what only staff should see.
func describe(order models.Order) map[string]any {
	return map[string]any{
		"number": order.Number, "email": order.Email, "currency": order.Currency, "subtotal": order.Subtotal,
		"discount_total": order.DiscountTotal, "discount_code": order.DiscountCode, "shipping_total": order.ShippingTotal,
		"shipping_method": order.ShippingMethod, "tax_total": order.TaxTotal, "total": order.Total,
		"refunded_total": order.RefundedTotal, "payment_status": order.PaymentStatus,
		"fulfillment_status": order.FulfillmentStatus, "items": order.Items, "fulfillments": order.Fulfillments,
	}
}

func pendingURL(order models.Order) string {
	if order.PaymentStatus != models.PaymentPending {
		return ""
	}

	return order.PaymentURL
}

func storeProps(r *web.Request) map[string]string {
	s := store.From(r)

	return map[string]string{"name": s.Name, "url": s.SiteURL}
}

func findCart(r *web.Request) (models.Cart, error) {
	return model.Query[models.Cart]().FromRouteBy(r, "cart", "token")
}

// private keeps pages with someone's order out of caches and search engines,
// and their address out of the Referer header.
func private(res *web.Response) *web.Response {
	if res.Status >= http.StatusBadRequest {
		return res
	}

	return res.WithHeader("Cache-Control", "private, no-store").
		WithHeader("X-Robots-Tag", "noindex").
		WithHeader("Referrer-Policy", "no-referrer")
}
