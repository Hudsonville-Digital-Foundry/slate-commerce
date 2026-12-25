package marketing

import (
	"context"

	"go.laravel.com/db"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func cartEmail(ctx context.Context, message models.MarketingMessage) (email Email, unwanted string, err error) {
	if message.Cart == nil {
		return email, "The cart is gone.", nil
	}

	cart := *message.Cart

	if message.MarketingFlow.Audience == models.AudienceSubscribers && !cart.AcceptsMarketing {
		subscribed, err := Subscribed(ctx, message.Email)
		if err != nil || !subscribed {
			return email, notAnymore, err
		}
	}

	bought, err := db.SelectOne[bool](ctx, `
		select exists (select 1 from orders where cart_id = ? and status <> 'canceled')
			or exists (select 1 from orders where email = ? and store_id = ? and paid_at >= ?)`, cart.ID, message.Email, cart.StoreID, cart.UpdatedAt)
	if err != nil {
		return email, "", err
	}
	if bought {
		return email, "They have ordered.", nil
	}

	quote, err := checkout.Price(ctx, cart, checkout.Destination{})
	if err != nil {
		return email, "", err
	}
	for _, problem := range quote.Problems {
		if problem.Field == "cart" {
			return email, "The cart can't be ordered. " + problem.Message, nil
		}
	}

	if email, err = composeFor(ctx, message); err != nil {
		return email, "", err
	}

	for _, line := range quote.Lines {
		email.Lines = append(email.Lines, Line{
			Title: line.Title, VariantTitle: line.VariantTitle, ImageURL: store.From(ctx).Absolute(line.ImageURL),
			Price: line.Price, Quantity: line.Quantity,
		})
	}

	email.Currency = quote.Currency
	email.URL = link(ctx, message) + "/cart"
	email.Code, err = offer(ctx, cart, quote, message.MarketingFlowStep.DiscountCode)

	return email, "", err
}

// offer returns a step's discount code when it works for a cart that has none.
func offer(ctx context.Context, cart models.Cart, quote checkout.Quote, code string) (string, error) {
	if code == "" || quote.DiscountCode != "" {
		return "", nil
	}

	cart.DiscountCode = code
	quote, err := checkout.Price(ctx, cart, checkout.Destination{})

	return quote.DiscountCode, err
}

// followCart returns someone's checkout with the email's discount, or the
// store when their cart is gone.
func followCart(ctx context.Context, message models.MarketingMessage) (string, error) {
	shop := store.From(ctx)
	if message.Cart == nil {
		return shop.SiteURL, nil
	}

	cart := *message.Cart

	if order, err := checkout.CompletedOrder(ctx, cart); err != nil {
		return "", err
	} else if order != nil {
		return checkout.OrderURL(ctx, *order), nil
	}

	if message.MarketingFlowStep != nil && message.MarketingFlowStep.DiscountCode != "" {
		quote, err := checkout.Price(ctx, cart, checkout.Destination{})
		if err != nil {
			return "", err
		}

		code, err := offer(ctx, cart, quote, message.MarketingFlowStep.DiscountCode)
		if err != nil {
			return "", err
		}

		if code != "" {
			if err := checkout.SetDiscount(ctx, cart, code); err != nil {
				return "", err
			}
		}
	}

	return shop.URL + "/checkout/" + cart.Token, nil
}
