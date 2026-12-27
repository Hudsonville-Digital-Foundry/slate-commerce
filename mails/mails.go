// Package mails holds the emails that shoppers and staff get.
package mails

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/alerts"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/subscriptions"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// sender is the store that an email comes from.
type sender struct{ store *store.Store }

func (s sender) sign(message mail.Message) mail.Message {
	message.From, message.ReplyTo = s.store.Sender, s.store.ReplyTo

	return message
}

// Order is an email about an order.
type Order struct {
	Store       string
	from        sender
	URL         string
	Order       models.Order
	Fulfillment *models.Fulfillment
	Refunded    string
	// AsCredit says that the refund is store credit.
	AsCredit  bool
	Downloads []models.Download
	// ManageURL is where the customer looks after the subscription that placed
	// the order, or empty.
	ManageURL string
	// Reminder is true when they got an email about this order before.
	Reminder bool

	subject string
	view    string
}

func (m Order) Build() mail.Message {
	return m.from.sign(mail.Message{Subject: m.subject, View: m.view, Data: m})
}

// Money writes an amount in the order's currency.
func (m Order) Money(amount int64) string {
	return money.Format(amount, m.Order.Currency)
}

// Due is the day that the order has to be paid by, or empty when that is now.
func (m Order) Due() string {
	if m.Order.DueAt == nil || !m.Order.DueAt.After(m.Order.PlacedAt) {
		return ""
	}

	return m.Order.DueAt.Format("January 2, 2006")
}

// DownloadURL is where the customer gets one of the files.
func (m Order) DownloadURL(download models.Download) string {
	return checkout.DownloadURL(m.URL, download)
}

// Ships reports whether anything in the order has to be delivered.
func (m Order) Ships() bool {
	return slices.ContainsFunc(m.Order.Items, func(i models.OrderItem) bool { return i.RequiresShipping })
}

// Sent lists what is in the parcel, with how many of each.
func (m Order) Sent() []models.OrderItem {
	var sent []models.OrderItem

	for _, f := range m.Fulfillment.Items {
		if at := slices.IndexFunc(m.Order.Items, func(i models.OrderItem) bool { return i.ID == f.OrderItemID }); at >= 0 {
			item := m.Order.Items[at]
			item.Quantity = f.Quantity
			sent = append(sent, item)
		}
	}

	return sent
}

// SignIn is an email with the code that signs a customer in.
type SignIn struct {
	Store   string
	from    sender
	Code    string
	Minutes int
}

func NewSignIn(from *store.Store, code string, minutes int) SignIn {
	return SignIn{Store: from.Name, Code: code, Minutes: minutes, from: sender{from}}
}

func (m SignIn) Build() mail.Message {
	return m.from.sign(mail.Message{Subject: m.Code + " is your code for " + m.Store, View: "mails.sign-in", Data: m})
}

// Package sends emails when something happens that people should know of.
type Package struct{}

func (Package) Register(app *laravel.Registrar) error {
	laravel.Builder[outbox.Registry](app).Subscribe(outbox.Subscriber{
		Name:   "emails",
		Topics: []string{outbox.OrderPaid, outbox.OrderFulfilled, outbox.OrderRefunded},
		Handle: send,
	})
	laravel.Builder[outbox.Registry](app).Subscribe(outbox.Subscriber{
		Name:   "repair-emails",
		Topics: []string{outbox.RepairReceived, outbox.RepairEstimated, outbox.RepairReady},
		Handle: sendRepair,
	})
	laravel.Builder[outbox.Registry](app).Subscribe(outbox.Subscriber{
		Name:   "subscription-emails",
		Topics: []string{outbox.SubscriptionNotice},
		Handle: sendSubscription,
	})
	laravel.Builder[outbox.Registry](app).Subscribe(outbox.Subscriber{
		Name:   "application-emails",
		Topics: []string{outbox.ApplicationReceived, outbox.ApplicationDecided},
		Handle: sendApplication,
	})

	laravel.Builder[outbox.Registry](app).Subscribe(outbox.Subscriber{
		Name:   "terms-emails",
		Topics: []string{outbox.OrderOwed},
		Handle: send,
	})

	laravel.Builder[outbox.Registry](app).Subscribe(outbox.Subscriber{
		Name:   "ticket-emails",
		Topics: []string{outbox.BookingConfirmed, outbox.BookingMoved, outbox.BookingCanceled},
		Handle: sendTickets,
	})
	laravel.Builder[outbox.Registry](app).Subscribe(outbox.Subscriber{
		Name:   "staff-emails",
		Topics: []string{outbox.StaffInvited, outbox.StaffPasswordAsked},
		Handle: sendStaffLink,
	})
	laravel.Builder[outbox.Registry](app).Subscribe(outbox.Subscriber{
		Name:   "report-emails",
		Topics: []string{outbox.ReportDue},
		Handle: sendReport,
	})
	laravel.Builder[outbox.Registry](app).Subscribe(outbox.Subscriber{
		Name:   "low-stock",
		Topics: []string{outbox.InventoryChanged},
		Active: alerts.StockWatched,
		Handle: alerts.WatchStock,
	})
	laravel.Builder[outbox.Registry](app).AddSource(outbox.Source{Prefix: "alert:", Listening: alerts.Listening, Handle: sendAlert})

	return nil
}

func send(ctx context.Context, event outbox.Event) error {
	var data struct {
		OrderID       int64  `json:"order_id"`
		FulfillmentID int64  `json:"fulfillment_id"`
		Amount        int64  `json:"amount"`
		Currency      string `json:"currency"`
		Reminder      bool   `json:"reminder"`
		AsCredit      bool   `json:"as_credit"`
	}
	if err := json.Unmarshal(event.Data, &data); err != nil {
		return err
	}

	order, err := model.Query[models.Order]().With("items.components").Find(ctx, data.OrderID)
	if err != nil {
		return err
	}

	if order.Email == "" || order.Source != models.SourceOnline {
		return nil
	}

	if ctx, err = store.On(ctx, order.StoreID); err != nil {
		return err
	}

	shop := store.From(ctx)
	message := Order{Store: shop.Name, from: sender{shop}, URL: checkout.OrderURL(ctx, order), Order: order}

	switch event.Topic {
	case outbox.OrderOwed:
		// They may have paid while the email waited to be sent...
		if !order.Owed() {
			return nil
		}

		message.Reminder = data.Reminder
		message.subject, message.view = fmt.Sprintf("Order %s is confirmed", order.Number), "mails.order-owed"
		if data.Reminder {
			message.subject = fmt.Sprintf("Order %s hasn't been paid yet", order.Number)
		}
	case outbox.OrderPaid:
		if message.Downloads, err = orders.Downloads(ctx, order); err != nil {
			return err
		}

		if order.SubscriptionID != nil {
			subscription, err := model.Find[models.Subscription](ctx, *order.SubscriptionID)
			if err != nil {
				return err
			}
			message.ManageURL = subscriptions.URL(ctx, subscription)
		}

		message.subject, message.view = fmt.Sprintf("Order %s is confirmed", order.Number), "mails.order-paid"
		if order.DueAt != nil {
			message.subject = fmt.Sprintf("We received your payment for order %s", order.Number)
		}
	case outbox.OrderFulfilled:
		fulfillment, err := model.Query[models.Fulfillment]().With("items").Find(ctx, data.FulfillmentID)
		if err != nil {
			return err
		}

		message.Fulfillment = &fulfillment
		message.subject, message.view = fmt.Sprintf("Order %s is on its way", order.Number), "mails.order-fulfilled"
	case outbox.OrderRefunded:
		message.Refunded, message.AsCredit = money.Format(data.Amount, data.Currency), data.AsCredit
		message.subject, message.view = fmt.Sprintf("Refund for order %s", order.Number), "mails.order-refunded"
	}

	return mail.To(mail.Addr(order.Email)).Send(ctx, message)
}
