package marketing

import (
	"context"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/mail"
	"go.laravel.com/mail/resend"

	"github.com/hudsonville-digital-foundry/slate-commerce/mailers"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// account is a second account at Resend or SendGrid, only for marketing. They
// stop every email to someone who marks one as spam, but only from the same
// account. So with two of them, a complaint about a campaign doesn't stop
// receipts.
type account struct{ service string }

const accountMailer = "marketing"

func registerAccount(app *laravel.Registrar) {
	service := ""

	if key := app.Env().String("MARKETING_RESEND_API_KEY"); key != "" {
		service = mailers.Resend
		app.Mailer(accountMailer, &resend.Transport{Key: key})
	} else if key := app.Env().String("MARKETING_SENDGRID_API_KEY"); key != "" {
		service = mailers.SendGrid
		app.Mailer(accountMailer, mailers.SendGridTransport{Key: key, Marketing: true})
	}

	*laravel.Builder[account](app) = account{service}
}

// HasAccount reports whether there is a second account for marketing.
func HasAccount(ctx context.Context) bool {
	return laravel.ServicesOf[*account](ctx).service != "" && !OnlyLogged(ctx)
}

// services are those that can tell about the emails they didn't deliver.
func services(ctx context.Context) []string {
	used := []string{mailers.Service(ctx)}
	if HasAccount(ctx) {
		used = append(used, laravel.ServicesOf[*account](ctx).service)
	}

	return slices.Compact(slices.DeleteFunc(used, func(service string) bool { return service == "" }))
}

// apart reports whether a store sends marketing with the second account. It
// needs a sender of its own, because Resend allows a domain in one account only.
func apart(ctx context.Context, settings models.MarketingSettings) bool {
	return settings.Sender != "" && HasAccount(ctx)
}

// mailTo starts a marketing email from the store that ctx is about.
func mailTo(ctx context.Context, address string) (*mail.Mailer, error) {
	settings, err := LoadSettings(ctx)
	if err != nil {
		return nil, err
	}

	mailer := mailers.Marketing(ctx)
	if apart(ctx, settings) {
		mailer = mail.Use(accountMailer)
	}

	return mailer.To(mail.Addr(address)), nil
}
