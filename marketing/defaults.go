package marketing

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// defaults are the flows that a store starts with. They are off until staff
// switch them on.
var defaults = []struct {
	kind  string
	steps []models.MarketingFlowStep
}{
	{models.FlowAbandonedCart, []models.MarketingFlowStep{
		{
			DelayMinutes: 60, Subject: "You left something in your cart", PreviewText: "We saved it for you.", Heading: "Still thinking it over?",
			Body: "We saved your cart, so you can pick up where you left off.", Button: "Go to checkout",
		},
		{
			DelayMinutes: day, Subject: "Your cart is still here", PreviewText: "Pick up where you left off.", Heading: "Your cart is waiting",
			Body: "Everything you picked is still in your cart. We can't set items aside, so they may sell out.", Button: "Go to checkout",
		},
	}},
	{models.FlowWelcome, []models.MarketingFlowStep{{
		Subject: "Thanks for signing up", PreviewText: "Good to have you here.", Heading: "Good to have you here",
		Body:   "Hi {first_name|there},\n\nThanks for signing up. You'll be among the first to hear about new products and offers.",
		Button: "Visit the shop", ShowsProducts: true,
	}}},
	{models.FlowAfterPurchase, []models.MarketingFlowStep{{
		DelayMinutes: 10 * day, Subject: "How is your order?", PreviewText: "And a few things you might like.", Heading: "Thank you for your order",
		Body:   "Hi {first_name|there},\n\nWe hope that you're happy with what you bought. If anything isn't right, reply to this email and we'll help.",
		Button: "Visit the shop", ShowsProducts: true,
	}}},
	{models.FlowReviewRequest, []models.MarketingFlowStep{{
		DelayMinutes: 14 * day, Subject: "What do you think of your order?", PreviewText: "Your review helps other shoppers choose.", Heading: "What do you think?",
		Body:   "Hi {first_name|there},\n\nYou've had some time with your order now. Would you tell other shoppers what you think of it? It only takes a minute.",
		Button: "Write a review",
	}}},
	{models.FlowWinBack, []models.MarketingFlowStep{{
		DelayMinutes: 60 * day, Subject: "It's been a while", PreviewText: "See what's new in the shop.", Heading: "It's been a while",
		Body:   "Hi {first_name|there},\n\nThere is more in the shop since your last order. Here is what others like right now.",
		Button: "See what's new", ShowsProducts: true,
	}}},
	{models.FlowBackInStock, []models.MarketingFlowStep{{
		Subject: "{product} is back in stock", PreviewText: "You asked us to tell you.", Heading: "It's back",
		Body:   "You asked us to tell you when {product} is back in stock. It is now, but we can't set one aside for you.",
		Button: "Go to the product",
	}}},
	{models.FlowBirthday, []models.MarketingFlowStep{{
		Subject: "Happy birthday, {first_name|and many more}!", PreviewText: "From all of us.", Heading: "Happy birthday!",
		Body:   "Hi {first_name|there},\n\nAll of us wish you a very happy birthday. We hope to see you soon.",
		Button: "Visit the shop", ShowsProducts: true,
	}}},
	{models.FlowNewCopy, []models.MarketingFlowStep{{
		Subject: "{product} just came in", PreviewText: "You asked us to tell you.", Heading: "We have one",
		Body:   "You asked us to tell you when we get this one. {product} is in the shop now. We can't set it aside for you, so it goes to whoever buys it first.",
		Button: "Take a look",
	}}},
}

// Flows lists the flows of the store that ctx is about, and makes the ones that
// it doesn't have yet.
func Flows(ctx context.Context) ([]models.MarketingFlow, error) {
	storeID := store.From(ctx).ID
	mine := func() ([]models.MarketingFlow, error) {
		return model.Query[models.MarketingFlow]().WhereEq("store_id", storeID).OrderBy("id").Get(ctx)
	}

	found, err := mine()
	if err != nil || len(found) >= len(defaults) {
		return found, err
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		for _, flow := range defaults {
			made, added, err := model.FirstOrCreate[models.MarketingFlow](ctx,
				db.Values{"store_id": storeID, "kind": flow.kind}, db.Values{"audience": models.AudienceSubscribers})
			if err != nil {
				return err
			}
			if !added {
				continue
			}

			for _, step := range flow.steps {
				step.MarketingFlowID = made.ID
				if err := model.Create(ctx, &step); err != nil {
					return err
				}
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return mine()
}
