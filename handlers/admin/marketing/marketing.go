// Package marketing shows how the store keeps in touch with its customers.
package marketing

import (
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type flow struct {
	models.MarketingFlow
	Results []marketing.Results `json:"results"`
}

func Index(r *web.Request) *web.Response {
	found, err := model.Query[models.MarketingFlow]().OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	flows := make([]flow, len(found))
	for i, f := range found {
		flows[i].MarketingFlow = f
		if flows[i].Results, err = marketing.ResultsOf(r, f.ID, date.Now(r).AddDate(0, 0, -30)); err != nil {
			return web.Fail(err)
		}
	}

	settings, err := marketing.LoadSettings(r)
	if err != nil {
		return web.Fail(err)
	}

	subscribers, err := marketing.Subscribers(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Marketing/Index", inertia.Props{
		"flows": flows, "settings": settings, "subscribers": subscribers, "only_logged": marketing.OnlyLogged(r),
	})
}

type settingsForm struct {
	PostalAddress string `json:"postal_address"`
	ReplyTo       string `json:"reply_to"`
	AskAtCheckout bool   `json:"ask_at_checkout"`
	ConsentText   string `json:"consent_text"`
}

func (f *settingsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.PostalAddress, rule.Required, rule.Max(500)),
		rule.Field(&f.ReplyTo, rule.Email, rule.Max(255)),
		rule.Field(&f.ConsentText, rule.Required, rule.Max(255)),
	)
}

func UpdateSettings(r *web.Request) *web.Response {
	f, err := r.Validate[settingsForm]()
	if err != nil {
		return web.Fail(err)
	}

	settings, err := marketing.LoadSettings(r)
	if err != nil {
		return web.Fail(err)
	}

	err = model.Update(r, &settings, map[string]any{
		"postal_address": f.PostalAddress, "reply_to": f.ReplyTo, "ask_at_checkout": f.AskAtCheckout, "consent_text": f.ConsentText,
	})

	return respond.Saved(r, err, "Settings saved.")
}
