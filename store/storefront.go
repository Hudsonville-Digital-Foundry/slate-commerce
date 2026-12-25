package store

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// StorefrontSettings reads the settings of the store that ctx is about.
func StorefrontSettings(ctx context.Context) (models.StorefrontSettings, error) {
	storeID := From(ctx).ID

	settings, err := model.Query[models.StorefrontSettings]().WhereEq("store_id", storeID).First(ctx)
	if db.IsNotFound(err) {
		return models.StorefrontSettings{StoreID: storeID, StockCounts: models.StockCountsNever, LowStock: 5}, nil
	}

	return settings, err
}
