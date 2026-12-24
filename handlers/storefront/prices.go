package storefront

import (
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/pricing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const mostPricedProducts = 100

type priceQuery struct {
	// Products are IDs with a comma between them.
	Products string `json:"products"`
}

type ownPrice struct {
	ProductID       int64          `json:"product_id"`
	VariantID       int64          `json:"variant_id"`
	Price           int64          `json:"price"`
	MinimumQuantity int64          `json:"minimum_quantity"`
	CaseQuantity    int64          `json:"case_quantity"`
	Tiers           []pricing.Tier `json:"tiers"`
}

// IndexPrices answers with what the signed-in customer pays. Products come from
// answers that are the same for everyone, so that those can be cached.
func IndexPrices(r *web.Request) *web.Response {
	return signedIn(r, func(customer models.Customer) *web.Response {
		q, err := r.Query[priceQuery]()
		if err != nil {
			return web.Fail(err)
		}

		var ids []int64
		for text := range strings.SplitSeq(q.Products, ",") {
			if id, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64); err == nil && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}

		if len(ids) == 0 || len(ids) > mostPricedProducts {
			return web.Invalid("products", "Ask for the prices of 1 to 100 products.")
		}

		storeID := store.From(r).ID
		variants, err := models.Kept[models.Variant]().WhereIn("product_id", ids).
			WhereRaw("product_id in (select id from products p where p.status = ? and p.deleted_at is null and "+models.SoldInSQL("p.id")+")", models.ProductActive, storeID, storeID).OrderBy("product_id").OrderBy("position").OrderBy("id").Get(r)
		if err != nil {
			return web.Fail(err)
		}

		variantIDs := make([]int64, len(variants))
		for i, v := range variants {
			variantIDs[i] = v.ID
		}

		terms, err := pricing.For(r, &customer.ID, variantIDs)
		if err != nil {
			return web.Fail(err)
		}

		prices := make([]ownPrice, len(variants))
		for i, v := range variants {
			minimum, inCase := terms.Quantities(v.ID)
			tiers := terms.Tiers(v)
			prices[i] = ownPrice{v.ProductID, v.ID, tiers[0].Price, minimum, inCase, tiers}
		}

		return web.JSON(map[string]any{"data": prices})
	})
}
