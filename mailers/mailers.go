// Package mailers sends the store's email through the account that staff chose
// in the admin, or else the one in the environment. It adds SendGrid and SMTP to
// the services of the framework, which has Resend.
package mailers

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/mail"
)

const (
	Resend   = "resend"
	SendGrid = "sendgrid"
	SMTP     = "smtp"
	// Log only writes emails to the log, as a new installation does.
	Log = "log"
)

// These are the names that the framework knows the accounts by. Which service
// each of them uses can change while Slate runs.
const (
	mainMailer      = "store"
	marketingMailer = "store-marketing"
	secondMailer    = "marketing"
)

// known are the values that MAIL_MAILER can have.
var known = []string{Log, Resend, SendGrid, SMTP, "ses", "failover"}

type Package struct{}

// Configure sends everything that doesn't name a mailer through the main account.
func Configure(cfg *config.Config) { cfg.Mail.Mailer = mainMailer }

func (Package) Register(app *laravel.Registrar) error {
	env, cfg := app.Env(), app.Config()

	key := env.String("SENDGRID_API_KEY")
	server := SMTPTransport{
		Host:        env.String("MAIL_HOST"),
		Port:        env.Int("MAIL_PORT", DefaultPort),
		Username:    env.String("MAIL_USERNAME"),
		Password:    env.String("MAIL_PASSWORD"),
		Unencrypted: strings.EqualFold(env.String("MAIL_ENCRYPTION"), "none"),
	}

	main := Account{
		Service: strings.ToLower(env.String("MAIL_MAILER", Log)), Server: server, Sender: cfg.Mail.FromAddress}
	switch main.Service {
	case SendGrid:
		main.Key = key
	case Resend:
		main.Key = cfg.Mail.Resend.Key
	}
	if !slices.Contains(known, main.Service) {
		return fmt.Errorf("MAIL_MAILER is set to %q: use one of %s", main.Service, strings.Join(known, ", "))
	}

	second := Account{}
	if key := env.String("MARKETING_RESEND_API_KEY"); key != "" {
		second = Account{Service: Resend, Key: key}
	} else if key := env.String("MARKETING_SENDGRID_API_KEY"); key != "" {
		second = Account{Service: SendGrid, Key: key}
	}

	*laravel.Builder[environment](app) = environment{main, second}

	app.Mailer(mainMailer, mainTransport{})
	app.Mailer(marketingMailer, mainTransport{marketing: true})
	app.Mailer(secondMailer, secondTransport{})

	return nil
}

// Marketing starts an email that isn't about something the recipient did, with
// the account that everything else goes through.
func Marketing() *mail.Mailer { return mail.Use(marketingMailer) }

// Second starts an email with the account that is only for marketing.
func Second() *mail.Mailer { return mail.Use(secondMailer) }

type mainTransport struct{ marketing bool }

func (t mainTransport) Send(ctx context.Context, email *mail.Email) error {
	account, err := Main(ctx)
	if err != nil {
		return err
	}

	if email, err = account.sign(ctx, email); err != nil {
		return err
	}

	return account.send(ctx, email, t.marketing)
}

type secondTransport struct{}

func (secondTransport) Send(ctx context.Context, email *mail.Email) error {
	account, err := ForMarketing(ctx)
	if err != nil {
		return err
	}
	if account.Service == "" {
		return errors.New("there is no account that is only for marketing")
	}

	return account.send(ctx, email, true)
}
