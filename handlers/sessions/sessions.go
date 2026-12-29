// Package sessions signs staff in and out.
package sessions

import (
	"errors"
	"net/netip"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/owners"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/secondstep"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

func Create(r *web.Request) *web.Response {
	// On a new store, nobody can sign in yet...
	missing, err := owners.Missing(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Login", inertia.Props{"unclaimed": missing})
}

type credentials struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

func (c *credentials) Rules() validation.Rules {
	return validation.For(c,
		rule.Field(&c.Email, rule.Required, rule.Email),
		rule.Field(&c.Password, rule.Required),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[credentials]()
	if err != nil {
		return web.Fail(err)
	}

	from := network(r.IP())
	key := "login:" + form.Email + "|" + from

	for key, limit := range map[string]rate.Limit{
		key: rate.PerMinute(5),
		// Someone could also try one password on many accounts...
		"logins:" + from: rate.PerMinute(20),
	} {
		if _, err := rate.Attempt(r, key, limit); err != nil {
			if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
				return web.Fail(tooMany.On("email", "Too many login attempts. Please try again in :seconds seconds."))
			}

			return web.Fail(err)
		}
	}

	user, err := auth.Validate[models.User](r, form.Email, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.Invalid("email", "These credentials do not match our records.")
	}

	if err := rate.Clear(r, key); err != nil {
		return web.Fail(err)
	}

	next, err := secondstep.SignIn(r, user, form.Remember)
	if err != nil {
		return web.Fail(err)
	}
	if next != nil {
		return next
	}

	return auth.RedirectIntendedRoute("admin.dashboard")
}

// network is what login attempts are counted by. One IPv6 connection has more
// addresses than anyone can count, and they all start the same.
func network(ip string) string {
	address, err := netip.ParseAddr(ip)
	if err != nil || address.Unmap().Is4() {
		return ip
	}

	return netip.PrefixFrom(address.WithZone(""), 64).Masked().String()
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("login")
}
