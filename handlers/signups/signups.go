// Package signups holds the page where people confirm that they want emails.
package signups

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Show asks once more, because programs that check links open them too.
func Show(r *web.Request) *web.Response {
	r, signup, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	shop := store.From(r)

	return inertia.Render("Email/Signup", inertia.Props{
		"email": signup.Email, "wording": signup.Wording, "done": signup.ConfirmedAt != nil, "expired": marketing.Expired(r, signup),
		"store": map[string]string{"name": shop.Name, "url": shop.SiteURL},
	}).WithHeader("Cache-Control", "private, no-store").WithHeader("X-Robots-Tag", "noindex").WithHeader("Referrer-Policy", "no-referrer")
}

func Update(r *web.Request) *web.Response {
	r, signup, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	// An old link mustn't subscribe someone again who unsubscribed since...
	if signup.ConfirmedAt == nil && !marketing.Expired(r, signup) {
		if err := marketing.Confirm(r, signup); err != nil {
			return web.Fail(err)
		}
	}

	return web.Back()
}

// find returns a signup, and the request as one to its store.
func find(r *web.Request) (*web.Request, models.MarketingSignup, error) {
	signup, err := model.Query[models.MarketingSignup]().FromRouteBy(r, "signup", "token")
	if err != nil {
		return r, signup, err
	}

	ctx, err := store.On(r, signup.StoreID)
	if err != nil {
		return r, signup, err
	}

	return r.WithContext(ctx), signup, nil
}
