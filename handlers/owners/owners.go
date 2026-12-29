// Package owners is where the first owner of a new store makes their account.
package owners

import (
	"errors"

	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/owners"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/secondstep"
)

func Create(r *web.Request) *web.Response {
	err := owners.Check(r, r.PathValue("token"))
	if err != nil && !errors.Is(err, owners.ErrLink) {
		return web.Fail(err)
	}

	missing, missingErr := owners.Missing(r)
	if missingErr != nil {
		return web.Fail(missingErr)
	}

	return inertia.Render("FirstAccount", inertia.Props{"works": err == nil, "taken": !missing})
}

type form struct {
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Password, rule.Required, rule.Min(12), hash.Password),
	)
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	user, err := owners.Create(r, r.PathValue("token"), owners.Details{Name: f.Name, Email: f.Email, Password: f.Password})
	if errors.Is(err, owners.ErrLink) {
		return web.Invalid("name", "This link doesn't work anymore. Reload the page to see what to do.")
	}
	if err != nil {
		return web.Fail(err)
	}

	if _, err := secondstep.SignIn(r, &user, false); err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, nil, "/admin/setup", "Your account is ready, and you're signed in.")
}
