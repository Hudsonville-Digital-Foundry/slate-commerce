package mails

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Sample is an email about an order that nobody placed, to show staff what
// their customers get. It has products of the store, if there are any.
func Sample(ctx context.Context, email string) (Order, error) {
	shop := store.From(ctx)
	order := models.Order{
		Number: "1001", Currency: shop.Currency, FulfillmentStatus: models.Unfulfilled, PlacedAt: date.Now(ctx),
		ShippingMethod: "Standard", ShippingTotal: 800,
		ShippingAddress: &db.JSON[models.Address]{V: models.Address{
			FirstName: "Robin", LastName: "Baker", Address1: "123 Main St", City: "Hudsonville", Region: "MI", PostalCode: "49426", Country: "US",
		}},
	}

	products, err := models.OnSale(shop.ID).With("variants").OrderByDesc("id").Limit(2).Get(ctx)
	if err != nil {
		return Order{}, err
	}
	for i, product := range products {
		if len(product.Variants) == 0 {
			continue
		}
		variant := product.Variants[0]
		item := models.OrderItem{Title: product.Title, VariantID: &variant.ID, Price: variant.Price, Quantity: int64(2 - i)}
		if len(product.Options.V) > 0 {
			item.VariantTitle = variant.Title
		}
		order.Items = append(order.Items, item)
	}
	if len(order.Items) == 0 {
		order.Items = []models.OrderItem{{Title: "Coffee mug", VariantTitle: "Blue", Price: 1800, Quantity: 2}}
	}
	for i := range order.Items {
		item := &order.Items[i]
		item.ID, item.RequiresShipping = int64(i+1), true
		order.Subtotal += item.Price * item.Quantity
	}
	order.Total = order.Subtotal + order.ShippingTotal

	message, err := newOrder(ctx, order)
	if err != nil {
		return message, err
	}
	message.URL = shop.SiteURL

	switch email {
	case models.EmailOrderSent:
		message.Fulfillment = &models.Fulfillment{TrackingCompany: "USPS", TrackingNumber: "9400 1000 0000 0000 0000 00", TrackingURL: shop.SiteURL}
		for _, item := range order.Items {
			message.Fulfillment.Items = append(message.Fulfillment.Items, models.FulfillmentItem{OrderItemID: item.ID, Quantity: item.Quantity})
		}
		err = message.sent(ctx)
	case models.EmailOrderRefunded:
		err = message.refunded(ctx, order.Items[0].Price, shop.Currency, false)
	default:
		err = message.paid(ctx)
	}

	return message, err
}

// AsTest tells it apart from an email about a real order.
func (m Order) AsTest() Order {
	m.subject = "Test: " + m.subject

	return m
}
