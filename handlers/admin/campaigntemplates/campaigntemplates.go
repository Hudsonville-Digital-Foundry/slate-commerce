// Package campaigntemplates holds the emails that staff can start a campaign from.
package campaigntemplates

import (
	"slices"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/campaigns"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Show has the template with the store's look and products.
func Show(r *web.Request) *web.Response {
	template, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	ctx := store.Managing(r)
	draft, err := marketing.Design(ctx, template.Campaign(), "Alex")
	if err != nil {
		return web.Fail(err)
	}

	return campaigns.Preview(ctx, draft)
}

// Store starts a new draft from the template.
func Store(r *web.Request) *web.Response {
	template, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	campaign := template.Campaign()
	err = marketing.SaveCampaign(store.Managing(r), &campaign)

	return respond.Moved(r, err, "/admin/marketing/campaigns/"+strconv.FormatInt(campaign.ID, 10), "Draft made.")
}

func find(r *web.Request) (marketing.Template, error) {
	templates, err := marketing.Templates(store.Managing(r))
	if err != nil {
		return marketing.Template{}, err
	}

	id := r.PathValue("template")
	at := slices.IndexFunc(templates, func(each marketing.Template) bool { return each.ID == id })
	if at < 0 {
		return marketing.Template{}, &db.NotFoundError{}
	}

	return templates[at], nil
}
