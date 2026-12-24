package mails

import (
	"context"
	"encoding/json"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/wholesale"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Application is an email about a business that applied for an account.
type Application struct {
	Store string
	// URL is the shop, or the application in the admin for staff.
	URL         string
	Application models.CompanyApplication

	subject string
	view    string
	replyTo string
	from    sender
}

func (m Application) Build() mail.Message {
	message := m.from.sign(mail.Message{Subject: m.subject, View: m.view, Data: m})
	if m.replyTo != "" {
		message.ReplyTo = []mail.Address{mail.Addr(m.replyTo)}
	}

	return message
}

func sendApplication(ctx context.Context, event outbox.Event) error {
	var data wholesale.ApplicationEvent
	if err := json.Unmarshal(event.Data, &data); err != nil {
		return err
	}

	application, err := model.Find[models.CompanyApplication](ctx, data.ApplicationID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	if ctx, err = store.On(ctx, application.StoreID); err != nil {
		return err
	}

	settings, err := wholesale.LoadSettings(ctx)
	if err != nil {
		return err
	}

	shop := store.From(ctx)
	message := Application{Store: shop.Name, from: sender{shop}, URL: shop.SiteURL, Application: application, replyTo: settings.NotifyEmail}
	to := application.Email

	switch {
	case event.Topic == outbox.ApplicationReceived:
		if settings.NotifyEmail == "" {
			return nil
		}

		to, message.replyTo = settings.NotifyEmail, application.Email
		message.URL = shop.URL + "/admin/wholesale/applications/" + strconv.FormatInt(application.ID, 10)
		message.subject, message.view = application.Name+" wants to buy wholesale", "mails.application-received"
	case application.Status == models.ApplicationApproved:
		message.subject, message.view = "Your business account at "+shop.Name+" is ready", "mails.application-approved"
	case application.Status == models.ApplicationDeclined:
		message.subject, message.view = "Your application at "+shop.Name, "mails.application-declined"
	default:
		return nil
	}

	return mail.To(mail.Addr(to)).Send(ctx, message)
}
