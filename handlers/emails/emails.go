// Package emails holds what the links in marketing emails lead to.
package emails

import (
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// ShowGoal takes someone where the button of an automatic email leads, such as
// back to their checkout.
func ShowGoal(r *web.Request) *web.Response {
	r, message, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	to, err := marketing.Follow(r, message)

	return lead(to, err)
}

// ShowLink takes someone where a link in a campaign leads.
func ShowLink(r *web.Request) *web.Response {
	r, message, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	block, err := r.PathInt("block")
	if err != nil {
		return web.Fail(err)
	}

	to, err := marketing.FollowLink(r, message, int(block))

	return lead(to, err)
}

func lead(to string, err error) *web.Response {
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(to).WithHeader("Cache-Control", "private, no-store").WithHeader("Referrer-Policy", "no-referrer")
}

// ShowProduct takes someone to a product in an automatic email.
func ShowProduct(r *web.Request) *web.Response {
	r, message, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	product, err := r.PathInt("product")
	if err != nil {
		return web.Fail(err)
	}

	to, err := marketing.FollowProduct(r, message, product)

	return lead(to, err)
}

// Unsubscribe asks first, because programs that check links open them too.
func Unsubscribe(r *web.Request) *web.Response {
	r, message, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	done, err := marketing.Suppressed(r, message.Email)
	if err != nil {
		return web.Fail(err)
	}

	shop := store.From(r)

	return inertia.Render("Email/Unsubscribe", inertia.Props{
		"email": mask(message.Email), "done": done, "store": map[string]string{"name": shop.Name, "url": shop.SiteURL},
	}).WithHeader("Cache-Control", "private, no-store").WithHeader("X-Robots-Tag", "noindex").WithHeader("Referrer-Policy", "no-referrer")
}

func StoreUnsubscribe(r *web.Request) *web.Response {
	r, message, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	if err := marketing.Stop(r, message); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

func RedirectToUnsubscribe(r *web.Request) *web.Response {
	return web.Redirect(store.From(r).URL + "/email/" + r.PathValue("message") + "/unsubscribe")
}

func StoreOneClick(r *web.Request) *web.Response {
	r, message, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	if err := marketing.Stop(r, message); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

// find returns an email, and the request as one to its store.
func find(r *web.Request) (*web.Request, models.MarketingMessage, error) {
	message, err := model.Query[models.MarketingMessage]().FromRouteBy(r, "message", "token")
	if err != nil {
		return r, message, err
	}

	ctx, err := store.On(r, message.StoreID)
	if err != nil {
		return r, message, err
	}

	return r.WithContext(ctx), message, nil
}

// mask keeps an address private when an email was forwarded.
func mask(email string) string {
	name, domain, _ := strings.Cut(email, "@")
	first := []rune(name)[:min(1, len([]rune(name)))]

	return string(first) + "•••@" + domain
}
