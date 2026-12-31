// Package checkout turns carts into orders.
package checkout

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/plans"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/pricing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/regions"
	"github.com/hudsonville-digital-foundry/slate-commerce/shipping"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/tax"
)

// The pictures of what is in the cart are small, also on a sharp screen.
const cartImageWidth = 400

// Quote is what a cart costs, delivered to an address.
type Quote struct {
	Currency      string          `json:"currency"`
	Lines         []Line          `json:"lines"`
	Subtotal      int64           `json:"subtotal"`
	DiscountCode  string          `json:"discount_code"`
	DiscountTotal int64           `json:"discount_total"`
	NeedsShipping bool            `json:"needs_shipping"`
	ShippingRates []shipping.Rate `json:"shipping_rates"`
	ShippingRate  *shipping.Rate  `json:"shipping_rate"`
	ShippingTotal int64           `json:"shipping_total"`
	TaxTotal      int64           `json:"tax_total"`
	// TaxesIncluded says that the prices already have the tax in them, so TaxTotal
	// is a part of the other amounts. Otherwise it is added to them.
	TaxesIncluded bool `json:"taxes_included"`
	// TaxPending says that the address isn't complete enough to know the tax.
	TaxPending bool  `json:"tax_pending"`
	Total      int64 `json:"total"`
	// StoreCreditAvailable is what a signed-in shopper can use, StoreCredit is
	// what they use of it, and AmountDue is what is left to pay.
	StoreCreditAvailable int64 `json:"store_credit_available"`
	StoreCredit          int64 `json:"store_credit"`
	AmountDue            int64 `json:"amount_due"`
	// Renewals are the orders that follow by themselves, one for each plan that
	// the shopper subscribes with.
	Renewals []Renewal `json:"renewals"`
	// Problems says what stops this cart from being ordered.
	Problems []Problem `json:"problems"`

	storeID       int64
	terms         pricing.Terms
	discount      *models.Discount
	shippingTaxes []tax.Tax
	taxProvider   string
	taxReference  string
	// taxEstimated says that the tax provider didn't answer.
	taxEstimated bool
}

// Renewal is an order that a subscription places again and again. Delivery and
// tax come on top of the subtotal.
type Renewal struct {
	Plan     models.OrderPlan `json:"plan"`
	Subtotal int64            `json:"subtotal"`
	// NextAt is when the first one follows if the shopper orders now.
	NextAt time.Time `json:"next_at"`
}

type Line struct {
	ID           int64  `json:"id"`
	VariantID    int64  `json:"variant_id"`
	ProductID    int64  `json:"product_id"`
	Handle       string `json:"handle"`
	Title        string `json:"title"`
	VariantTitle string `json:"variant_title"`
	SKU          string `json:"sku"`
	// Properties are what the shopper asked for on this line.
	Properties models.Properties `json:"properties"`
	ImageURL   string            `json:"image_url"`
	Price      int64             `json:"price"`
	Quantity   int64             `json:"quantity"`
	// MinimumQuantity and CaseQuantity say how many this buyer can order.
	MinimumQuantity int64 `json:"minimum_quantity"`
	CaseQuantity    int64 `json:"case_quantity"`
	// MadeQuantity is how many aren't in stock, and are made for this order.
	MadeQuantity int64 `json:"made_quantity"`
	Discount     int64 `json:"discount"`
	Tax          int64 `json:"tax"`
	Total        int64 `json:"total"`
	// Plan is what the shopper subscribes with, or null.
	Plan *models.OrderPlan `json:"plan"`
	// Contents is what is in one of these when it is a bundle.
	Contents []Content `json:"bundle"`

	variant models.Variant
	options models.Properties
	taxCode string
	taxes   []tax.Tax
}

// Content is something in a bundle. Quantity is how many are in one bundle.
type Content struct {
	VariantID    int64  `json:"variant_id"`
	Title        string `json:"title"`
	VariantTitle string `json:"variant_title"`
	SKU          string `json:"sku"`
	Quantity     int64  `json:"quantity"`
}

// parts is what one unit of the line takes from the shelves.
func (l Line) parts() []inventory.Part {
	if len(l.Contents) == 0 {
		return []inventory.Part{{VariantID: l.VariantID, Quantity: 1}}
	}

	parts := make([]inventory.Part, len(l.Contents))
	for i, c := range l.Contents {
		parts[i] = inventory.Part{VariantID: c.VariantID, Quantity: c.Quantity}
	}

	return parts
}

type Problem struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (p *Problem) Error() string { return p.Message }

// Destination is where an order goes and how. Everything is optional, so that
// a cart can be priced before the shopper has filled in anything.
type Destination struct {
	Address        models.Address `json:"address"`
	ShippingRateID string         `json:"shipping_rate_id"`
	// UseStoreCredit pays with as much of the shopper's store credit as it can.
	UseStoreCredit bool `json:"use_store_credit"`
}

// basket is what someone orders.
type basket struct {
	items      []models.CartItem
	customerID *int64
	storeID    int64
	// cart is empty when staff enter the order.
	cart models.Cart

	// The rest is only for staff. They can agree on the price of an item, by its
	// ID, and they say what the delivery costs.
	byStaff  bool
	agreed   map[int64]int64
	shipping int64

	// renews is for the next order of a subscription, at the prices that the
	// customer agreed to when it started, which had the tax in them or not.
	renews        bool
	taxesIncluded bool
}

// Price works out what a cart costs now.
func Price(ctx context.Context, cart models.Cart, to Destination) (Quote, error) {
	items, err := model.Query[models.CartItem]().WhereEq("cart_id", cart.ID).OrderBy("id").
		With("variant.product.media.stored_image", "variant.product.media.video.poster", "variant.photos.stored_image").Get(ctx)
	if err != nil {
		return Quote{}, err
	}

	return basket{items: items, customerID: cart.CustomerID, storeID: cart.StoreID, cart: cart}.price(ctx, to)
}

func (b basket) price(ctx context.Context, to Destination) (Quote, error) {
	q := Quote{
		Currency:      store.From(ctx).Currency,
		Lines:         []Line{},
		ShippingRates: []shipping.Rate{},
		Problems:      []Problem{},
		Renewals:      []Renewal{},
		storeID:       b.storeID,
	}

	var err error
	if b.renews {
		q.TaxesIncluded = b.taxesIncluded
	} else if q.TaxesIncluded, err = store.PricesIncludeTax(ctx); err != nil {
		return q, err
	}

	if err := q.addLines(ctx, b); err != nil {
		return q, err
	}

	if err := q.applyDiscount(ctx, b.cart.DiscountCode, b.customerID); err != nil {
		return q, err
	}

	if b.byStaff {
		q.ShippingTotal = b.shipping
	} else if err := q.ship(ctx, to); err != nil {
		return q, err
	}

	if err := q.addTax(ctx, to.Address); err != nil {
		return q, err
	}

	for i := range q.Lines {
		line := &q.Lines[i]
		line.Total = tax.Total(line.amount(), line.Tax, q.TaxesIncluded)
	}

	q.Total = tax.Total(q.Subtotal-q.DiscountTotal+q.ShippingTotal, q.TaxTotal, q.TaxesIncluded)

	return q, q.useCredit(ctx, b.cart, to.UseStoreCredit)
}

func (q *Quote) useCredit(ctx context.Context, cart models.Cart, use bool) error {
	q.AmountDue = q.Total
	// A subscription needs a card, so that is what pays for its first order too...
	if cart.CustomerID == nil || q.Subscribes() {
		return nil
	}

	customer, err := model.Find[models.Customer](ctx, *cart.CustomerID)
	if err != nil {
		return err
	}

	// What the cart's own unpaid order took comes back when it is ordered again...
	held, err := db.SelectOne[int64](ctx, `
		select coalesce(sum(p.amount), 0)::bigint from payments p join orders o on o.id = p.order_id
		where o.cart_id = ? and o.status = 'pending' and p.provider = ? and p.status = 'paid'`, cart.ID, models.PaidWithCredit)
	if err != nil {
		return err
	}

	q.StoreCreditAvailable = max(customer.StoreCredit+held, 0)
	if use {
		q.StoreCredit = min(q.StoreCreditAvailable, q.Total)
		q.AmountDue -= q.StoreCredit
	}

	return nil
}

func (l Line) amount() int64 { return l.Price*l.Quantity - l.Discount }

func (q *Quote) problem(field, message string) {
	q.Problems = append(q.Problems, Problem{field, message})
}

func (q *Quote) addLines(ctx context.Context, b basket) (err error) {
	items := b.items
	if len(items) == 0 {
		q.problem("cart", "Your cart is empty.")
	}

	ids, wanted := make([]int64, len(items)), map[int64]int64{}
	for i, item := range items {
		ids[i] = item.VariantID
		wanted[item.VariantID] += item.Quantity
	}

	if q.terms, err = pricing.For(ctx, b.customerID, ids); err != nil {
		return err
	}

	contents, err := inventory.Contents(ctx, ids)
	if err != nil {
		return err
	}

	stocked := slices.Clone(ids)
	for _, bundle := range contents {
		for _, c := range bundle {
			stocked = append(stocked, c.VariantID)
		}
	}

	shelves, err := shelvesFor(ctx, b.cart, stocked)
	if err != nil {
		return err
	}

	productIDs := make([]int64, len(items))
	for i, item := range items {
		productIDs[i] = item.Variant.ProductID
	}

	onSale, err := models.OnSale(b.storeID).WhereIn("id", productIDs).Pluck[int64](ctx, "id")
	if err != nil {
		return err
	}

	offers, err := plans.For(ctx, productIDs)
	if err != nil {
		return err
	}

	// Nobody can take something out of an order that places itself...
	remedy := " Remove it to continue."
	if b.renews {
		remedy = ""
	}

	told, making := map[int64]bool{}, false
	for i, item := range items {
		variant, product := *item.Variant, *item.Variant.Product

		line := Line{
			ID:         item.ID,
			VariantID:  variant.ID,
			ProductID:  product.ID,
			Handle:     product.Handle,
			Title:      product.Title,
			SKU:        variant.SKU,
			Price:      q.terms.Price(variant, wanted[variant.ID]),
			Quantity:   item.Quantity,
			Properties: item.Properties.V,
			variant:    variant,
			taxCode:    product.TaxCode,
			Contents:   []Content{},
		}
		for _, c := range contents[variant.ID] {
			line.Contents = append(line.Contents, Content{
				VariantID: c.VariantID, Title: c.Variant.Product.Title, VariantTitle: catalog.TitleIn(*c.Variant), SKU: c.Variant.SKU, Quantity: c.Quantity,
			})
		}
		if item.SubscriptionPlanID != nil {
			if plan := offers.Find(product.ID, *item.SubscriptionPlanID); plan != nil {
				line.Price = plans.Price(*plan, line.Price)
				line.Plan = &models.OrderPlan{ID: plan.ID, Name: plan.Name, Interval: plan.Interval(), Every: plan.Interval().String()}
				q.renew(*line.Plan, line.Price*line.Quantity, date.Now(ctx))
			} else {
				q.problem("cart", "You can't subscribe to "+product.Title+" this way anymore. Remove it to continue.")
			}
		} else if !b.byStaff && !b.renews && offers.Only(product) {
			q.problem("cart", product.Title+" only comes as a subscription. Remove it, and choose how often you want it.")
		}
		if price, ok := b.agreed[item.ID]; ok {
			line.Price = price
		}
		line.MinimumQuantity, line.CaseQuantity = q.terms.Quantities(variant.ID)

		if len(product.Options.V) > 0 {
			line.VariantTitle = variant.Title
		}

		for i, value := range variant.OptionValues.V {
			if i < len(product.Options.V) {
				line.options = append(line.options, models.Property{Name: product.Options.V[i].Name, Value: value})
			}
		}

		if pictures := images.Of(product); len(pictures) > 0 {
			first := slices.MinFunc(pictures, func(a, b models.ProductMedium) int { return cmp.Compare(a.Position, b.Position) })
			line.ImageURL = images.AtLeast(ctx, first, cartImageWidth)
		}
		if own := images.Showing(product, variant); own != nil {
			line.ImageURL = images.AtLeast(ctx, *own, cartImageWidth)
		}

		making = making || shelves.MadeToOrder(line.parts())
		left, tracked := shelves.Most(line.parts())
		// Two lines can ask for the same variant, but one message is enough...
		tracked = tracked && !told[variant.ID]

		if !told[variant.ID] && !b.byStaff && !b.renews {
			told[variant.ID] = true
			if refused := q.terms.Check(variant.ID, wanted[variant.ID]); refused != "" {
				q.problem("cart", product.Title+" "+refused)
			}
		}

		told[variant.ID] = true
		field := b.field(i)

		switch {
		case !b.byStaff && !slices.Contains(onSale, product.ID) || variant.DeletedAt != nil:
			q.problem(field, product.Title+" is no longer for sale."+remedy)
		case tracked && left <= 0:
			q.problem(field, product.Title+" is out of stock."+remedy)
		case tracked && left < wanted[variant.ID]:
			q.problem(field, "There are only "+strconv.FormatInt(left, 10)+" of "+product.Title+" left.")
		}

		q.NeedsShipping = q.NeedsShipping || variant.RequiresShipping
		q.Subtotal += line.Price * line.Quantity
		q.Lines = append(q.Lines, line)
	}

	if len(q.Problems) == 0 && (len(contents) > 0 || making) {
		q.share(b, shelves)
	}

	if minimum := q.terms.MinimumOrder(); len(items) > 0 && !b.byStaff && !b.renews && q.Subtotal < minimum {
		q.problem("cart", "Your account orders for at least "+money.Format(minimum, q.Currency)+" at a time.")
	}

	return nil
}

// Subscribes reports whether orders follow by themselves.
func (q Quote) Subscribes() bool { return len(q.Renewals) > 0 }

func (q *Quote) renew(plan models.OrderPlan, amount int64, now time.Time) {
	at := slices.IndexFunc(q.Renewals, func(r Renewal) bool { return r.Plan.ID == plan.ID })
	if at < 0 {
		at = len(q.Renewals)
		q.Renewals = append(q.Renewals, Renewal{Plan: plan, NextAt: plan.Next(now, now)})
	}

	q.Renewals[at].Subtotal += amount
}

// field is what a problem with an item is about.
func (b basket) field(i int) string {
	if b.byStaff {
		return "lines." + strconv.Itoa(i) + ".quantity"
	}

	return "cart"
}

// share checks that there is enough for all lines together, because a bundle can
// need the same things as another line, and works out what has to be made. It
// takes them in the order that inventory.Reserve does.
func (q *Quote) share(b basket, shelves *inventory.Shelves) {
	order := make([]int, len(q.Lines))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(x, y int) int { return inventory.First(q.Lines[x].parts(), q.Lines[y].parts()) })

	for _, i := range order {
		line := q.Lines[i]
		_, made, short := shelves.Take(line.parts(), line.Quantity)
		q.Lines[i].MadeQuantity = made
		if short > 0 {
			if b.renews {
				q.problem("cart", "There isn't enough left of what's in "+line.Title+".")

				return
			}
			q.problem(b.field(i), "Something else in "+b.whose()+" uses the same stock as "+line.Title+", and there isn't enough for both. Order fewer to continue.")

			return
		}
	}
}

func (b basket) whose() string {
	if b.byStaff {
		return "this order"
	}

	return "your cart"
}

func (q *Quote) applyDiscount(ctx context.Context, code string, customerID *int64) error {
	if code == "" {
		return nil
	}

	found, err := model.Query[models.DiscountCode]().WhereEq("code", NormalizeCode(code)).With("discount").First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return err
	}

	discount := models.Discount{}
	if err == nil {
		discount = *found.Discount
	}

	now, owner := date.Now(ctx), discount.CustomerID

	switch {
	case owner == nil && !q.terms.AllowsDiscounts():
		q.problem("discount_code", "Discount codes don't work with your account's prices.")

		return nil
	case owner != nil && customerID == nil:
		q.problem("discount_code", "Sign in to use this code.")

		return nil
	case err != nil, discount.StoreID != q.storeID, !discount.Runs(now), owner != nil && *owner != *customerID:
		q.problem("discount_code", "This discount code isn't valid.")

		return nil
	case discount.UsedUp():
		q.problem("discount_code", "This discount code has been used up.")

		return nil
	case q.Subtotal < discount.MinimumSubtotal:
		q.problem("discount_code", "This code needs an order of at least "+money.Format(discount.MinimumSubtotal, q.Currency)+".")

		return nil
	}

	weights, suits, err := q.discountable(ctx, discount)
	if err != nil {
		return err
	}
	if !suits && len(q.Lines) > 0 {
		q.problem("discount_code", "This code doesn't work for what's in your cart.")

		return nil
	}

	var goods int64
	for _, weight := range weights {
		goods += weight
	}

	switch discount.Kind {
	case models.DiscountPercentage:
		q.DiscountTotal = money.MulDiv(goods, min(discount.Value, 10000), 10000)
	case models.DiscountFixedAmount:
		q.DiscountTotal = min(discount.Value, goods)
	case models.DiscountFreeItem:
		q.DiscountTotal = goods
	}

	if discount.MostOff > 0 {
		q.DiscountTotal = min(q.DiscountTotal, discount.MostOff)
	}

	for i, share := range money.Share(q.DiscountTotal, weights) {
		q.Lines[i].Discount = share
	}

	q.DiscountCode, q.discount = found.Code, &discount

	return nil
}

// discountable returns what a discount can come off, for each line, and whether
// there is anything in the cart that it's for.
func (q *Quote) discountable(ctx context.Context, discount models.Discount) (weights []int64, suits bool, err error) {
	ids := make([]int64, len(q.Lines))
	for i, line := range q.Lines {
		ids[i] = line.ProductID
	}

	weights = make([]int64, len(q.Lines))
	if discount.Kind == models.DiscountFreeShipping {
		return weights, true, nil
	}

	chosen := ids
	if len(discount.AppliesTo.V) > 0 {
		products, err := catalog.Among(ctx, model.Query[models.Product]().WhereIn("id", ids), discount.AppliesTo.V)
		if err != nil {
			return nil, false, err
		}
		if chosen, err = products.Pluck[int64](ctx, "id"); err != nil {
			return nil, false, err
		}
	}

	free := -1
	for i, line := range q.Lines {
		if !discount.Fits(line.Price) || !slices.Contains(chosen, line.ProductID) {
			continue
		}

		if discount.Kind != models.DiscountFreeItem {
			weights[i], suits = line.Price*line.Quantity, true
		} else if line.Plan == nil && (free < 0 || line.Price > q.Lines[free].Price) {
			// One is free, and shoppers get the most out of it...
			free = i
		}
	}

	if free >= 0 {
		weights[free], suits = q.Lines[free].Price, true
	}

	return weights, suits, nil
}

func (q *Quote) ship(ctx context.Context, to Destination) error {
	if !q.NeedsShipping || to.Address.Country == "" {
		return nil
	}

	goods := q.Subtotal - q.DiscountTotal

	var weight int64
	for _, line := range q.Lines {
		if line.variant.RequiresShipping {
			weight += line.variant.WeightGrams * line.Quantity
		}
	}

	flat, err := model.Query[models.ShippingRate]().WhereEq("store_id", q.storeID).WhereEq("active", true).
		OrderBy("amount").OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	flat, sure := ratesTo(flat, to.Address)
	if !sure {
		q.problem("shipping_address.region", "Fill in your state or province to see the delivery options.")

		return nil
	}

	for _, rate := range flat {
		if rate.Suits(goods, weight) {
			q.ShippingRates = append(q.ShippingRates, shipping.Rate{
				ID: "flat:" + strconv.FormatInt(rate.ID, 10), Name: rate.Name, Amount: rate.Amount,
			})
		}
	}

	if err := q.addModuleRates(ctx, to.Address, goods); err != nil {
		return err
	}

	if q.discount != nil && q.discount.Kind == models.DiscountFreeShipping {
		for i := range q.ShippingRates {
			q.ShippingRates[i].Amount = 0
		}
	}

	if len(q.ShippingRates) == 0 {
		q.problem("shipping_address.country", "We don't deliver to this address.")

		return nil
	}

	chosen := q.ShippingRates[0]
	if to.ShippingRateID != "" {
		at := slices.IndexFunc(q.ShippingRates, func(r shipping.Rate) bool { return r.ID == to.ShippingRateID })
		if at < 0 {
			q.problem("shipping_rate_id", "Choose a delivery option.")

			return nil
		}

		chosen = q.ShippingRates[at]
	}

	q.ShippingRate, q.ShippingTotal = &chosen, chosen.Amount

	return nil
}

// ratesTo returns the rates for an address. Rates that name its state replace
// those for the whole country, also when they don't suit the order, so that
// nobody gets the usual price where delivery costs more. It isn't sure while the
// state is missing and makes a difference.
func ratesTo(rates []models.ShippingRate, address models.Address) (found []models.ShippingRate, sure bool) {
	var country, region []models.ShippingRate
	sure = true

	for _, rate := range rates {
		switch {
		case len(rate.Countries.V) > 0 && !slices.Contains(rate.Countries.V, address.Country):
		case len(rate.Regions.V) == 0 && len(rate.ExcludedRegions.V) == 0:
			country = append(country, rate)
		case !regions.Valid(address.Country, address.Region):
			sure = false
		case slices.Contains(rate.ExcludedRegions.V, address.Region):
		case len(rate.Regions.V) == 0:
			country = append(country, rate)
		case slices.Contains(rate.Regions.V, address.Region):
			region = append(region, rate)
		}
	}

	if len(region) > 0 {
		return region, sure
	}

	return country, sure
}

func (q *Quote) addModuleRates(ctx context.Context, address models.Address, goods int64) error {
	providers, err := module.From(ctx).Shipping(ctx)
	if err != nil {
		return err
	}

	parcel := shipping.Parcel{Address: address, Currency: q.Currency, Subtotal: goods}
	for _, line := range q.Lines {
		if line.variant.RequiresShipping {
			parcel.Items = append(parcel.Items, shipping.Item{VariantID: line.VariantID, SKU: line.SKU, Quantity: line.Quantity, WeightGrams: line.variant.WeightGrams})
		}
	}

	for _, id := range slices.Sorted(maps.Keys(providers)) {
		rates, err := providers[id].Rates(ctx, parcel)
		if err != nil {
			return err
		}

		for _, rate := range rates {
			rate.ID = id + ":" + rate.ID
			q.ShippingRates = append(q.ShippingRates, rate)
		}
	}

	return nil
}

func (q *Quote) addTax(ctx context.Context, address models.Address) error {
	if address.Country == "" || len(q.Lines) == 0 {
		return nil
	}

	sale := tax.Sale{
		Address: address, Currency: q.Currency, Shipping: q.ShippingTotal, Included: q.TaxesIncluded, Delivered: q.NeedsShipping, Exempt: q.terms.TaxExempt(),
	}
	for _, line := range q.Lines {
		sale.Lines = append(sale.Lines, tax.Line{
			ID: line.ID, VariantID: line.VariantID, SKU: line.SKU, Code: line.taxCode,
			Amount: line.amount(), Quantity: line.Quantity, Taxable: line.variant.Taxable,
		})
	}

	result, err := q.taxesOn(ctx, sale)
	if err != nil || result == nil {
		return err
	}

	q.shippingTaxes, q.TaxTotal = result.Shipping, tax.Sum(result.Shipping)
	for i, taxes := range result.Lines {
		q.Lines[i].taxes, q.Lines[i].Tax = taxes, tax.Sum(taxes)
		q.TaxTotal += q.Lines[i].Tax
	}

	return nil
}

// taxesOn asks the store's tax provider, or uses its fixed rates. The result is
// nil when there is no telling what the tax is.
func (q *Quote) taxesOn(ctx context.Context, sale tax.Sale) (*tax.Result, error) {
	provider, info, err := module.From(ctx).Tax(ctx)
	if err != nil {
		return nil, err
	}

	if provider == nil {
		result, err := fixedRates{}.Calculate(ctx, sale)

		return &result, err
	}

	result, err := provider.Calculate(ctx, sale)
	if err == nil && len(result.Lines) != len(sale.Lines) {
		err = errors.New("the tax provider didn't answer for every line")
	}

	switch {
	case err == nil:
		q.taxProvider, q.taxReference = info.ID, result.Reference

		return &result, nil
	case errors.Is(err, tax.ErrIncomplete):
		q.TaxPending = true

		return nil, nil
	case errors.Is(err, tax.ErrAddress):
		q.TaxPending = true
		q.problem("address.postal_code", "We can't find this address. Check the postal code, the city and the state.")

		return nil, nil
	case ctx.Err() != nil:
		return nil, ctx.Err()
	}

	slog.ErrorContext(ctx, "the tax could not be worked out", "module", info.ID, "error", err)

	// Without rates of its own, the store would charge no tax and still owe it...
	if known, err := model.Query[models.TaxRate]().Exists(ctx); err != nil || !known && !sale.Exempt {
		q.TaxPending = true
		q.problem("tax", "We can't work out the tax right now. Try again in a few minutes.")

		return nil, err
	}

	q.taxProvider, q.taxEstimated = info.ID, true
	result, err = fixedRates{}.Calculate(ctx, sale)

	return &result, err
}

type fixedRates struct{}

func (fixedRates) Calculate(ctx context.Context, sale tax.Sale) (tax.Result, error) {
	rates, err := model.Query[models.TaxRate]().WhereEq("country", sale.Address.Country).
		WhereIn("region", []string{"", strings.ToUpper(sale.Address.Region)}).Get(ctx)
	if err != nil {
		return tax.Result{}, err
	}

	result := tax.Result{Lines: make([][]tax.Tax, len(sale.Lines))}
	if sale.Exempt {
		return result, nil
	}

	var onShipping []models.TaxRate
	for _, rate := range rates {
		if rate.AppliesToShipping {
			onShipping = append(onShipping, rate)
		}
	}

	for i, line := range sale.Lines {
		if line.Taxable {
			result.Lines[i] = taxAt(rates, line.Amount, sale.Included)
		}
	}

	if sale.Shipping > 0 {
		result.Shipping = taxAt(onShipping, sale.Shipping, sale.Included)
	}

	return result, nil
}

// taxAt works out the tax on an amount, or the tax that is in it already.
func taxAt(rates []models.TaxRate, amount int64, included bool) []tax.Tax {
	ppms, sum := make([]int64, len(rates)), int64(0)
	for i, rate := range rates {
		ppms[i] = rate.RatePPM
		sum += rate.RatePPM
	}

	inside := money.Share(money.MulDiv(amount, sum, 1_000_000+sum), ppms)

	var taxes []tax.Tax
	for i, rate := range rates {
		place := rate.Country
		if rate.Region != "" {
			place += "-" + rate.Region
		}

		due := inside[i]
		if !included {
			due = money.MulDiv(amount, rate.RatePPM, 1_000_000)
		}

		taxes = append(taxes, tax.Tax{Name: rate.Name, Jurisdiction: place, RatePPM: &rate.RatePPM, Amount: due})
	}

	return taxes
}
