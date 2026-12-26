// Package subscriptions places the orders that customers get again and again,
// and pays for them with the cards that they left.
package subscriptions

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Problem is why something can't be done with a subscription.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// What an email to the customer is about.
const (
	Started  = "started"
	Upcoming = "upcoming"
	Declined = "declined"
	// Stopped is for a card that was declined too often.
	Stopped  = "stopped"
	Delayed  = "delayed"
	Paused   = "paused"
	Resumed  = "resumed"
	Skipped  = "skipped"
	Canceled = "canceled"
	Card     = "card"
	Address  = "address"
)

// Notice asks for an email to the customer.
type Notice struct {
	SubscriptionID int64  `json:"subscription_id"`
	Kind           string `json:"kind"`
}

// URL is the page where a customer looks after their subscription.
func URL(ctx context.Context, s models.Subscription) string {
	return store.From(ctx).URL + "/subscriptions/" + s.Token
}

// Start begins the subscriptions in an order that was paid, one for each plan.
// Repeating it does nothing.
func Start(ctx context.Context, orderID int64) error {
	order, err := model.Query[models.Order]().With("items", "payments").Find(ctx, orderID)
	if err != nil {
		return err
	}

	groups, ids := map[int64][]models.OrderItem{}, []int64{}
	for _, item := range order.Items {
		if item.Plan == nil || item.VariantID == nil {
			continue
		}

		id := item.Plan.V.ID
		if groups[id] == nil {
			ids = append(ids, id)
		}
		groups[id] = append(groups[id], item)
	}

	if len(ids) == 0 || order.CustomerID == nil || order.PaidAt == nil || order.Status == models.OrderCanceled {
		return nil
	}

	if known, err := model.Query[models.Subscription]().WhereEq("order_id", order.ID).Exists(ctx); err != nil || known {
		return err
	}

	if ctx, err = store.On(ctx, order.StoreID); err != nil {
		return err
	}

	provider, card, err := cardOf(ctx, order)
	if err != nil {
		return err
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		for _, id := range ids {
			if err := start(ctx, order, groups[id], provider, card); err != nil {
				return err
			}
		}

		return nil
	})
	// The same event can be handled twice at once...
	if db.IsUniqueViolation(err) {
		return nil
	}

	return err
}

// cardOf finds the card that an order was paid with.
func cardOf(ctx context.Context, order models.Order) (string, payment.Card, error) {
	for _, paid := range order.Payments {
		if paid.Status != string(payment.Paid) {
			continue
		}

		provider, _ := module.From(ctx).Payment(paid.Provider)
		if keeper, ok := provider.(payment.Keeper); ok {
			card, err := keeper.Kept(ctx, paid.Ref)

			return paid.Provider, card, err
		}
	}

	return "", payment.Card{}, fmt.Errorf("order %s has a subscription, but no card to pay for it", order.Number)
}

func start(ctx context.Context, order models.Order, items []models.OrderItem, provider string, card payment.Card) error {
	plan := items[0].Plan.V

	s := models.Subscription{
		StoreID: order.StoreID, Token: rand.Text(), CustomerID: *order.CustomerID, OrderID: order.ID, SubscriptionPlanID: plan.ID,
		Email: order.Email, Status: models.SubscriptionActive, Unit: plan.Unit, Count: plan.Count, Currency: order.Currency, TaxesIncluded: order.TaxesIncluded,
		ShippingRateID: order.ShippingRateID, Provider: provider, Card: card.Ref, CardLabel: card.Label,
		AnchorAt: *order.PaidAt, NextAt: plan.Next(*order.PaidAt, *order.PaidAt),
	}
	if order.ShippingAddress != nil {
		s.Address = *order.ShippingAddress
	}

	if err := model.Create(ctx, &s); err != nil {
		return err
	}

	for _, item := range items {
		err := model.Create(ctx, &models.SubscriptionItem{
			SubscriptionID: s.ID, VariantID: *item.VariantID, Quantity: item.Quantity, Price: item.Price, Properties: item.Properties,
		})
		if err != nil {
			return err
		}
	}

	return tell(ctx, s, nil, "Started with order "+order.Number+".", Started)
}

// tell adds a line to the history, and emails the customer when there is a kind
// of notice.
func tell(ctx context.Context, s models.Subscription, userID *int64, body, notice string) error {
	if err := model.Create(ctx, &models.SubscriptionEvent{SubscriptionID: s.ID, UserID: userID, Body: body}); err != nil || notice == "" {
		return err
	}

	return outbox.Publish(ctx, outbox.SubscriptionNotice, Notice{s.ID, notice})
}

func lock(ctx context.Context, id int64) (models.Subscription, error) {
	return model.Query[models.Subscription]().LockForUpdate().Find(ctx, id)
}

// change edits a subscription that hasn't been canceled. The user is nil when
// the customer does it.
func change(ctx context.Context, id int64, edit func(ctx context.Context, s models.Subscription) error) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		s, err := lock(ctx, id)
		if err != nil {
			return err
		}

		if s.Status == models.SubscriptionCanceled {
			return &Problem{"subscription", "This subscription is canceled already."}
		}

		return edit(ctx, s)
	})
}

// by says who did something in the history.
func by(userID *int64, what string) string {
	if userID == nil {
		return what + " by the customer."
	}

	return what + "."
}

// cleared adds what a subscription without problems looks like.
func cleared(values db.Values) db.Values {
	values["try_at"], values["attempts"], values["trouble"], values["problem"] = nil, 0, "", ""

	return values
}

// charging reports whether an order is being paid for right now. Until that
// ends, nobody may change when Slate looks at the subscription again.
func charging(ctx context.Context, id int64) (bool, error) {
	order, _, err := checkout.PendingRenewal(ctx, id)

	return order != nil, err
}

// Pause keeps a subscription from placing orders until someone resumes it.
func Pause(ctx context.Context, id int64, userID *int64) error {
	return change(ctx, id, func(ctx context.Context, s models.Subscription) error {
		if s.Status != models.SubscriptionActive {
			return nil
		}

		busy, err := charging(ctx, id)
		if err != nil {
			return err
		}

		values := db.Values{"status": models.SubscriptionPaused}
		if !busy {
			values = cleared(values)
		}
		if err := model.Update(ctx, &s, values); err != nil {
			return err
		}

		return tell(ctx, s, userID, by(userID, "Paused"), Paused)
	})
}

// Resume goes on with the next date of the usual rhythm.
func Resume(ctx context.Context, id int64, userID *int64) error {
	return change(ctx, id, func(ctx context.Context, s models.Subscription) error {
		if s.Status != models.SubscriptionPaused {
			return nil
		}

		busy, err := charging(ctx, id)
		if err != nil {
			return err
		}

		values := db.Values{"status": models.SubscriptionActive}
		if !busy {
			values = cleared(values)
			if now := date.Now(ctx); !s.NextAt.After(now) {
				values["next_at"] = s.Interval().Next(s.AnchorAt, now)
			}
		}
		if err := model.Update(ctx, &s, values); err != nil {
			return err
		}

		return tell(ctx, s, userID, by(userID, "Resumed"), Resumed)
	})
}

// Skip leaves out the next order.
func Skip(ctx context.Context, id int64, userID *int64) error {
	return change(ctx, id, func(ctx context.Context, s models.Subscription) error {
		if s.Status != models.SubscriptionActive {
			return &Problem{"subscription", "This subscription is paused, so there's nothing to skip."}
		}

		if busy, err := charging(ctx, id); err != nil {
			return err
		} else if busy {
			return &Problem{"subscription", "The next order is being placed right now, so it can't be skipped anymore."}
		}

		skipped, later := s.NextAt, s.NextAt
		if now := date.Now(ctx); now.After(later) {
			later = now
		}

		if err := model.Update(ctx, &s, cleared(db.Values{"next_at": s.Interval().Next(s.AnchorAt, later)})); err != nil {
			return err
		}

		return tell(ctx, s, userID, by(userID, "The order of "+Day(skipped)+" was skipped"), Skipped)
	})
}

// Cancel ends a subscription for good.
func Cancel(ctx context.Context, id int64, userID *int64) error {
	return change(ctx, id, func(ctx context.Context, s models.Subscription) error {
		values := db.Values{"status": models.SubscriptionCanceled, "canceled_at": date.Now(ctx), "card_session": "", "attempts": 0, "trouble": "", "problem": ""}
		if err := model.Update(ctx, &s, values); err != nil {
			return err
		}

		return tell(ctx, s, userID, by(userID, "Canceled"), Canceled)
	})
}

// SetAddress sends the next orders somewhere else.
func SetAddress(ctx context.Context, id int64, address models.Address, userID *int64) error {
	return change(ctx, id, func(ctx context.Context, s models.Subscription) error {
		if s.Address.V == address {
			return nil
		}

		values := db.Values{"address": db.NewJSON(address)}
		if s.Trouble == models.TroubleGoods {
			values["try_at"] = date.Now(ctx)
		}
		if err := model.Update(ctx, &s, values); err != nil {
			return err
		}

		quote, err := checkout.PriceRenewal(ctx, s)
		if err != nil {
			return err
		}

		for _, p := range quote.Problems {
			if field, ok := strings.CutPrefix(p.Field, "shipping_address."); ok {
				return &Problem{"address." + field, p.Message}
			}
			if strings.HasPrefix(p.Field, "address.") {
				return &Problem{p.Field, p.Message}
			}
		}

		return tell(ctx, s, userID, by(userID, "The address was changed"), Address)
	})
}

// cardWindow is how long a page where the customer gives a card stays open.
const cardWindow = 25 * time.Hour

// AskCard returns the page where the customer gives another card.
func AskCard(ctx context.Context, s models.Subscription) (string, error) {
	if s.Status == models.SubscriptionCanceled {
		return "", &Problem{"card", "This subscription is canceled, so it doesn't need a card."}
	}

	options, err := checkout.Providers(ctx, true)
	if err != nil {
		return "", err
	}

	for _, option := range options {
		if option.ID != s.Provider {
			continue
		}

		page := URL(ctx, s)
		session, err := option.Provider.(payment.Keeper).AskCard(ctx, payment.CardRequest{
			Key: "card-" + rand.Text(), Card: s.Card, Currency: s.Currency, ReturnURL: page, CancelURL: page,
		})
		if err != nil {
			return "", errors.Join(&Problem{"card", "We couldn't reach the payment service. Please try again in a moment."}, err)
		}

		return session.URL, model.Update(ctx, &s, db.Values{"card_session": session.Ref, "card_asked_at": date.Now(ctx)})
	}

	return "", &Problem{"card", "This store can't change cards right now. Get in touch with us, and we'll help you."}
}

// FinishCard takes over the card that a customer gave, if they did. An order
// that waited for it is tried again right away.
func FinishCard(ctx context.Context, s models.Subscription) error {
	if s.CardSession == "" || s.CardAskedAt == nil {
		return nil
	}

	provider, _ := module.From(ctx).Payment(s.Provider)
	keeper, ok := provider.(payment.Keeper)
	if !ok {
		return nil
	}

	card, err := keeper.Kept(ctx, s.CardSession)

	over := date.Now(ctx).Sub(*s.CardAskedAt) > cardWindow
	if card.Ref == "" {
		if over {
			return model.Update(ctx, &s, db.Values{"card_session": ""})
		}

		return err
	}

	session := s.CardSession

	return change(ctx, s.ID, func(ctx context.Context, s models.Subscription) error {
		if s.CardSession != session {
			return nil
		}

		values := db.Values{"card": card.Ref, "card_label": card.Label, "card_session": ""}
		busy, err := charging(ctx, s.ID)
		if err != nil {
			return err
		}
		if s.Trouble == models.TroubleCard && !busy {
			values["status"], values["try_at"], values["attempts"] = models.SubscriptionActive, date.Now(ctx), 0
			values["trouble"], values["problem"] = "", ""
		}
		if err := model.Update(ctx, &s, values); err != nil {
			return err
		}

		return tell(ctx, s, nil, "The customer changed their card. It's now: "+card.Label+".", Card)
	})
}

// CatchCards looks for cards whose customers didn't come back to Slate after
// they gave them.
func CatchCards(ctx context.Context) error {
	asked, err := model.Query[models.Subscription]().WhereNe("card_session", "").WhereNe("status", models.SubscriptionCanceled).
		OrderBy("card_asked_at").Limit(100).Get(ctx)

	failures := []error{err}
	for _, s := range asked {
		ctx, err := store.On(ctx, s.StoreID)
		if err == nil {
			err = FinishCard(ctx, s)
		}
		failures = append(failures, err)
	}

	return errors.Join(failures...)
}

// Day writes a date for people.
func Day(at time.Time) string { return at.Format("January 2, 2006") }

// Line is one thing that a subscription sends, for the pages that show it.
type Line struct {
	ID           int64             `json:"id"`
	ProductID    int64             `json:"product_id"`
	Title        string            `json:"title"`
	VariantTitle string            `json:"variant_title"`
	Quantity     int64             `json:"quantity"`
	Price        int64             `json:"price"`
	Properties   models.Properties `json:"properties"`
}

func (l Line) Total() int64 { return l.Price * l.Quantity }

// Lines needs the subscription's items with their variant and product.
func Lines(s models.Subscription) []Line {
	lines := make([]Line, len(s.Items))
	for i, item := range s.Items {
		lines[i] = Line{
			ID: item.ID, ProductID: item.Variant.ProductID, Title: item.Variant.Product.Title,
			Quantity: item.Quantity, Price: item.Price, Properties: item.Properties.V,
		}
		if len(item.Variant.Product.Options.V) > 0 {
			lines[i].VariantTitle = item.Variant.Title
		}
	}

	return lines
}

// Link leads to the page of a subscription.
type Link struct {
	Every  string    `json:"every"`
	NextAt time.Time `json:"next_at"`
	URL    string    `json:"url"`
}

// Of lists the subscriptions that an order started, or the one that placed it.
func Of(ctx context.Context, order models.Order) ([]Link, error) {
	found, err := model.Query[models.Subscription]().WhereRaw("(order_id = ? or id = ?)", order.ID, order.SubscriptionID).OrderBy("id").Get(ctx)

	links := []Link{}
	for _, s := range found {
		links = append(links, Link{s.Interval().String(), s.NextAt, URL(ctx, s)})
	}

	return links, err
}
