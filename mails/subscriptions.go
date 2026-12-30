package mails

import (
	"context"
	"encoding/json"

	"go.laravel.com/date"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/subscriptions"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Subscription is an email about orders that place themselves.
type Subscription struct {
	Store        string
	URL          string
	Title        string
	Text         string
	Action       string
	Subscription models.Subscription
	// Total is what the next order comes to, or empty while that isn't known.
	Total string
	// Lines are what is in the next order, for the emails that show it.
	Lines []subscriptions.Line

	from sender
	// pictures has those of the lines, by their ID.
	pictures map[int64]string
}

func (m Subscription) Build() mail.Message {
	return m.from.sign(mail.Message{Subject: m.Title, View: "mails.subscription", Data: m})
}

// Money writes an amount in the subscription's currency.
func (m Subscription) Money(amount int64) string {
	return money.Show(amount, m.Subscription.Currency)
}

// Items is what is in the next order.
func (m Subscription) Items() []Line {
	items := make([]Line, len(m.Lines))
	for i, line := range m.Lines {
		items[i] = Line{
			Title: line.Title, Variant: line.VariantTitle, Quantity: line.Quantity, Details: asked(line.Properties),
			Total: m.Money(line.Total()), ImageURL: m.pictures[line.ID],
		}
	}

	return items
}

// Amounts is what the next order comes to, if that is known.
func (m Subscription) Amounts() []Amount {
	if m.Total == "" {
		return nil
	}

	label := "Total with delivery and tax"
	if m.Subscription.TaxesIncluded {
		label = "Total with delivery"
	}

	return []Amount{{Label: label, Amount: m.Total, Strong: true}}
}

// Next is the day of the next order.
func (m Subscription) Next() string { return subscriptions.Day(m.Subscription.NextAt) }

func sendSubscription(ctx context.Context, event outbox.Event) error {
	var notice subscriptions.Notice
	if err := json.Unmarshal(event.Data, &notice); err != nil {
		return err
	}

	s, err := model.Query[models.Subscription]().With("items.variant.product").Find(ctx, notice.SubscriptionID)
	if err != nil {
		return err
	}

	if ctx, err = store.On(ctx, s.StoreID); err != nil {
		return err
	}

	shop := store.From(ctx)
	message := Subscription{Store: shop.Name, from: sender{shop}, URL: subscriptions.URL(ctx, s), Subscription: s, Action: "Manage your subscription"}

	// Things may have moved on while the mail server was away...
	if !message.describe(notice.Kind) {
		return nil
	}

	if len(message.Lines) > 0 {
		if notice.Kind == subscriptions.Upcoming && s.NextAt.Before(date.Now(ctx)) {
			return nil
		}

		total, known, err := subscriptions.Estimate(ctx, s)
		if err != nil {
			return err
		}
		if known {
			message.Total = message.Money(total)
		}

		variants := make([]int64, len(s.Items))
		for i, item := range s.Items {
			variants[i] = item.VariantID
		}
		found, err := picturesOf(ctx, variants)
		if err != nil {
			return err
		}
		message.pictures = map[int64]string{}
		for _, item := range s.Items {
			message.pictures[item.ID] = found[item.VariantID]
		}
	}

	return mail.To(mail.Addr(s.Email)).Send(ctx, message)
}

// describe writes what a kind of notice says. It returns false when that isn't
// true anymore.
func (m *Subscription) describe(kind string) bool {
	s := m.Subscription
	active := s.Status == models.SubscriptionActive

	switch kind {
	case subscriptions.Started:
		m.Title, m.Lines = "Your subscription has started", subscriptions.Lines(s)
		m.Text = "You'll get this order " + s.Interval().String() + ", and we'll charge your card each time, until you cancel. The next one is on " + m.Next() + "."

		return active
	case subscriptions.Upcoming:
		m.Title, m.Lines = "Your next order is on "+m.Next(), subscriptions.Lines(s)
		m.Text = "We'll charge your card that day. If you'd like to skip it, change it, or cancel, do that before then."

		return active
	case subscriptions.Declined:
		m.Title, m.Action = "Your card didn't go through", "Use another card"
		m.Text = "We tried to charge your card for your subscription, but it was declined, so you haven't paid anything."
		if s.TryAt != nil {
			m.Text += " We'll try again on " + subscriptions.Day(*s.TryAt) + ". If you've got a new card, you can give it to us now."
		}

		return active && s.Trouble == models.TroubleCard
	case subscriptions.Stopped:
		m.Title, m.Action = "We paused your subscription", "Use another card"
		m.Text = "Your card was declined a few times, so we've stopped trying. Give us another card, and your subscription picks up where it left off."

		return s.Status == models.SubscriptionPaused && s.Trouble == models.TroubleCard
	case subscriptions.Delayed:
		m.Title = "Your next order is running late"
		m.Text = "Here's why: " + s.Problem + " We haven't charged you. We'll check again every day, and send your order as soon as we can."

		return active && s.Trouble == models.TroubleGoods
	case subscriptions.Paused:
		m.Title, m.Text = "Your subscription is paused", "You won't get any orders, and we won't charge you, until you resume it."

		return s.Status == models.SubscriptionPaused
	case subscriptions.Resumed:
		m.Title, m.Lines = "Your subscription is back on", subscriptions.Lines(s)
		m.Text = "Your next order is on " + m.Next() + ", and we'll charge your card that day."

		return active
	case subscriptions.Skipped:
		m.Title = "We'll skip your next order"
		m.Text = "You won't be charged for it. The one after that is on " + m.Next() + "."

		return active
	case subscriptions.Canceled:
		m.Title, m.Action = "Your subscription is canceled", "See your subscription"
		m.Text = "You won't get any more orders from it, and we won't charge your card for it again. Orders that you've already paid for still come."

		return true
	case subscriptions.Card:
		m.Title = "Your subscription has a new card"
		m.Text = "From now on, we'll charge this one: " + s.CardLabel + ". If you didn't change it, let us know right away."

		return true
	case subscriptions.Address:
		m.Title = "Your subscription has a new address"
		m.Text = "Your next orders go to " + s.Address.V.Address1 + ", " + s.Address.V.City + ". If you didn't change it, let us know right away."

		return true
	}

	return false
}
