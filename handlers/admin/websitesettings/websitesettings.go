// Package websitesettings covers how a store's site shows its products.
package websitesettings

import (
	"context"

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

type form struct {
	// ProductPath is kept with the marketing settings, because campaigns had it first.
	ProductPath string `json:"product_path"`
	StockCounts string `json:"stock_counts"`
	LowStock    int64  `json:"low_stock"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ProductPath, rule.Required, rule.Max(255), rule.Regex(`^/.*\{handle\}.*$`)),
		rule.Field(&f.StockCounts, rule.Required, rule.In(models.StockCountsNever, models.StockCountsLow, models.StockCountsAlways)),
		rule.Field(&f.LowStock, rule.Between(int64(1), int64(1000))),
	)
}

func Edit(r *web.Request) *web.Response {
	links, err := marketing.LoadSettings(store.Managing(r))
	if err != nil {
		return web.Fail(err)
	}

	storefront, err := store.StorefrontSettings(store.Managing(r))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Website/Settings", inertia.Props{
		"settings": form{ProductPath: links.ProductPath, StockCounts: storefront.StockCounts, LowStock: storefront.LowStock},
	})
}

func Update(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	here := db.Values{"store_id": store.Managed(r).ID}

	err = db.Transaction(r, func(ctx context.Context) error {
		_, _, err := model.UpdateOrCreate[models.MarketingSettings](ctx, here, db.Values{"product_path": f.ProductPath})
		if err != nil {
			return err
		}

		_, _, err = model.UpdateOrCreate[models.StorefrontSettings](ctx, here, db.Values{"stock_counts": f.StockCounts, "low_stock": f.LowStock})

		return err
	})

	return respond.Saved(r, err, "Settings saved.")
}
