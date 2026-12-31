// Package pricing decides what a buyer pays for a variant. Everything that
// shows or charges a price for someone asks it.
package pricing

import (
	"context"
	"fmt"
	"slices"

	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/wholesale"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Terms is what a buyer pays, and how much they have to order. The zero value
// is for anyone who pays the usual prices.
type Terms struct {
	// Company is the business account of the buyer, or nil.
	Company *models.Company

	// lists come in the order that they change prices, the buyer's own one last.
	lists []list
}

type list struct {
	models.PriceList

	prices map[int64][]models.PriceListPrice
	rules  map[int64]models.PriceListRule
}

// after is what a price becomes with the list's percentage.
func (l list) after(price int64) int64 { return price - money.MulDiv(price, l.PercentOff, 10_000) }

// For looks up the terms of a customer for some variants, in the store that ctx
// is about. The customer is nil when nobody is signed in. A business account's
// own price list goes before the store's. It only counts while the wholesale
// module is on.
func For(ctx context.Context, customerID *int64, variantIDs []int64) (Terms, error) {
	listID := store.From(ctx).PriceListID

	var company *models.Company
	if customerID != nil {
		customer, err := model.Query[models.Customer]().With("company").Find(ctx, *customerID)
		if err != nil {
			return Terms{}, err
		}

		if customer.Company != nil {
			on, err := module.Enabled(ctx, wholesale.ID)
			if err != nil {
				return Terms{}, err
			}

			if on {
				company = customer.Company
			}
		}

		if company != nil && company.PriceListID != nil {
			listID = company.PriceListID
		}
	}

	if listID == nil {
		return Terms{Company: company}, nil
	}

	terms, err := ForList(ctx, *listID, variantIDs)
	terms.Company = company

	return terms, err
}

// ForList looks up what everyone with a price list pays.
func ForList(ctx context.Context, listID int64, variantIDs []int64) (Terms, error) {
	own, err := model.Query[models.PriceList]().With("based_on").Find(ctx, listID)
	if err != nil {
		return Terms{}, err
	}

	ids, terms := []int64{own.ID}, Terms{}
	if own.BasedOn != nil {
		ids = append(ids, own.BasedOn.ID)
		terms.lists = append(terms.lists, list{PriceList: *own.BasedOn})
	}
	terms.lists = append(terms.lists, list{PriceList: own})

	if len(variantIDs) == 0 {
		return terms, nil
	}

	prices, err := model.Query[models.PriceListPrice]().WhereIn("price_list_id", ids).WhereIn("variant_id", variantIDs).OrderBy("quantity").Get(ctx)
	if err != nil {
		return terms, err
	}

	rules, err := model.Query[models.PriceListRule]().WhereIn("price_list_id", ids).WhereIn("variant_id", variantIDs).Get(ctx)

	for i := range terms.lists {
		l := &terms.lists[i]
		l.prices, l.rules = map[int64][]models.PriceListPrice{}, map[int64]models.PriceListRule{}

		for _, p := range prices {
			if p.PriceListID == l.ID {
				l.prices[p.VariantID] = append(l.prices[p.VariantID], p)
			}
		}
		for _, r := range rules {
			if r.PriceListID == l.ID {
				l.rules[r.VariantID] = r
			}
		}
	}

	return terms, err
}

// Own reports whether the buyer has prices of their own.
func (t Terms) Own() bool { return len(t.lists) > 0 }

// own is the buyer's list. Without one it changes nothing.
func (t Terms) own() list {
	if len(t.lists) == 0 {
		return list{PriceList: models.PriceList{AllowsDiscounts: true}}
	}

	return t.lists[len(t.lists)-1]
}

// Price is what one unit costs when buying a quantity.
func (t Terms) Price(variant models.Variant, quantity int64) int64 {
	price := variant.Price

	for _, l := range t.lists {
		price = l.after(price)
		for _, p := range l.prices[variant.ID] {
			if quantity >= p.Quantity {
				price = p.Price
			}
		}
	}

	return price
}

// SQL is what one unit of the variant v costs. Adding 4999 rounds it the way
// that Price does, where half a cent goes to the discount.
func (t Terms) SQL() string {
	price := "v.price"
	for _, l := range t.lists {
		price = fmt.Sprintf(`coalesce((select p.price from price_list_prices p where p.price_list_id = %d and p.variant_id = v.id and p.quantity = 1),
			(%s * (10000 - %d) + 4999) / 10000)`, l.ID, price, l.PercentOff)
	}

	return price
}

// Within is a condition for a variant v that the buyer can get for at most a
// price each, also when that takes buying more of them.
func (t Terms) Within(highest int64) string {
	fits := fmt.Sprintf("%s <= %d", t.SQL(), highest)
	if t.Own() {
		fits += fmt.Sprintf(" or exists (select 1 from price_list_prices p where p.price_list_id = %d and p.variant_id = v.id and p.price <= %d)", t.own().ID, highest)
	}

	return "(" + fits + ")"
}

// Otherwise is what one unit would cost if the buyer's list didn't set a price
// for the variant.
func (t Terms) Otherwise(variant models.Variant, quantity int64) int64 {
	if len(t.lists) == 0 {
		return variant.Price
	}

	return t.own().after(Terms{lists: t.lists[:len(t.lists)-1]}.Price(variant, quantity))
}

// Tier is a price that starts at a quantity.
type Tier struct {
	Quantity int64 `json:"quantity"`
	Price    int64 `json:"price"`
}

// Tiers lists the prices of a variant. The first one is for the smallest
// quantity that the buyer can order.
func (t Terms) Tiers(variant models.Variant) []Tier {
	least, _ := t.Quantities(variant.ID)
	starts := []int64{least}

	for _, l := range t.lists {
		for _, p := range l.prices[variant.ID] {
			if p.Quantity > least {
				starts = append(starts, p.Quantity)
			}
		}
	}

	slices.Sort(starts)

	tiers := []Tier{}
	for _, quantity := range starts {
		price := t.Price(variant, quantity)
		if len(tiers) == 0 || tiers[len(tiers)-1].Price != price {
			tiers = append(tiers, Tier{quantity, price})
		}
	}

	return tiers
}

// Quantities says how many of a variant the buyer has to order at least, in
// whole cases, and how many are in a case.
func (t Terms) Quantities(variantID int64) (minimum, inCase int64) {
	for _, l := range slices.Backward(t.lists) {
		if rule, ok := l.rules[variantID]; ok {
			inCase = rule.CaseQuantity

			return (rule.MinimumQuantity + inCase - 1) / inCase * inCase, inCase
		}
	}

	return 1, 1
}

// Check says why a quantity can't be ordered, to follow the product's name, or
// returns nothing.
func (t Terms) Check(variantID, quantity int64) string {
	minimum, inCase := t.Quantities(variantID)

	switch {
	case quantity%inCase != 0:
		below := quantity / inCase * inCase
		if below < minimum {
			return fmt.Sprintf("comes in cases of %d. Order %d or more.", inCase, minimum)
		}

		return fmt.Sprintf("comes in cases of %d. Order %d or %d.", inCase, below, below+inCase)
	case quantity < minimum:
		return fmt.Sprintf("has a minimum of %d.", minimum)
	}

	return ""
}

// MinimumOrder is the least that the items of an order have to come to.
func (t Terms) MinimumOrder() int64 { return t.own().MinimumOrder }

// AllowsDiscounts reports whether discount codes work for the buyer.
func (t Terms) AllowsDiscounts() bool { return t.own().AllowsDiscounts }

// TaxExempt reports whether the buyer pays no sales tax.
func (t Terms) TaxExempt() bool { return t.Company != nil && t.Company.TaxExempt }
