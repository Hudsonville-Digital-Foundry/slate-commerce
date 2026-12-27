// Package account is where a member of staff changes what is theirs alone.
package account

import (
	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/alerts"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

func Show(r *web.Request) *web.Response {
	user := *models.CurrentUser(r)

	offered, err := alerts.Offered(r, user)
	if err != nil {
		return web.Fail(err)
	}

	step, err := describe(r, user)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Account", inertia.Props{
		"second_step": step, "offered": offered, "chosen": alerts.Chosen(user), "only_logged": marketing.OnlyLogged(r),
	})
}

type alertsForm struct {
	Alerts []string `json:"alerts"`
}

func UpdateAlerts(r *web.Request) *web.Response {
	f, err := r.JSON[alertsForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, alerts.Choose(r, *models.CurrentUser(r), f.Alerts), "Your alerts are saved.")
}

type passwordForm struct {
	CurrentPassword string `json:"current_password"`
	Password        string `json:"password"`
}

func (f *passwordForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CurrentPassword, rule.Required, auth.CurrentPassword),
		rule.Field(&f.Password, rule.Required, rule.Min(12), hash.Password),
	)
}

func UpdatePassword(r *web.Request) *web.Response {
	f, err := r.Validate[passwordForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, auth.UpdatePassword(r, f.Password), "Password changed. You're signed out everywhere else.")
}
