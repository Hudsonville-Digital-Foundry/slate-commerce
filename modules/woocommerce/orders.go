package woocommerce

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/woocommerce"
)

const (
	orderPage = 100
	timeForm  = "2006-01-02T15:04:05"
)

// ReadOrders starts each page at the last change it saw. With numbered pages,
// an order that changes in the meantime would push another one out of sight.
func (c *client) ReadOrders(ctx context.Context, since time.Time, yield func([]connector.Order) error) error {
	base, err := c.api.Base()
	if err != nil {
		return err
	}
	site := strings.TrimSuffix(base, "/wp-json/wc/v3")

	last, page := since, 1

	for {
		query := url.Values{
			"orderby": {"modified"}, "order": {"asc"}, "status": {"any"}, "per_page": {strconv.Itoa(orderPage)}, "page": {strconv.Itoa(page)},
		}
		if !last.IsZero() {
			// Orders changed in the same second may be on both sides of a page...
			query.Set("modified_after", last.Add(-time.Second).UTC().Format(timeForm))
			query.Set("dates_are_gmt", "true")
		}

		var found []woocommerce.Order
		if _, err := c.api.Do(ctx, http.MethodGet, "/orders", query, nil, &found); err != nil {
			return err
		}

		orders := make([]connector.Order, 0, len(found))
		newest := last

		for _, o := range found {
			changed := moment(cmp.Or(o.DateModifiedGMT, o.DateCreatedGMT))
			if changed == nil {
				return errors.New("WooCommerce sent order " + o.Number + " without a date")
			}
			newest = *changed

			// A checkout that someone hasn't finished yet...
			if o.Status == "checkout-draft" || o.Status == "auto-draft" {
				continue
			}

			orders = append(orders, c.describeOrder(o, site, *changed))
		}

		if err := yield(orders); err != nil {
			return err
		}

		if len(found) < orderPage {
			return nil
		}

		if page++; newest.After(last) {
			last, page = newest, 1
		}
	}
}

func moment(text string) *time.Time {
	parsed, err := time.Parse(timeForm, text)
	if err != nil {
		return nil
	}

	return &parsed
}

func (c *client) describeOrder(o woocommerce.Order, site string, changed time.Time) connector.Order {
	currency := cmp.Or(o.Currency, c.account.Currency)
	in := func(amount string) int64 { return connector.ParseAmount(connector.Money(amount, currency)) }

	id := strconv.FormatInt(o.ID, 10)
	described := connector.Order{
		ID: id, Number: "#" + cmp.Or(o.Number, id), URL: site + "/wp-admin/post.php?action=edit&post=" + id,
		Attempt: o.Status == "failed", Updated: changed, Placed: changed, PaidAt: moment(o.DatePaidGMT),
		Currency: currency, Discount: in(o.DiscountTotal), Shipping: in(o.ShippingTotal), Tax: in(o.TotalTax), Total: in(o.Total),
		Email: o.Billing.Email, Address: ship(o), Billing: bill(o), Note: o.CustomerNote, ImportedAs: "woocommerce:" + id,
	}

	if placed := moment(o.DateCreatedGMT); placed != nil {
		described.Placed = *placed
	}
	described.Created = described.Placed

	if len(o.ShippingLines) > 0 {
		described.ShippingMethod = plain(o.ShippingLines[0].MethodTitle)
	}
	for _, coupon := range o.Coupons {
		described.Discounts = append(described.Discounts, connector.Discount{Code: coupon.Code, Amount: in(coupon.Discount)})
	}

	for _, refund := range o.Refunds {
		described.Refunded -= in(refund.Total)
	}

	switch o.Status {
	case "refunded":
		described.Refunded = described.Total
	case "cancelled", "failed":
		described.Canceled = &changed
	}

	completed := o.Status == "completed"
	described.Paid = completed || described.PaidAt != nil && o.Status != "failed"

	for _, l := range o.Items {
		quantity := int64(l.Quantity)
		if quantity < 1 {
			continue
		}

		before, after := in(l.Subtotal), in(l.Total)
		described.Items = append(described.Items, connector.OrderItem{
			ID: strconv.FormatInt(l.ID, 10), VariantID: strconv.FormatInt(cmp.Or(l.VariationID, l.ProductID), 10), Title: plain(l.Name), SKU: l.SKU, Shippable: true,
			Price: before / quantity, Quantity: quantity, Discount: before - after, Tax: in(l.TotalTax), Total: after,
		})
	}

	// Slate has no fees, so one that was added is something bought, and one
	// that was taken off is a discount...
	for _, fee := range o.Fees {
		amount := in(fee.Total)
		if amount < 0 {
			described.Discount -= amount
			described.Discounts = append(described.Discounts, connector.Discount{Title: cmp.Or(plain(fee.Name), "Fee"), Amount: -amount})

			continue
		}

		described.Items = append(described.Items, connector.OrderItem{
			ID: strconv.FormatInt(fee.ID, 10), Title: cmp.Or(plain(fee.Name), "Fee"), Price: amount, Quantity: 1, Tax: in(fee.TotalTax), Total: amount,
		})
	}

	if completed {
		for i := range described.Items {
			described.Items[i].Fulfilled = described.Items[i].Quantity
		}
	}

	return described
}

// ship is where the order goes, which is the billing address when the customer
// gave no other.
func ship(o woocommerce.Order) connector.Address {
	a := o.Shipping
	if a.Address1 == "" && a.City == "" {
		a = o.Billing
	}

	a.Phone = cmp.Or(a.Phone, o.Billing.Phone)

	return describeAddress(a)
}

// bill is empty when the order goes to the same address.
func bill(o woocommerce.Order) connector.Address {
	if billing := describeAddress(o.Billing); billing != ship(o) {
		return billing
	}

	return connector.Address{}
}

func describeAddress(a woocommerce.Address) connector.Address {
	return connector.Address{
		FirstName: a.FirstName, LastName: a.LastName, Company: a.Company, Address1: a.Address1, Address2: a.Address2,
		City: a.City, Region: a.State, PostalCode: a.Postcode, Country: a.Country, Phone: a.Phone,
	}
}
