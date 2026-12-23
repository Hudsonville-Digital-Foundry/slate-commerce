// Package checkout turns carts into orders.
package checkout

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/shipping"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/tax"
)

// The pictures of what is in the cart are small, also on a sharp screen.
const cartImageWidth = 400

// Quote is what a cart costs, delivered to an address. Prices don't include
// tax; it is added on top.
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
	Total         int64           `json:"total"`
	// Problems says what stops this cart from being ordered.
	Problems []Problem `json:"problems"`

	discount *models.Discount
}

type Line struct {
	VariantID    int64  `json:"variant_id"`
	ProductID    int64  `json:"product_id"`
	Handle       string `json:"handle"`
	Title        string `json:"title"`
	VariantTitle string `json:"variant_title"`
	SKU          string `json:"sku"`
	ImageURL     string `json:"image_url"`
	Price        int64  `json:"price"`
	Quantity     int64  `json:"quantity"`
	Discount     int64  `json:"discount"`
	Tax          int64  `json:"tax"`
	Total        int64  `json:"total"`

	variant models.Variant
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
}

// Price works out what a cart costs now.
func Price(ctx context.Context, cart models.Cart, to Destination) (Quote, error) {
	q := Quote{
		Currency:      store.From(ctx).Currency,
		Lines:         []Line{},
		ShippingRates: []shipping.Rate{},
		Problems:      []Problem{},
	}

	if err := q.addLines(ctx, cart); err != nil {
		return q, err
	}

	if err := q.applyDiscount(ctx, cart.DiscountCode); err != nil {
		return q, err
	}

	if err := q.ship(ctx, to); err != nil {
		return q, err
	}

	if err := q.addTax(ctx, to.Address); err != nil {
		return q, err
	}

	for i := range q.Lines {
		line := &q.Lines[i]
		line.Total = line.amount() + line.Tax
	}

	q.Total = q.Subtotal - q.DiscountTotal + q.ShippingTotal + q.TaxTotal

	return q, nil
}

func (l Line) amount() int64 { return l.Price*l.Quantity - l.Discount }

func (q *Quote) problem(field, message string) {
	q.Problems = append(q.Problems, Problem{field, message})
}

func (q *Quote) addLines(ctx context.Context, cart models.Cart) error {
	items, err := model.Query[models.CartItem]().WhereEq("cart_id", cart.ID).OrderBy("id").
		With("variant.product.images.stored_image", "variant.product.images.video.poster").Get(ctx)
	if err != nil {
		return err
	}

	if len(items) == 0 {
		q.problem("cart", "Your cart is empty.")
	}

	ids := make([]int64, len(items))
	for i, item := range items {
		ids[i] = item.VariantID
	}

	available, err := availableTo(ctx, cart, ids)
	if err != nil {
		return err
	}

	for _, item := range items {
		variant, product := *item.Variant, *item.Variant.Product

		line := Line{
			VariantID: variant.ID,
			ProductID: product.ID,
			Handle:    product.Handle,
			Title:     product.Title,
			SKU:       variant.SKU,
			Price:     variant.Price,
			Quantity:  item.Quantity,
			variant:   variant,
		}

		if len(product.Options.V) > 0 {
			line.VariantTitle = variant.Title
		}

		if pictures := images.Of(product); len(pictures) > 0 {
			first := slices.MinFunc(pictures, func(a, b models.ProductImage) int { return cmp.Compare(a.Position, b.Position) })
			line.ImageURL = images.AtLeast(ctx, first, cartImageWidth)
		}
		if own := product.ImageOf(variant); own != nil {
			line.ImageURL = images.AtLeast(ctx, *own, cartImageWidth)
		}

		left, tracked := available[variant.ID]

		switch {
		case product.Status != models.ProductActive:
			q.problem("cart", product.Title+" is no longer for sale. Remove it to continue.")
		case tracked && left <= 0:
			q.problem("cart", product.Title+" is out of stock. Remove it to continue.")
		case tracked && left < item.Quantity:
			q.problem("cart", "There are only "+strconv.FormatInt(left, 10)+" of "+product.Title+" left.")
		}

		q.NeedsShipping = q.NeedsShipping || variant.RequiresShipping
		q.Subtotal += line.Price * line.Quantity
		q.Lines = append(q.Lines, line)
	}

	return nil
}

func (q *Quote) applyDiscount(ctx context.Context, code string) error {
	if code == "" {
		return nil
	}

	discount, err := model.Query[models.Discount]().WhereEq("code", NormalizeCode(code)).First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return err
	}

	now := date.Now(ctx)

	switch {
	case err != nil, !discount.Active,
		discount.StartsAt != nil && now.Before(*discount.StartsAt),
		discount.EndsAt != nil && !now.Before(*discount.EndsAt):
		q.problem("discount_code", "This discount code isn't valid.")

		return nil
	case discount.UsageLimit != nil && discount.UsedCount >= *discount.UsageLimit:
		q.problem("discount_code", "This discount code has been used up.")

		return nil
	case q.Subtotal < discount.MinimumSubtotal:
		q.problem("discount_code", "This code needs an order of at least "+money.Format(discount.MinimumSubtotal, q.Currency)+".")

		return nil
	}

	switch discount.Kind {
	case models.DiscountPercentage:
		q.DiscountTotal = money.MulDiv(q.Subtotal, min(discount.Value, 10000), 10000)
	case models.DiscountFixedAmount:
		q.DiscountTotal = min(discount.Value, q.Subtotal)
	}

	weights := make([]int64, len(q.Lines))
	for i, line := range q.Lines {
		weights[i] = line.Price * line.Quantity
	}

	for i, share := range money.Share(q.DiscountTotal, weights) {
		q.Lines[i].Discount = share
	}

	q.DiscountCode, q.discount = discount.Code, &discount

	return nil
}

// NormalizeCode lets shoppers type a code in any case.
func NormalizeCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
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

	flat, err := model.Query[models.ShippingRate]().WhereEq("active", true).
		WhereLe("minimum_subtotal", goods).
		WhereRaw("minimum_weight_grams <= ? and (maximum_weight_grams is null or maximum_weight_grams >= ?)", weight, weight).
		OrderBy("amount").OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	for _, rate := range flat {
		if len(rate.Countries.V) == 0 || slices.Contains(rate.Countries.V, to.Address.Country) {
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

	sale := tax.Sale{Address: address, Currency: q.Currency, Shipping: q.ShippingTotal}
	for _, line := range q.Lines {
		sale.Lines = append(sale.Lines, tax.Line{VariantID: line.VariantID, Amount: line.amount(), Taxable: line.variant.Taxable})
	}

	provider, err := module.From(ctx).Tax(ctx)
	if err != nil {
		return err
	}

	if provider == nil {
		provider = fixedRates{}
	}

	result, err := provider.Calculate(ctx, sale)
	if err != nil {
		return err
	}

	if len(result.Lines) != len(q.Lines) {
		return errors.New("the tax provider didn't answer for every line")
	}

	q.TaxTotal = result.Shipping
	for i, amount := range result.Lines {
		q.Lines[i].Tax = amount
		q.TaxTotal += amount
	}

	return nil
}

type fixedRates struct{}

func (fixedRates) Calculate(ctx context.Context, sale tax.Sale) (tax.Result, error) {
	rates, err := model.Query[models.TaxRate]().WhereEq("country", sale.Address.Country).
		WhereIn("region", []string{"", strings.ToUpper(sale.Address.Region)}).Get(ctx)
	if err != nil {
		return tax.Result{}, err
	}

	result := tax.Result{Lines: make([]int64, len(sale.Lines))}

	for _, rate := range rates {
		for i, line := range sale.Lines {
			if line.Taxable {
				result.Lines[i] += money.MulDiv(line.Amount, rate.RatePPM, 1_000_000)
			}
		}

		if rate.AppliesToShipping {
			result.Shipping += money.MulDiv(sale.Shipping, rate.RatePPM, 1_000_000)
		}
	}

	return result, nil
}
