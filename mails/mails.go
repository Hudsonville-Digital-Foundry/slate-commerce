// Package mails holds the emails that shoppers and staff get.
package mails

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/alerts"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/branding"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/subscriptions"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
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
	Store string
	from  sender
	URL   string
	// Heading and Message are the store's own words, or Slate's heading.
	Heading     string
	Message     string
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

	// pictures has the pictures of the variants in the order.
	pictures map[int64]string
	subject  string
	view     string
}

func (m Order) Build() mail.Message {
	return m.from.sign(mail.Message{Subject: m.subject, View: m.view, Data: m})
}

// Money writes an amount in the order's currency.
func (m Order) Money(amount int64) string {
	return money.Show(amount, m.Order.Currency)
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

func (m Order) line(item models.OrderItem) Line {
	line := Line{Title: item.Title, Variant: item.VariantTitle, Quantity: item.Quantity, Details: detailsOf(item)}
	if item.VariantID != nil {
		line.ImageURL = m.pictures[*item.VariantID]
	}

	return line
}

// Lines lists what they ordered.
func (m Order) Lines() []Line {
	lines := make([]Line, len(m.Order.Items))
	for i, item := range m.Order.Items {
		lines[i] = m.line(item)
		lines[i].Total = m.Money(item.Price * item.Quantity)
		if item.Plan != nil {
			lines[i].Details = append([]string{"Comes " + item.Plan.V.Every}, lines[i].Details...)
		}
		if note := item.MadeNote(); note != "" {
			lines[i].Details = append([]string{note}, lines[i].Details...)
		}
	}

	return lines
}

// Sent lists what is in the parcel, with how many of each.
func (m Order) Sent() []Line {
	var sent []Line

	for _, f := range m.Fulfillment.Items {
		if at := slices.IndexFunc(m.Order.Items, func(i models.OrderItem) bool { return i.ID == f.OrderItemID }); at >= 0 {
			item := m.Order.Items[at]
			item.Quantity = f.Quantity
			sent = append(sent, m.line(item))
		}
	}

	return sent
}

// Totals is what the order comes to, and what that is made of.
func (m Order) Totals() []Amount {
	o := m.Order
	var rows []Amount

	if o.DiscountTotal > 0 || m.Ships() || o.TaxTotal > 0 && !o.TaxesIncluded {
		rows = append(rows, Amount{Label: "Subtotal", Amount: m.Money(o.Subtotal)})
	}
	if o.DiscountTotal > 0 {
		var names []string
		for _, d := range o.Discounts {
			names = append(names, cmp.Or(d.Code, d.Title))
		}
		rows = append(rows, Amount{Label: "Discount", Note: strings.Join(names, ", "), Amount: m.Money(-o.DiscountTotal)})
	}
	if m.Ships() || o.ShippingTotal > 0 {
		cost := m.Money(o.ShippingTotal)
		if o.ShippingTotal == 0 {
			cost = "Free"
		}
		rows = append(rows, Amount{Label: "Delivery", Note: o.ShippingMethod, Amount: cost})
	}
	if o.TaxTotal > 0 && !o.TaxesIncluded {
		rows = append(rows, Amount{Label: "Tax", Amount: m.Money(o.TaxTotal)})
	}

	total := Amount{Label: "Total", Amount: m.Money(o.Total), Strong: true}
	if o.TaxTotal > 0 && o.TaxesIncluded {
		total.Note = "Includes " + m.Money(o.TaxTotal) + " in tax"
	}
	rows = append(rows, total)

	var credit int64
	for _, p := range o.Payments {
		if p.Provider == models.PaidWithCredit && p.Status == string(payment.Paid) {
			credit += p.Amount
		}
	}
	if credit > 0 {
		rows = append(rows, Amount{Label: "Paid with store credit", Amount: m.Money(credit)})
	}

	return rows
}

// Places are where the order goes, and who pays for it.
func (m Order) Places() []Place {
	var places []Place

	if to := m.Order.ShippingAddress; to != nil && !to.V.Empty() {
		places = append(places, placeOf("Delivery address", to.V))
	}
	if by := m.Order.BillingAddress; by != nil && !by.V.Empty() {
		places = append(places, placeOf("Billing address", by.V))
	}

	return places
}

// say fills in the heading, and what the store has to say itself.
func (m *Order) say(ctx context.Context, email, heading string) error {
	design, err := branding.Design(ctx)
	own := design.Texts.V[email]
	m.Heading, m.Message = cmp.Or(own.Heading, heading), own.Message

	return err
}

func (m *Order) paid(ctx context.Context) error {
	m.subject, m.view = fmt.Sprintf("Order %s is confirmed", m.Order.Number), "mails.order-paid"
	if m.Order.DueAt != nil {
		m.subject, m.Heading = fmt.Sprintf("We received your payment for order %s", m.Order.Number), "Thank you for your payment"

		return nil
	}

	return m.say(ctx, models.EmailOrderConfirmed, "Thank you for your order")
}

func (m *Order) sent(ctx context.Context) error {
	m.subject, m.view = fmt.Sprintf("Order %s is on its way", m.Order.Number), "mails.order-fulfilled"

	return m.say(ctx, models.EmailOrderSent, "Your order is on its way")
}

func (m *Order) refunded(ctx context.Context, amount int64, currency string, asCredit bool) error {
	m.Refunded, m.AsCredit = money.Show(amount, currency), asCredit
	m.subject, m.view = fmt.Sprintf("Refund for order %s", m.Order.Number), "mails.order-refunded"

	return m.say(ctx, models.EmailOrderRefunded, "We've sent you a refund")
}

func newOrder(ctx context.Context, order models.Order) (Order, error) {
	var variants []int64
	for _, item := range order.Items {
		if item.VariantID != nil {
			variants = append(variants, *item.VariantID)
		}
	}
	pictures, err := picturesOf(ctx, variants)
	shop := store.From(ctx)

	return Order{Store: shop.Name, from: sender{shop}, URL: checkout.OrderURL(ctx, order), Order: order, pictures: pictures}, err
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

	order, err := model.Query[models.Order]().With("items.components", "discounts", "payments").Find(ctx, data.OrderID)
	if err != nil {
		return err
	}

	if order.Email == "" || order.Source != models.SourceOnline {
		return nil
	}

	if ctx, err = store.On(ctx, order.StoreID); err != nil {
		return err
	}

	message, err := newOrder(ctx, order)
	if err != nil {
		return err
	}

	switch event.Topic {
	case outbox.OrderOwed:
		// They may have paid while the email waited to be sent...
		if !order.Owed() {
			return nil
		}

		message.Reminder = data.Reminder
		message.subject, message.view = fmt.Sprintf("Order %s is confirmed", order.Number), "mails.order-owed"
		if data.Reminder {
			message.subject, message.Heading = fmt.Sprintf("Order %s hasn't been paid yet", order.Number), "Your order hasn't been paid yet"
		} else if err := message.say(ctx, models.EmailOrderConfirmed, "Thank you for your order"); err != nil {
			return err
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

		err = message.paid(ctx)
	case outbox.OrderFulfilled:
		fulfillment, err := model.Query[models.Fulfillment]().With("items").Find(ctx, data.FulfillmentID)
		if err != nil {
			return err
		}

		message.Fulfillment = &fulfillment
		if err := message.sent(ctx); err != nil {
			return err
		}
	case outbox.OrderRefunded:
		err = message.refunded(ctx, data.Amount, data.Currency, data.AsCredit)
	}
	if err != nil {
		return err
	}

	return mail.To(mail.Addr(order.Email)).Send(ctx, message)
}
