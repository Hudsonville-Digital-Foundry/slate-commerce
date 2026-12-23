package shopify

import (
	"cmp"
	"context"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

type order struct {
	ID, LegacyResourceID, Name                       string
	Test                                             bool
	CreatedAt, ProcessedAt, UpdatedAt                time.Time
	CancelledAt                                      *time.Time
	DisplayFinancialStatus, DisplayFulfillmentStatus string
	CurrencyCode, Email, Phone, Note                 string
	DiscountCodes                                    []string
	App, RetailLocation                              *struct{ Name string }
	ShippingLine                                     *struct{ Title string }
	ShippingAddress, BillingAddress                  *address
	TotalPriceSet, TotalTaxSet, TotalDiscountsSet    amount
	TotalShippingPriceSet, TotalRefundedSet          amount
	LineItems                                        struct {
		PageInfo page
		Nodes    []line
	}
}

type line struct {
	ID, Title, VariantTitle, SKU                   string
	Quantity, CurrentQuantity, UnfulfilledQuantity int64
	RequiresShipping                               bool
	Variant                                        *struct{ ID string }
	OriginalUnitPriceSet                           amount
	DiscountAllocations                            []struct{ AllocatedAmountSet amount }
	TaxLines                                       []struct{ PriceSet amount }
}

type amount struct {
	ShopMoney struct{ Amount string }
}

func (a amount) in(currency string) int64 {
	return connector.ParseAmount(connector.Money(a.ShopMoney.Amount, currency))
}

type address struct {
	FirstName, LastName, Company, Address1, Address2, City, ProvinceCode, Zip, CountryCodeV2, Phone string
}

// Eight orders with ten lines each stay below what one query may cost. Longer
// orders are completed one by one.
const (
	money       = ` { shopMoney { amount } }`
	addressPart = ` { firstName lastName company address1 address2 city provinceCode zip countryCodeV2 phone }`
	lineFields  = `
		id title variantTitle sku quantity currentQuantity unfulfilledQuantity requiresShipping variant { id }
		originalUnitPriceSet` + money + ` discountAllocations { allocatedAmountSet` + money + ` } taxLines { priceSet` + money + ` }`
	orderFields = `
		id legacyResourceId name test createdAt processedAt updatedAt cancelledAt displayFinancialStatus displayFulfillmentStatus
		currencyCode email phone note discountCodes app { name } retailLocation { name } shippingLine { title }
		shippingAddress` + addressPart + ` billingAddress` + addressPart + `
		totalPriceSet` + money + ` totalTaxSet` + money + ` totalDiscountsSet` + money + ` totalShippingPriceSet` + money + ` totalRefundedSet` + money + `
		lineItems(first: 10) { pageInfo { hasNextPage endCursor } nodes {` + lineFields + ` } }`
)

func (c *client) ReadOrders(ctx context.Context, since time.Time, yield func([]connector.Order) error) error {
	filter := ""
	if !since.IsZero() {
		filter = "updated_at:>='" + since.UTC().Format(time.RFC3339) + "'"
	}

	host, err := c.host()
	if err != nil {
		return err
	}

	for after := (*string)(nil); ; {
		var found struct {
			Orders *struct {
				PageInfo page
				Nodes    []order
			}
		}

		gaps, err := c.partly(ctx, `
			query ($after: String, $filter: String) {
				orders(first: 8, after: $after, query: $filter, sortKey: UPDATED_AT) { pageInfo { hasNextPage endCursor } nodes {`+orderFields+` } }
			}`, vars{"after": after, "filter": filter}, &found)
		if err != nil {
			return err
		}

		if found.Orders == nil {
			return &connector.Problem{Message: "Shopify doesn't let this app read orders. Give it the scope read_orders and access to protected customer data. Shopify says: " + strings.Join(gaps, " ")}
		}

		orders := make([]connector.Order, 0, len(found.Orders.Nodes))
		for _, o := range found.Orders.Nodes {
			if err := c.completeLines(ctx, &o); err != nil {
				return err
			}

			if !o.Test {
				orders = append(orders, describeOrder(o, host))
			}
		}

		if err := yield(orders); err != nil {
			return err
		}

		if after = &found.Orders.PageInfo.EndCursor; !found.Orders.PageInfo.HasNextPage {
			return nil
		}
	}
}

func (c *client) completeLines(ctx context.Context, o *order) error {
	for o.LineItems.PageInfo.HasNextPage {
		var more struct{ Order *order }

		err := c.query(ctx, `
			query ($id: ID!, $after: String) {
				order(id: $id) { lineItems(first: 75, after: $after) { pageInfo { hasNextPage endCursor } nodes {`+lineFields+` } } }
			}`, vars{"id": o.ID, "after": o.LineItems.PageInfo.EndCursor}, &more)
		if err != nil || more.Order == nil {
			return err
		}

		o.LineItems.Nodes = append(o.LineItems.Nodes, more.Order.LineItems.Nodes...)
		o.LineItems.PageInfo = more.Order.LineItems.PageInfo
	}

	return nil
}

func describeOrder(o order, host string) connector.Order {
	in := o.CurrencyCode

	described := connector.Order{
		ID: cmp.Or(o.LegacyResourceID, path.Base(o.ID)), Number: o.Name, Place: place(o),
		Updated: o.UpdatedAt, Placed: o.ProcessedAt, Canceled: o.CancelledAt,
		Currency: in, Discount: o.TotalDiscountsSet.in(in), Shipping: o.TotalShippingPriceSet.in(in), Tax: o.TotalTaxSet.in(in),
		Total: o.TotalPriceSet.in(in), Refunded: o.TotalRefundedSet.in(in),
		Email: o.Email, Note: o.Note,
		ImportedAs: o.Name, Created: o.CreatedAt,
	}
	described.URL, _ = url.JoinPath(host, "admin/orders", described.ID)

	if o.ShippingLine != nil {
		described.ShippingMethod = o.ShippingLine.Title
	}

	for _, code := range o.DiscountCodes {
		described.Discounts = append(described.Discounts, connector.Discount{Code: code})
	}
	if len(described.Discounts) == 1 {
		described.Discounts[0].Amount = described.Discount
	}

	described.Address = describeAddress(cmp.Or(o.ShippingAddress, o.BillingAddress))
	if billing := describeAddress(o.BillingAddress); billing != described.Address {
		described.Billing = billing
	}
	described.Address.Phone = cmp.Or(described.Address.Phone, o.Phone)

	switch o.DisplayFinancialStatus {
	case "PAID", "PARTIALLY_REFUNDED", "REFUNDED":
		described.Paid, described.PaidAt = true, &o.ProcessedAt
	case "VOIDED", "EXPIRED":
		described.Canceled = cmp.Or(o.CancelledAt, &o.UpdatedAt)
	}

	for _, l := range o.LineItems.Nodes {
		item := connector.OrderItem{
			ID: path.Base(l.ID), Title: l.Title, VariantTitle: l.VariantTitle, SKU: l.SKU, Price: l.OriginalUnitPriceSet.in(in), Quantity: l.Quantity,
			Shippable: l.RequiresShipping, Removed: l.Quantity - l.CurrentQuantity, Fulfilled: l.CurrentQuantity - l.UnfulfilledQuantity,
		}
		if l.Variant != nil {
			item.VariantID = l.Variant.ID
		}

		// What was refunded after it was sent isn't part of the current
		// quantity either...
		if o.DisplayFulfillmentStatus == "FULFILLED" || o.DisplayFulfillmentStatus == "FULFILLMENT_NOT_REQUIRED" {
			item.Fulfilled, item.Removed = item.Quantity, 0
		}

		for _, d := range l.DiscountAllocations {
			item.Discount += d.AllocatedAmountSet.in(in)
		}
		for _, t := range l.TaxLines {
			item.Tax += t.PriceSet.in(in)
		}
		item.Total = item.Price*item.Quantity - item.Discount

		described.Items = append(described.Items, item)
	}

	return described
}

func describeAddress(a *address) connector.Address {
	if a == nil {
		return connector.Address{}
	}

	return connector.Address{
		FirstName: a.FirstName, LastName: a.LastName, Company: a.Company, Address1: a.Address1, Address2: a.Address2,
		City: a.City, Region: a.ProvinceCode, PostalCode: a.Zip, Country: a.CountryCodeV2, Phone: a.Phone,
	}
}

// place says where an order was made, such as "Online Store" or "Point of
// Sale, Main Street".
func place(o order) string {
	var parts []string
	if o.App != nil {
		parts = append(parts, o.App.Name)
	}
	if o.RetailLocation != nil {
		parts = append(parts, o.RetailLocation.Name)
	}

	return strings.Join(parts, ", ")
}
