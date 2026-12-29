// Package marketing shows how the store keeps in touch with its customers.
package marketing

import (
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type flow struct {
	models.MarketingFlow
	Results []marketing.Results `json:"results"`
}

func Index(r *web.Request) *web.Response {
	ctx, storeID := store.Managing(r), store.Managed(r).ID

	found, err := marketing.Flows(ctx)
	if err != nil {
		return web.Fail(err)
	}

	flows := make([]flow, len(found))
	for i, f := range found {
		flows[i].MarketingFlow = f
		if flows[i].Results, err = marketing.ResultsOf(ctx, f.ID, date.Now(r).AddDate(0, 0, -30)); err != nil {
			return web.Fail(err)
		}
	}

	subscribers, err := marketing.Subscribers(ctx)
	if err != nil {
		return web.Fail(err)
	}

	totals, err := marketing.Totals(ctx, date.Now(r).AddDate(0, 0, -30))
	if err != nil {
		return web.Fail(err)
	}

	campaigns, err := model.Query[models.MarketingCampaign]().WhereEq("store_id", storeID).OrderByDesc("id").Limit(5).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	segments, err := model.Query[models.MarketingSegment]().WhereEq("store_id", storeID).Count(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Marketing/Index", inertia.Props{
		"flows": flows, "campaigns": campaigns, "totals": totals, "subscribers": subscribers, "segments": segments,
		"only_logged": marketing.OnlyLogged(r),
	})
}

func EditSettings(r *web.Request) *web.Response {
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

type settingsForm struct {
	PostalAddress string `json:"postal_address"`
	ReplyTo       string `json:"reply_to"`
	Sender        string `json:"sender"`
	AskAtCheckout bool   `json:"ask_at_checkout"`
	ConsentText   string `json:"consent_text"`
	SignupForm    bool   `json:"signup_form"`
	SignupText    string `json:"signup_text"`
}

func (f *settingsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.PostalAddress, rule.Required, rule.Max(500)),
		rule.Field(&f.ReplyTo, rule.Email, rule.Max(255)),
		rule.Field(&f.Sender, rule.Email, rule.Max(255)),
		rule.Field(&f.ConsentText, rule.Required, rule.Max(255)),
		rule.Field(&f.SignupText, rule.Required, rule.Max(255)),
	)
}

func UpdateSettings(r *web.Request) *web.Response {
	f, err := r.Validate[settingsForm]()
	if err != nil {
		return web.Fail(err)
	}

	_, _, err = model.UpdateOrCreate[models.MarketingSettings](r, db.Values{"store_id": store.Managed(r).ID}, db.Values{
		"postal_address": f.PostalAddress, "reply_to": f.ReplyTo, "sender": f.Sender, "ask_at_checkout": f.AskAtCheckout, "consent_text": f.ConsentText,
		"signup_form": f.SignupForm, "signup_text": f.SignupText,
	})

	return respond.Saved(r, err, "Settings saved.")
}
