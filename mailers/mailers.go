// Package mailers adds ways to send email to those of the framework, which has
// Resend. MAIL_MAILER chooses one.
package mailers

import (
	"context"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/mail"
)

const (
	Resend   = "resend"
	SendGrid = "sendgrid"
	smtp     = "smtp"

	sendGridMarketing = "sendgrid-marketing"
)

type Package struct{}

func (Package) Register(app *laravel.Registrar) error {
	env := app.Env()

	key := env.String("SENDGRID_API_KEY")
	app.Mailer(SendGrid, SendGridTransport{Key: key})
	app.Mailer(sendGridMarketing, SendGridTransport{Key: key, Marketing: true})

	server := SMTPTransport{
		Host:        env.String("MAIL_HOST"),
		Port:        env.Int("MAIL_PORT", 587),
		Username:    env.String("MAIL_USERNAME"),
		Password:    env.String("MAIL_PASSWORD"),
		Unencrypted: strings.EqualFold(env.String("MAIL_ENCRYPTION"), "none"),
	}
	app.Mailer(smtp, server)
	*laravel.Builder[SMTPTransport](app) = server

	return nil
}

// Marketing starts an email that isn't about something the recipient did, with
// the mailer that everything else goes through.
func Marketing(ctx context.Context) *mail.Mailer {
	if config.From(ctx).Mail.Mailer == SendGrid {
		return mail.Use(sendGridMarketing)
	}

	return mail.Use(config.From(ctx).Mail.Mailer)
}

// Service is the service that sends the store's emails, Resend or SendGrid,
// also when they reach it over SMTP. It is empty for any other.
func Service(ctx context.Context) string {
	switch mailer := config.From(ctx).Mail.Mailer; mailer {
	case Resend, SendGrid:
		return mailer
	case smtp:
		host := strings.ToLower(laravel.ServicesOf[*SMTPTransport](ctx).Host)
		if strings.HasSuffix(host, ".sendgrid.net") {
			return SendGrid
		}
		if strings.HasSuffix(host, ".resend.com") {
			return Resend
		}
	}

	return ""
}
