// Package marketingsettings covers how a store's marketing emails are sent, and
// how people sign up for them.
package marketingsettings

import (
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func Edit(r *web.Request) *web.Response {
	settings, err := marketing.LoadSettings(store.Managing(r))
	if err != nil {
		return web.Fail(err)
	}

	ownAccount, err := marketing.HasAccount(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Marketing/Settings", inertia.Props{"settings": settings, "own_account": ownAccount})
}

type form struct {
	PostalAddress string `json:"postal_address"`
	ReplyTo       string `json:"reply_to"`
	Sender        string `json:"sender"`
	AskAtCheckout bool   `json:"ask_at_checkout"`
	ConsentText   string `json:"consent_text"`
	SignupForm    bool   `json:"signup_form"`
	SignupText    string `json:"signup_text"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.PostalAddress, rule.Max(500)),
		rule.Field(&f.ReplyTo, rule.Email, rule.Max(255)),
		rule.Field(&f.Sender, rule.Email, rule.Max(255)),
		rule.Field(&f.ConsentText, rule.Required, rule.Max(255)),
		rule.Field(&f.SignupText, rule.Required, rule.Max(255)),
	)
}

func Update(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	err = marketing.SaveSettings(store.Managing(r), models.MarketingSettings{
		PostalAddress: f.PostalAddress, ReplyTo: f.ReplyTo, Sender: f.Sender, AskAtCheckout: f.AskAtCheckout, ConsentText: f.ConsentText,
		SignupForm: f.SignupForm, SignupText: f.SignupText,
	})

	return respond.Saved(r, err, "Settings saved.")
}
