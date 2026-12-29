// Package marketingaccounts is where owners give marketing an email account of its
// own.
package marketingaccounts

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/mailers"
)

type form struct {
	Service string `json:"service"`
	Key     string `json:"key"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Key, rule.Max(1000)))
}

func Update(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	message := "Saved. Marketing goes out with everything else."
	if f.Service != "" {
		message = "Saved. Now choose who it comes from, under Marketing, then Settings."
	}

	return respond.Saved(r, mailers.SaveMarketing(r, f.Service, f.Key), message)
}
