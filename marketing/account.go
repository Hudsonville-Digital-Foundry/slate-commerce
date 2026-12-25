package marketing

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/mail"
	"go.laravel.com/mail/resend"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// account is a second account at Resend, only for marketing. Resend stops every
// email to someone who marks one as spam, but only from the same account. So
// with two of them, a complaint about a campaign doesn't stop receipts.
type account struct{ key string }

const accountMailer = "marketing"

func registerAccount(app *laravel.Registrar) {
	key := app.Env().String("MARKETING_RESEND_API_KEY")
	*laravel.Builder[account](app) = account{key}

	if key != "" {
		app.Mailer(accountMailer, &resend.Transport{Key: key})
	}
}

// HasAccount reports whether there is a second account for marketing.
func HasAccount(ctx context.Context) bool {
	return laravel.ServicesOf[*account](ctx).key != "" && !OnlyLogged(ctx)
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

	if apart(ctx, settings) {
		return mail.Use(accountMailer).To(mail.Addr(address)), nil
	}

	return mail.To(mail.Addr(address)), nil
}
