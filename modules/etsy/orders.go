package etsy

import (
	"cmp"
	"context"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

const receiptPage = 100

// receipt is what Etsy calls an order.
type receipt struct {
	ID         int64  `json:"receipt_id"`
	Status     string `json:"status"`
	Paid       bool   `json:"is_paid"`
	Shipped    bool   `json:"is_shipped"`
	Created    int64  `json:"created_timestamp"`
	Updated    int64  `json:"updated_timestamp"`
	Name       string `json:"name"`
	Line1      string `json:"first_line"`
	Line2      string `json:"second_line"`
	City       string `json:"city"`
	Region     string `json:"state"`
	PostalCode string `json:"zip"`
	Country    string `json:"country_iso"`
	Email      string `json:"buyer_email"`
	Message    string `json:"message_from_buyer"`
	Gift       string `json:"gift_message"`

	Total    amount `json:"grandtotal"`
	Subtotal amount `json:"subtotal"`
	Shipping amount `json:"total_shipping_cost"`
	Tax      amount `json:"total_tax_cost"`
	VAT      amount `json:"total_vat_cost"`
	Discount amount `json:"discount_amt"`
	Wrapping amount `json:"gift_wrap_price"`

	Refunds []struct {
		Amount amount `json:"amount"`
	} `json:"refunds"`
	Transactions []transaction `json:"transactions"`
}

type transaction struct {
	ID        int64  `json:"transaction_id"`
	ListingID int64  `json:"listing_id"`
	Title     string `json:"title"`
	SKU       string `json:"sku"`
	Quantity  int64  `json:"quantity"`
	Price     amount `json:"price"`
	Digital   bool   `json:"is_digital"`
	Paid      *int64 `json:"paid_timestamp"`
	Shipped   *int64 `json:"shipped_timestamp"`
	Method    string `json:"shipping_method"`
	Upgrade   string `json:"shipping_upgrade"`

	Variations []struct {
		Value string `json:"formatted_value"`
	} `json:"variations"`
}

func (r receipt) is(status string) bool { return strings.EqualFold(r.Status, status) }

// receipts passes on the orders that changed since a moment, those that changed
// first come first. An order that changes in the meantime moves to the end, so
// each page starts where the last one ended instead of counting them.
func (c *client) receipts(ctx context.Context, since time.Time, yield func([]receipt) error) error {
	shop, err := c.shop(ctx)
	if err != nil {
		return err
	}

	from, offset := int64(0), 0
	if !since.IsZero() {
		from = since.Unix()
	}
	seen := map[[2]int64]bool{}

	for {
		query := url.Values{
			"limit": {strconv.Itoa(receiptPage)}, "offset": {strconv.Itoa(offset)}, "sort_on": {"updated"}, "sort_order": {"asc"}, "legacy": {"false"},
		}
		if from > 0 {
			query.Set("min_last_modified", strconv.FormatInt(from, 10))
		}

		var page struct {
			Results []receipt `json:"results"`
		}
		if err := c.do(ctx, call{path: shop + "/receipts", query: query}, &page); err != nil {
			return err
		}

		found := []receipt{}
		for _, r := range page.Results {
			if key := [2]int64{r.ID, r.Updated}; !seen[key] {
				seen[key] = true
				found = append(found, r)
			}
		}

		if len(found) > 0 {
			if err := yield(found); err != nil {
				return err
			}
		}

		if len(page.Results) < receiptPage {
			return nil
		}

		// Etsy doesn't say whether the moment itself is included...
		if last := page.Results[len(page.Results)-1].Updated - 1; last > from {
			from, offset = last, 0
		} else {
			offset += receiptPage
		}
	}
}

func (c *client) ReadOrders(ctx context.Context, since time.Time, yield func([]connector.Order) error) error {
	return explain(c.receipts(ctx, since, func(receipts []receipt) error {
		described := make([]connector.Order, len(receipts))
		for i, r := range receipts {
			described[i] = c.describeOrder(r)
		}

		return yield(described)
	}))
}

func (c *client) describeOrder(r receipt) connector.Order {
	currency := cmp.Or(r.Total.Currency, c.account.Currency)
	in := func(a amount) int64 {
		return connector.ParseAmount(connector.Money(big.NewRat(a.Amount, max(a.Divisor, 1)).FloatString(6), currency))
	}
	at := func(seconds int64) time.Time { return time.Unix(seconds, 0).UTC() }

	canceled := r.is("canceled")

	o := connector.Order{
		ID: strconv.FormatInt(r.ID, 10), Number: strconv.FormatInt(r.ID, 10), URL: "https://www.etsy.com/your/orders/sold?order_id=" + strconv.FormatInt(r.ID, 10),
		Updated: at(r.Updated), Placed: at(r.Created), Created: at(r.Created), Paid: r.Paid,
		Currency: currency, Discount: in(r.Discount), Shipping: in(r.Shipping), Tax: in(r.Tax), Total: in(r.Total), Email: r.Email,
	}

	// In some countries the VAT is a part of the prices already...
	if vat := in(r.VAT); vat > 0 && o.Total-in(r.Subtotal)-o.Shipping-in(r.Wrapping) == o.Tax+vat {
		o.Tax += vat
	}

	for _, refund := range r.Refunds {
		o.Refunded += in(refund.Amount)
	}
	if r.is("fully refunded") {
		o.Refunded = o.Total
	}
	if canceled {
		o.Canceled = &o.Updated
	}

	notes := []string{}
	if note := strings.TrimSpace(r.Message); note != "" {
		notes = append(notes, note)
	}
	if gift := strings.TrimSpace(r.Gift); gift != "" {
		notes = append(notes, "Gift message: "+gift)
	}
	o.Note = strings.Join(notes, "\n\n")

	first, last, _ := strings.Cut(strings.TrimSpace(r.Name), " ")
	o.Address = connector.Address{
		FirstName: first, LastName: last, Address1: r.Line1, Address2: r.Line2, City: r.City, Region: r.Region, PostalCode: r.PostalCode, Country: r.Country,
	}

	for _, t := range r.Transactions {
		if t.Quantity < 1 {
			continue
		}

		if t.Paid != nil && o.PaidAt == nil && r.Paid {
			paid := at(*t.Paid)
			o.PaidAt = &paid
		}
		o.ShippingMethod = cmp.Or(o.ShippingMethod, t.Upgrade, t.Method)

		options := []string{}
		for _, v := range t.Variations {
			options = append(options, v.Value)
		}

		item := connector.OrderItem{
			ID: strconv.FormatInt(t.ID, 10), VariantID: t.SKU, SKU: t.SKU, Title: t.Title, VariantTitle: strings.Join(options, " / "), Shippable: !t.Digital,
			Price: in(t.Price), Quantity: t.Quantity, Total: in(t.Price) * t.Quantity,
		}

		if t.Shipped != nil || r.Shipped {
			item.Fulfilled = t.Quantity
		} else if canceled {
			item.Removed = t.Quantity
		}

		o.Items = append(o.Items, item)
	}

	if wrapping := in(r.Wrapping); wrapping > 0 {
		o.Items = append(o.Items, connector.OrderItem{ID: "gift-wrap", Title: "Gift wrapping", Price: wrapping, Quantity: 1, Total: wrapping, Fulfilled: min(1, boolean(r.Shipped))})
	}

	return o
}

func boolean(is bool) int64 {
	if is {
		return 1
	}

	return 0
}
