// Package marketing shows how the store keeps in touch with its customers.
package marketing

import (
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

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
