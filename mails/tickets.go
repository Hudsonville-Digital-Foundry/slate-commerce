package mails

import (
	"context"
	"encoding/json"

	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Tickets is an email about the tickets that someone has for an event.
type Tickets struct {
	Store   string
	URL     string
	Title   string
	Text    string
	Event   models.Event
	Name    string
	When    string
	Tickets []models.Ticket
	// Canceled leaves out the tickets, because they don't let anyone in.
	Canceled bool

	from sender
}

func (m Tickets) Build() mail.Message {
	return m.from.sign(mail.Message{Subject: m.Title, View: "mails.tickets", Data: m})
}

func sendTickets(ctx context.Context, event outbox.Event) error {
	var data struct {
		ID int64 `json:"booking_id"`
	}
	if err := json.Unmarshal(event.Data, &data); err != nil {
		return err
	}

	booking, err := model.Query[models.Booking]().With("tickets", "event_date.event.article.current_revision").Find(ctx, data.ID)
	if err != nil {
		return err
	}

	d := *booking.EventDate
	off := booking.Status == models.BookingCanceled || d.CanceledAt != nil

	// Things may have changed again while the mail server was away...
	if booking.Email == "" || off != (event.Topic == outbox.BookingCanceled) {
		return nil
	}

	if ctx, err = store.On(ctx, booking.StoreID); err != nil {
		return err
	}

	shop, name := store.From(ctx), events.Title(*d.Event)
	message := Tickets{
		Store: shop.Name, from: sender{shop}, URL: events.URL(ctx, booking), Event: *d.Event, Name: name,
		When: d.StartsAt.In(d.Event.Zone()).Format("Monday, January 2, 2006 at 3:04 PM"), Canceled: off,
	}
	for _, t := range booking.Tickets {
		if t.CanceledAt == nil {
			message.Tickets = append(message.Tickets, t)
		}
	}

	switch {
	case event.Topic == outbox.BookingConfirmed:
		message.Title, message.Text = "You're in: "+name, "Here's what you need to get in. Show the code at the door, on your phone or on paper."
	case event.Topic == outbox.BookingMoved:
		message.Title, message.Text = "New details for "+name, "Something changed, so please check the date and time. Your tickets are still good."
	case d.CanceledAt != nil:
		message.Title, message.Text = name+" is canceled", "We're sorry, but this isn't happening on the day you have tickets for."
	default:
		message.Title, message.Text = "Your tickets for "+name+" are canceled", "They don't let anyone in anymore. Get in touch with us if that's a surprise."
	}

	return mail.To(mail.Addr(booking.Email)).Send(ctx, message)
}
