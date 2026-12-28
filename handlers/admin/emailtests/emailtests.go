// Package emailtests lets someone see whether the store's email arrives.
package emailtests

import (
	"go.laravel.com/mail"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/mailers"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Store sends an email to whoever asks for it, and says what is wrong when
// that fails.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	account, err := mailers.Main(r)
	if err != nil {
		return web.Fail(err)
	}
	if account.Service == mailers.Log {
		return web.Invalid("test", "Choose what sends your email first.")
	}

	if err := mail.To(mail.Addr(user.Email)).Send(r, mails.NewTest(store.First(r), user.Name)); err != nil {
		return web.Invalid("test", mailers.Explain(err))
	}

	return respond.Saved(r, nil, "Sent. Check the inbox of "+user.Email+".")
}
