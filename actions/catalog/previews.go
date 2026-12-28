package catalog

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// PreviewsFor is how long a preview link works.
const PreviewsFor = 7 * 24 * time.Hour

type preview struct {
	ProductID int64     `json:"preview_of_product"`
	StoreID   int64     `json:"store"`
	Until     time.Time `json:"until"`
}

// PreviewToken lets whoever has it see a product on the site of the store that
// ctx is about, even when shoppers can't.
func PreviewToken(ctx context.Context, product models.Product) (string, error) {
	return crypt.Encrypt(ctx, preview{product.ID, store.From(ctx).ID, date.Now(ctx).Add(PreviewsFor)})
}

// Previewed finds the product that a token is for, also when its handle changed
// since. A token that isn't valid here, or not anymore, finds nothing.
func Previewed(ctx context.Context, token string) (models.Product, error) {
	p, err := crypt.Decrypt[preview](ctx, token)
	if errors.Is(err, crypt.ErrMissingKey) {
		return models.Product{}, err
	}
	if err != nil || p.StoreID != store.From(ctx).ID || !date.Now(ctx).Before(p.Until) {
		return models.Product{}, &db.NotFoundError{}
	}

	return models.Kept[models.Product]().WhereEq("id", p.ProductID).First(ctx)
}
