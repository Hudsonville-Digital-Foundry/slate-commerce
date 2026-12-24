package ebay

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

const (
	orderPage = 200
	// window is how much time to ask about at once, and history how far back
	// eBay remembers orders.
	window     = 30 * 24 * time.Hour
	history    = 2*365*24*time.Hour - 48*time.Hour
	timeForm   = "2006-01-02T15:04:05.000Z"
	isCanceled = "CANCELED"
)

type address struct {
	Line1      string `json:"addressLine1"`
	Line2      string `json:"addressLine2"`
	City       string `json:"city"`
	Region     string `json:"stateOrProvince"`
	PostalCode string `json:"postalCode"`
	Country    string `json:"countryCode"`
}

type sale struct {
	ID       string    `json:"orderId"`
	Created  time.Time `json:"creationDate"`
	Modified time.Time `json:"lastModifiedDate"`
	Payment  string    `json:"orderPaymentStatus"`
	Cancel   struct {
		State string     `json:"cancelState"`
		At    *time.Time `json:"cancelledDate"`
	} `json:"cancelStatus"`
	Buyer struct {
		Username string `json:"username"`
	} `json:"buyer"`
	Notes   string `json:"buyerCheckoutNotes"`
	Pricing struct {
		Discount         amount `json:"priceDiscount"`
		Delivery         amount `json:"deliveryCost"`
		DeliveryDiscount amount `json:"deliveryDiscount"`
		Tax              amount `json:"tax"`
		Total            amount `json:"total"`
	} `json:"pricingSummary"`
	Payments struct {
		Payments []struct {
			At *time.Time `json:"paymentDate"`
		} `json:"payments"`
		Refunds []struct {
			Amount amount `json:"amount"`
			Status string `json:"refundStatus"`
		} `json:"refunds"`
	} `json:"paymentSummary"`
	Instructions []struct {
		Step struct {
			Service string `json:"shippingServiceCode"`
			To      struct {
				Name    string `json:"fullName"`
				Company string `json:"companyName"`
				Email   string `json:"email"`
				Phone   struct {
					Number string `json:"phoneNumber"`
				} `json:"primaryPhone"`
				Address address `json:"contactAddress"`
			} `json:"shipTo"`
		} `json:"shippingStep"`
	} `json:"fulfillmentStartInstructions"`
	Lines []saleLine `json:"lineItems"`
}

type saleLine struct {
	ID       string `json:"lineItemId"`
	SKU      string `json:"sku"`
	Title    string `json:"title"`
	Quantity int64  `json:"quantity"`
	// Cost and Discounted are for all units.
	Cost       amount  `json:"lineItemCost"`
	Discounted *amount `json:"discountedLineItemCost"`
	Status     string  `json:"lineItemFulfillmentStatus"`
	Taxes      []struct {
		Amount amount `json:"amount"`
	} `json:"taxes"`
	Variation []struct {
		Value string `json:"value"`
	} `json:"variationAspects"`
}

// orders passes on the orders whose date is after a moment, those that changed
// first come first. eBay doesn't say in which order it lists them, so a window
// is only passed on once it is complete.
func (c *client) orders(ctx context.Context, by string, since time.Time, yield func([]sale) error) error {
	now := date.Now(ctx)
	if oldest := now.Add(-history); since.Before(oldest) {
		since = oldest
	}

	for from := since; from.Before(now); from = from.Add(window) {
		to := from.Add(window)
		if to.After(now) {
			to = now
		}

		found, err := c.ordersBetween(ctx, by, from, to)
		if err != nil {
			return err
		}

		slices.SortStableFunc(found, func(a, b sale) int { return a.Modified.Compare(b.Modified) })

		if len(found) > 0 {
			if err := yield(found); err != nil {
				return err
			}
		}
	}

	return nil
}

func (c *client) ordersBetween(ctx context.Context, by string, from, to time.Time) ([]sale, error) {
	query := url.Values{
		"filter": {by + ":[" + from.UTC().Format(timeForm) + ".." + to.UTC().Format(timeForm) + "]"}, "limit": {strconv.Itoa(orderPage)},
	}

	for range attempts {
		found, known, whole := []sale{}, map[string]bool{}, false

		for offset := 0; ; offset += orderPage {
			query.Set("offset", strconv.Itoa(offset))

			var page struct {
				Total  int    `json:"total"`
				Orders []sale `json:"orders"`
			}
			if err := c.do(ctx, call{path: "/sell/fulfillment/v1/order", query: query}, &page); err != nil {
				return nil, err
			}

			for _, order := range page.Orders {
				if !known[order.ID] {
					known[order.ID] = true
					found = append(found, order)
				}
			}

			if len(page.Orders) == 0 || offset+orderPage >= page.Total {
				whole = len(found) >= page.Total

				break
			}
		}

		// An order that changes in the meantime leaves the window, and moves the
		// others up a place, so that one could be skipped...
		if whole {
			return found, nil
		}
	}

	return nil, errors.New("eBay's orders kept changing while they were read, so this will be tried again later")
}

// ordered counts how many of an item were ordered since a moment.
func (c *client) ordered(ctx context.Context, sku string, since time.Time) (int64, error) {
	units := int64(0)

	err := c.orders(ctx, "creationdate", since, func(orders []sale) error {
		for _, order := range orders {
			for _, line := range order.Lines {
				if line.SKU == sku && order.Cancel.State != isCanceled {
					units += line.Quantity
				}
			}
		}

		return nil
	})

	return units, err
}

func (c *client) ReadOrders(ctx context.Context, since time.Time, yield func([]connector.Order) error) error {
	return explain(c.orders(ctx, "lastmodifieddate", since, func(orders []sale) error {
		for page := range slices.Chunk(orders, 50) {
			described := make([]connector.Order, len(page))
			for i, order := range page {
				described[i] = c.describeOrder(order)
			}

			if err := yield(described); err != nil {
				return err
			}
		}

		return nil
	}))
}

func in(a amount, currency string) int64 {
	return connector.ParseAmount(connector.Money(a.Value, cmp.Or(a.Currency, currency)))
}

func (c *client) describeOrder(o sale) connector.Order {
	currency := cmp.Or(o.Pricing.Total.Currency, c.account.Currency)
	shipping, canceled := in(o.Pricing.Delivery, currency)+in(o.Pricing.DeliveryDiscount, currency), o.Cancel.State == isCanceled

	described := connector.Order{
		ID: o.ID, Number: o.ID, URL: c.orderURL(o.ID), Updated: o.Modified, Placed: o.Created, Created: o.Created,
		Currency: currency, Discount: -in(o.Pricing.Discount, currency), Shipping: shipping, Tax: in(o.Pricing.Tax, currency), Total: in(o.Pricing.Total, currency),
		Buyer: o.Buyer.Username, Note: o.Notes,
	}

	switch o.Payment {
	case "PAID", "PARTIALLY_REFUNDED", "FULLY_REFUNDED":
		described.Paid = true
		if len(o.Payments.Payments) > 0 {
			described.PaidAt = o.Payments.Payments[0].At
		}
	}

	for _, refund := range o.Payments.Refunds {
		if refund.Status != "FAILED" {
			described.Refunded += in(refund.Amount, currency)
		}
	}
	if o.Payment == "FULLY_REFUNDED" {
		described.Refunded = described.Total
	}

	if canceled {
		described.Canceled = cmp.Or(o.Cancel.At, &o.Modified)
	}

	if len(o.Instructions) > 0 {
		step := o.Instructions[0].Step
		first, last, _ := strings.Cut(strings.TrimSpace(step.To.Name), " ")

		described.ShippingMethod, described.Email = readable(step.Service), step.To.Email
		described.Address = connector.Address{
			FirstName: first, LastName: last, Company: step.To.Company, Phone: step.To.Phone.Number,
			Address1: step.To.Address.Line1, Address2: step.To.Address.Line2, City: step.To.Address.City, Region: step.To.Address.Region,
			PostalCode: step.To.Address.PostalCode, Country: step.To.Address.Country,
		}
	}

	for _, line := range o.Lines {
		if line.Quantity < 1 {
			continue
		}

		before := in(line.Cost, currency)
		after := before
		if line.Discounted != nil {
			after = in(*line.Discounted, currency)
		}

		names, tax := []string{}, int64(0)
		for _, aspect := range line.Variation {
			names = append(names, aspect.Value)
		}
		for _, t := range line.Taxes {
			tax += in(t.Amount, currency)
		}

		item := connector.OrderItem{
			ID: line.ID, VariantID: line.SKU, SKU: line.SKU, Title: line.Title, VariantTitle: strings.Join(names, " / "), Shippable: true,
			Price: before / line.Quantity, Quantity: line.Quantity, Discount: before - after, Tax: tax, Total: after,
		}

		if line.Status == "FULFILLED" {
			item.Fulfilled = line.Quantity
		} else if canceled {
			item.Removed = line.Quantity
		}

		described.Items = append(described.Items, item)
	}

	return described
}

func (c *client) orderURL(id string) string {
	host := "www." + c.marketplace().site
	if c.testing() {
		host = "www.sandbox.ebay.com"
	}

	return "https://" + host + "/mesh/ord/details?orderid=" + url.QueryEscape(id)
}

var (
	acronyms = regexp.MustCompile(`([A-Z]+)([A-Z][a-z])`)
	words    = regexp.MustCompile(`([a-z])([A-Z])`)
)

// readable makes a name of a code such as USPSGroundAdvantage.
func readable(code string) string {
	return words.ReplaceAllString(acronyms.ReplaceAllString(code, "$1 $2"), "$1 $2")
}
