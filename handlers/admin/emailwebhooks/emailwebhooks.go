// Package emailwebhooks is where owners let mail providers tell Slate about
// bounces and complaints.
package emailwebhooks

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
)

type form struct {
	WebhookSecret string `json:"webhook_secret"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.WebhookSecret, rule.Max(1000)))
}

// Update sets what the mail provider signs its news about bounces with.
func Update(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, marketing.SetWebhookSecret(r, f.WebhookSecret), "Saved.")
}
