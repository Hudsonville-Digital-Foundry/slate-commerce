package marketing

import (
	"context"
	"slices"

	"go.laravel.com/mail"

	"github.com/hudsonville-digital-foundry/slate-commerce/mailers"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// HasAccount reports whether there is a second account at Resend or SendGrid,
// only for marketing. They stop every email to someone who marks one as spam, but
// only from the same account. So with two of them, a complaint about a campaign
// doesn't stop receipts.
func HasAccount(ctx context.Context) (bool, error) {
	second, err := mailers.ForMarketing(ctx)

	return second.Service != "" && !OnlyLogged(ctx), err
}

// services are those that can tell about the emails they didn't deliver.
func services(ctx context.Context) ([]string, error) {
	account, err := mailers.Main(ctx)
	if err != nil {
		return nil, err
	}
	used := []string{account.Provider()}

	own, err := HasAccount(ctx)
	if err != nil {
		return nil, err
	}
	if own {
		second, err := mailers.ForMarketing(ctx)
		if err != nil {
			return nil, err
		}
		used = append(used, second.Service)
	}

	return slices.Compact(slices.DeleteFunc(used, func(service string) bool { return service == "" })), nil
}

// apart reports whether a store sends marketing with the second account. It
// needs a sender of its own, because Resend allows a domain in one account only.
func apart(ctx context.Context, settings models.MarketingSettings) (bool, error) {
	if settings.Sender == "" {
		return false, nil
	}

	return HasAccount(ctx)
}

// mailTo starts a marketing email from the store that ctx is about.
func mailTo(ctx context.Context, address string) (*mail.Mailer, error) {
	settings, err := LoadSettings(ctx)
	if err != nil {
		return nil, err
	}

	own, err := apart(ctx, settings)
	if err != nil {
		return nil, err
	}

	mailer := mailers.Marketing()
	if own {
		mailer = mailers.Second()
	}

	return mailer.To(mail.Addr(address)), nil
}
