// Package checkout holds the pages where shoppers pay.
package checkout

import (
	"net/http"
	"slices"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/accounts"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/reviews"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/subscriptions"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/forms"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
	"github.com/hudsonville-digital-foundry/slate-commerce/regions"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/texts"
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

	payments, err := checkout.Providers(r, quote.Subscribes())
	if err != nil {
		return web.Fail(err)
	}

	countries, err := Countries(r)
	if err != nil {
		return web.Fail(err)
	}

	customer, err := customerOf(r, cart, countries)
	if err != nil {
		return web.Fail(err)
	}

	settings, err := marketing.LoadSettings(r)
	if err != nil {
		return web.Fail(err)
	}

	consent := ""
	if settings.AskAtCheckout {
		consent = settings.ConsentText
	}

	wording, err := texts.OrderWording(r)
	if err != nil {
		return web.Fail(err)
	}

	reminds, err := marketing.Active(r, models.FlowAbandonedCart)
	if err != nil {
		return web.Fail(err)
	}

	coupons, err := couponsOf(r, cart)
	if err != nil {
		return web.Fail(err)
	}

	return private(inertia.Render("Checkout/Show", inertia.Props{
		"coupons":   coupons,
		"consent":   consent,
		"reminds":   reminds,
		"texts":     wording,
		"cart":      cart.Token,
		"customer":  customer,
		"quote":     quote,
		"payments":  payments,
		"countries": countries,
		"regions":   regions.ByCountry,
		"business":  quote.Business(),
		"days":      quote.PaymentDays(),
		"store":     storeProps(r),
	}))
}

type customer struct {
	Email string `json:"email"`
	// Addresses are the ones that the store delivers to, the default one first.
	Addresses []models.Address `json:"addresses"`
}

type coupon struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// couponsOf lists what a signed-in shopper got for their points.
func couponsOf(r *web.Request, cart models.Cart) ([]coupon, error) {
	coupons := []coupon{}
	if cart.CustomerID == nil {
		return coupons, nil
	}

	found, err := rewards.Coupons(r, *cart.CustomerID)
	for _, c := range found {
		coupons = append(coupons, coupon{c.Codes[0].Code, c.Title})
	}

	return coupons, err
}

// customerOf returns what a signed-in shopper doesn't have to type again.
func customerOf(r *web.Request, cart models.Cart, countries []string) (*customer, error) {
	if cart.CustomerID == nil {
		return nil, nil
	}

	found, err := model.Find[models.Customer](r, *cart.CustomerID)
	if err != nil || found.Email == nil {
		return nil, err
	}

	book, err := accounts.Addresses(r, found.ID)
	known := &customer{Email: *found.Email, Addresses: []models.Address{}}

	for _, a := range book {
		if len(countries) == 0 || slices.Contains(countries, a.Country) {
			known.Addresses = append(known.Addresses, forms.Address{Address: a.Address()}.Tidy())
		}
	}

	return known, err
}

// Countries lists where the flat rates deliver. An empty list means that
// shoppers may enter any country.
func Countries(r *web.Request) ([]string, error) {
	rates, err := model.Query[models.ShippingRate]().WhereEq("store_id", store.From(r).ID).WhereEq("active", true).OrderBy("id").Get(r)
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
	Email   string        `json:"email"`
	Address forms.Address `json:"address"`
	// Billing is only sent when it is another address.
	Billing        *forms.Address `json:"billing_address"`
	ShippingRateID string         `json:"shipping_rate_id"`
	Provider       string         `json:"provider"`
	ExpectedTotal  int64          `json:"expected_total"`
	PONumber       string         `json:"po_number"`
	UseStoreCredit bool           `json:"use_store_credit"`
	ExpectedCredit int64          `json:"expected_credit"`
	// AcceptsMarketing is true when the shopper ticked the box for news.
	AcceptsMarketing bool `json:"accepts_marketing"`
	// AgreesToRenew is true when they agreed to the orders of a subscription.
	AgreesToRenew bool `json:"agrees_to_renew"`
	// TextPhone is where they want texts about the order, or empty.
	TextPhone string `json:"text_phone"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.PONumber, rule.Max(100)),
		rule.Field(&f.TextPhone, rule.Max(30)),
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

	details := checkout.Details{
		Destination:    checkout.Destination{Address: f.Address.Tidy(), ShippingRateID: f.ShippingRateID, UseStoreCredit: f.UseStoreCredit},
		Email:          f.Email,
		Provider:       f.Provider,
		ExpectedTotal:  f.ExpectedTotal,
		ExpectedCredit: f.ExpectedCredit,
		PONumber:       f.PONumber,

		AcceptsMarketing: f.AcceptsMarketing,
		AgreesToRenew:    f.AgreesToRenew,
	}
	if f.Billing != nil {
		details.Billing = new(f.Billing.Tidy())
	}

	wording, err := texts.OrderWording(r)
	if err != nil {
		return web.Fail(err)
	}
	if details.Texts, err = texts.Agree(r, "text_phone", f.TextPhone, wording, texts.SourceCheckout); err != nil {
		return problems.Fail(err)
	}

	next, err := checkout.Place(r, cart, details)
	if err != nil {
		return problems.Fail(err)
	}

	return inertia.Location(next)
}

// ShowOrder is where shoppers land after paying, and what the emails link to.
func ShowOrder(r *web.Request) *web.Response {
	order, err := findOrder(r)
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

	if err := model.Load(r, &order, "items.components", "fulfillments.items", "discounts", "payments"); err != nil {
		return web.Fail(err)
	}

	cartURL := ""
	if order.CartID != nil && !order.Collected() && !order.Owed() {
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

	paymentURL, err := checkout.PaymentURL(r, order)
	if err != nil {
		return web.Fail(err)
	}

	payments := []module.PaymentOption{}
	if order.Owed() {
		if payments, err = module.From(r).Payments(r); err != nil {
			return web.Fail(err)
		}
	}

	ticketsURL, err := events.TicketsURL(r, order)
	if err != nil {
		return web.Fail(err)
	}

	files := []file{}
	for _, d := range downloads {
		files = append(files, file{d.Filename(), d.Size, checkout.DownloadURL(checkout.OrderURL(r, order), d)})
	}

	reviewable, err := reviewsOf(r, order)
	if err != nil {
		return web.Fail(err)
	}

	// Someone may come back from paying before the event about it was handled...
	if order.Collected() && slices.ContainsFunc(order.Items, func(i models.OrderItem) bool { return i.Plan != nil }) {
		if err := subscriptions.Start(r, order.ID); err != nil {
			r.Report(err)
		}
	}

	manage, err := subscriptions.Of(r, order)
	if err != nil {
		return web.Fail(err)
	}

	return private(inertia.Render("Checkout/Order", inertia.Props{
		"subscriptions": manage,
		"reviews":       reviewable,
		"token":         order.Token,
		"downloads":     files,
		"order":         describe(order),
		"cart_url":      cartURL,
		"payment_url":   paymentURL,
		"payments":      payments,
		"tickets_url":   ticketsURL,
		"store":         storeProps(r),
	}))
}

type paymentForm struct {
	Provider string `json:"provider"`
}

// StorePayment is for an order that is paid after it was placed.
func StorePayment(r *web.Request) *web.Response {
	order, err := findOrder(r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Bind[paymentForm]()
	if err != nil {
		return web.Fail(err)
	}

	next, err := checkout.PayOwed(r, order, f.Provider)
	if err != nil {
		return problems.Fail(err)
	}

	return inertia.Location(next)
}

// reviewable is a product in an order that the customer can review.
type reviewable struct {
	ProductID int64          `json:"product_id"`
	Title     string         `json:"title"`
	Review    *writtenReview `json:"review"`
}

type writtenReview struct {
	Rating int    `json:"rating"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// reviewsOf lists the products of an order that has arrived, or is on its way.
func reviewsOf(r *web.Request, order models.Order) ([]reviewable, error) {
	found := []reviewable{}

	if order.CustomerID == nil || !order.Collected() || order.PaymentStatus == models.PaymentRefunded || order.FulfillmentStatus == models.Unfulfilled {
		return found, nil
	}

	var ids []int64
	for _, item := range order.Items {
		if item.ProductID != nil && item.FulfilledQuantity > 0 {
			ids = append(ids, *item.ProductID)
		}
	}

	products, err := models.OnSale(order.StoreID).WhereIn("id", ids).OrderBy("title").Get(r)
	if err != nil {
		return nil, err
	}

	written, err := model.Query[models.Review]().WhereEq("customer_id", *order.CustomerID).WhereIn("product_id", ids).Get(r)

	for _, p := range products {
		item := reviewable{ProductID: p.ID, Title: p.Title}
		if at := slices.IndexFunc(written, func(w models.Review) bool { return w.ProductID == p.ID }); at >= 0 {
			own := written[at]
			item.Review = &writtenReview{own.Rating, own.Title, own.Body, own.Name, own.Status}
		}

		found = append(found, item)
	}

	return found, err
}

type reviewForm struct {
	ProductID int64 `json:"product_id"`
	forms.Review
}

// StoreReview takes a review from whoever has the address of an order, so that
// customers can write one without signing in.
func StoreReview(r *web.Request) *web.Response {
	order, err := findOrder(r, "items", "customer")
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[reviewForm]()
	if err != nil {
		return web.Fail(err)
	}

	open, err := reviewsOf(r, order)
	if err != nil {
		return web.Fail(err)
	}

	if !slices.ContainsFunc(open, func(o reviewable) bool { return o.ProductID == f.ProductID }) {
		return web.Invalid("rating", "You can't review this product yet.")
	}

	if _, err := reviews.Submit(r, f.ProductID, *order.Customer, f.Describe()); err != nil {
		return problems.Fail(err)
	}

	return web.Back()
}

type file struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"url"`
}

// ShowDownload sends a file to whoever has the address of an order it came with.
func ShowDownload(r *web.Request) *web.Response {
	order, err := findOrder(r)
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
	parcels, discounts := []map[string]any{}, []map[string]any{}
	for _, f := range order.Fulfillments {
		if f.Status == models.FulfillmentCanceled {
			continue
		}

		parcels = append(parcels, map[string]any{
			"id": f.ID, "tracking_company": f.TrackingCompany, "service": f.Service, "tracking_number": f.TrackingNumber,
			"tracking_url": f.TrackingURL, "items": f.Items, "created_at": f.CreatedAt,
		})
	}
	for _, d := range order.Discounts {
		discounts = append(discounts, map[string]any{"code": d.Code, "title": d.Title, "amount": d.Amount})
	}

	var credit int64
	for _, p := range order.Payments {
		if p.Provider == models.PaidWithCredit && p.Status == string(payment.Paid) {
			credit += p.Amount
		}
	}

	return map[string]any{
		"store_credit": credit, "number": order.Number, "email": order.Email, "currency": order.Currency, "subtotal": order.Subtotal,
		"discount_total": order.DiscountTotal, "discounts": discounts, "shipping_total": order.ShippingTotal,
		"shipping_method": order.ShippingMethod, "tax_total": order.TaxTotal, "taxes_included": order.TaxesIncluded, "total": order.Total,
		"refunded_total": order.RefundedTotal, "status": order.Status, "payment_status": order.PaymentStatus,
		"due_at": order.DueAt, "owed": order.Owed(), "placed_at": order.PlacedAt, "po_number": order.PONumber,
		"fulfillment_status": order.FulfillmentStatus, "items": order.Items, "fulfillments": parcels,
	}
}

func storeProps(r *web.Request) map[string]string {
	s := store.From(r)

	return map[string]string{"name": s.Name, "url": s.SiteURL}
}

func findCart(r *web.Request) (models.Cart, error) {
	return model.Query[models.Cart]().WhereEq("store_id", store.From(r).ID).FromRouteBy(r, "cart", "token")
}

func findOrder(r *web.Request, relations ...string) (models.Order, error) {
	return model.Query[models.Order]().WhereEq("store_id", store.From(r).ID).With(relations...).FromRouteBy(r, "order", "token")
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
