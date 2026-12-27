// Package passwords lets staff choose a password, when they are invited and
// when they forgot theirs.
package passwords

import (
	"errors"

	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/staff"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/secondstep"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
)

func Create(r *web.Request) *web.Response {
	return inertia.Render("ForgotPassword", inertia.Props{"only_logged": marketing.OnlyLogged(r)})
}

type askForm struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *askForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)))
}

// Store emails a link. It answers the same for everyone, so it doesn't tell who
// works here.
func Store(r *web.Request) *web.Response {
	f, err := r.Validate[askForm]()
	if err != nil {
		return web.Fail(err)
	}

	// Nobody can fill someone else's mailbox...
	if _, err := rate.Attempt(r, "forgot-password:"+f.Email, rate.PerHour(6)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "We've sent several links to this address. Use the last one, or try again later."))
		}

		return web.Fail(err)
	}

	return respond.Saved(r, staff.AskReset(r, f.Email), "If "+f.Email+" has a staff account, a link is on its way.")
}

func Edit(r *web.Request) *web.Response {
	user, err := staff.Owner(r, r.PathValue("token"))
	if errors.Is(err, staff.ErrLink) {
		return inertia.Render("ChoosePassword", inertia.Props{"person": nil})
	}
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("ChoosePassword", inertia.Props{
		"person": map[string]any{"name": user.Name, "email": user.Email, "invited": user.InvitedAt != nil},
	})
}

type passwordForm struct {
	Password string `json:"password"`
}

func (f *passwordForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Password, rule.Required, rule.Min(12), hash.Password))
}

func Update(r *web.Request) *web.Response {
	f, err := r.Validate[passwordForm]()
	if err != nil {
		return web.Fail(err)
	}

	user, err := staff.ChoosePassword(r, r.PathValue("token"), f.Password)
	if errors.Is(err, staff.ErrLink) {
		return web.Invalid("password", "This link doesn't work anymore. Ask for a new one.")
	}
	if err != nil {
		return web.Fail(err)
	}

	next, err := secondstep.SignIn(r, &user, false)
	if err != nil {
		return web.Fail(err)
	}
	if next != nil {
		inertia.Flash(r, "success", "Your password is set. Now enter a code to sign in.")

		return next
	}

	return respond.Moved(r, nil, "/admin", "Your password is set, and you're signed in.")
}
