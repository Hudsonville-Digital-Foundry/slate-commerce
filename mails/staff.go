package mails

import (
	"context"
	"encoding/json"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/staff"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Staff emails never look at who unsubscribed from marketing. They are part of
// someone's work.

// StaffLink is an email with a link to choose a password.
type StaffLink struct {
	Store string
	Name  string
	Email string
	URL   string
	// Invited is false when they forgot the password that they had.
	Invited   bool
	InvitedBy string

	from sender
}

func (m StaffLink) Build() mail.Message {
	message := mail.Message{Subject: "Choose a new password for " + m.Store, View: "mails.staff-reset", Data: m}
	if m.Invited {
		message.Subject, message.View = "You're invited to work in "+m.Store, "mails.staff-invited"
	}

	return m.from.sign(message)
}

func sendStaffLink(ctx context.Context, event outbox.Event) error {
	var data staff.LinkEvent
	if err := json.Unmarshal(event.Data, &data); err != nil {
		return err
	}

	user, err := model.Find[models.User](ctx, data.UserID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	invited, lifetime := event.Topic == outbox.StaffInvited, staff.ResetLifetime
	if invited {
		lifetime = staff.InvitationLifetime
	}

	// By now they may have joined, or have given up on an email that was late...
	if invited && user.InvitedAt == nil || date.Now(ctx).Sub(event.OccurredAt) > lifetime {
		return nil
	}

	link, err := staff.NewLink(ctx, user.ID, lifetime)
	if err != nil {
		return err
	}

	shop := store.First(ctx)

	return mail.To(mail.Addr(user.Email)).Send(ctx, StaffLink{
		Store: shop.Name, from: sender{shop}, Name: user.Name, Email: user.Email, URL: link, Invited: invited, InvitedBy: data.InvitedBy,
	})
}
