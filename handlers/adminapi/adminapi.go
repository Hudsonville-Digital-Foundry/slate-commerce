// Package adminapi is the API that other software manages a store with.
package adminapi

import (
	"context"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/apikeys"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/sites"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type page[T any] struct {
	Data []T `json:"data"`
	Meta struct {
		Page     int `json:"page"`
		LastPage int `json:"last_page"`
		PerPage  int `json:"per_page"`
		Total    int `json:"total"`
	} `json:"meta"`
}

func pageOf[T any](p *pagination.Paginator[T]) page[T] {
	found := page[T]{Data: p.Items()}
	found.Meta.Page, found.Meta.LastPage, found.Meta.PerPage, found.Meta.Total = p.CurrentPage(), p.LastPage(), p.PerPage(), p.Total()

	return found
}

type productFilters struct {
	SKU     string `json:"sku"`
	Handle  string `json:"handle"`
	Status  string `json:"status"`
	StoreID int64  `json:"store_id"`
}

func IndexProducts(r *web.Request) *web.Response {
	f, err := r.Query[productFilters]()
	if err != nil {
		return web.Fail(err)
	}

	query := models.Kept[models.Product]().WhereEqIf(f.Handle != "", "handle", f.Handle).WhereEqIf(f.Status != "", "status", f.Status)
	if f.StoreID != 0 {
		query = query.Scope(models.SoldIn(f.StoreID))
	}
	if f.SKU != "" {
		query = query.WhereRelationEq("variants", "sku", f.SKU)
	}

	found, err := query.OrderBy("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	if err := load(r, found.Items()); err != nil {
		return web.Fail(err)
	}

	return web.JSON(pageOf(found))
}

func ShowProduct(r *web.Request) *web.Response {
	return showProduct(r, http.StatusOK, func() (models.Product, error) { return models.Kept[models.Product]().FromRoute(r) })
}

func StoreProduct(r *web.Request) *web.Response {
	return showProduct(r, http.StatusCreated, func() (models.Product, error) {
		input, err := r.JSON[catalog.Product]()
		if err != nil {
			return models.Product{}, err
		}

		if err := catalog.CheckTaxCode(r, input.TaxCode); err != nil {
			return models.Product{}, err
		}

		input.ID = 0

		return catalog.Save(r, input)
	})
}

func UpdateProduct(r *web.Request) *web.Response {
	return showProduct(r, http.StatusOK, func() (models.Product, error) {
		product, err := models.Kept[models.Product]().FromRoute(r)
		if err != nil {
			return product, err
		}

		input, err := r.JSON[catalog.Product]()
		if err != nil {
			return product, err
		}

		if err := catalog.CheckTaxCode(r, input.TaxCode); err != nil {
			return product, err
		}

		input.ID = product.ID

		return catalog.Save(r, input)
	})
}

func showProduct(r *web.Request, status int, find func() (models.Product, error)) *web.Response {
	product, err := find()
	if err != nil {
		return problems.Fail(err)
	}

	products := []models.Product{product}
	if err := load(r, products); err != nil {
		return web.Fail(err)
	}

	res := web.JSON(products[0])
	res.Status = status

	return res
}

func load(ctx context.Context, products []models.Product) error {
	if err := catalog.Load(ctx, products, "variants.downloads", "variants.contents", "stores"); err != nil {
		return err
	}

	for at, p := range products {
		products[at].StoreIDs = p.SoldBy()

		for _, v := range p.Variants {
			models.SortContents(v.Contents)
		}

		for i := range p.Media {
			if p.Media[i].Video != nil {
				p.Media[i].URL = store.From(ctx).Absolute(p.Media[i].URL)
			} else {
				p.Media[i].URL = images.Address(ctx, p.Media[i])
			}
		}
	}

	return nil
}

func DestroyProduct(r *web.Request) *web.Response {
	product, err := models.Kept[models.Product]().FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	if err := catalog.Delete(r, product); err != nil {
		return problems.Fail(err)
	}

	return web.NoContent()
}

type levelFilters struct {
	VariantID  int64 `json:"variant_id"`
	LocationID int64 `json:"location_id"`
}

func IndexInventory(r *web.Request) *web.Response {
	f, err := r.Query[levelFilters]()
	if err != nil {
		return web.Fail(err)
	}

	found, err := model.Query[models.InventoryLevel]().Scope(models.InventoryLevel{}.NotDeleted).
		WhereRaw("variant_id not in (select bundle_id from bundle_items)").
		WhereEqIf(f.VariantID != 0, "variant_id", f.VariantID).
		WhereEqIf(f.LocationID != 0, "location_id", f.LocationID).
		OrderBy("id").Paginate(r, r.Page(100))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(pageOf(found))
}

type adjustment struct {
	Key        string `json:"key"`
	VariantID  int64  `json:"variant_id"`
	LocationID int64  `json:"location_id"`
	Delta      int64  `json:"delta"`
	Reason     string `json:"reason"`
}

func (f *adjustment) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Key, rule.Required, rule.Max(100)),
		rule.Field(&f.VariantID, rule.Required, rule.Exists("variants", "id").WhereGroup(kept)),
		rule.Field(&f.LocationID, rule.Required, rule.Exists("locations", "id").WhereGroup(kept)),
		rule.Field(&f.Delta, rule.Between(int64(-1_000_000), int64(1_000_000))),
		rule.Field(&f.Reason, rule.Max(100)),
	)
}

// StoreAdjustment changes stock by an amount. Sending the same key again
// changes nothing, so callers can safely repeat a request.
func StoreAdjustment(r *web.Request) *web.Response {
	f, err := r.Validate[adjustment]()
	if err != nil {
		return web.Fail(err)
	}

	bundle, err := inventory.IsBundle(r, f.VariantID)
	if err != nil {
		return web.Fail(err)
	}
	if bundle {
		return web.Invalid("variant_id", "This is a bundle, so it has no stock of its own. Change the stock of what's in it.")
	}

	err = inventory.Apply(r, inventory.Movement{
		VariantID: f.VariantID, LocationID: f.LocationID, OnHand: f.Delta,
		Kind: models.MovementAdjusted, Reason: f.Reason, Source: "api", Key: "api:" + f.Key,
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

type orderFilters struct {
	Status            string `json:"status"`
	PaymentStatus     string `json:"payment_status"`
	FulfillmentStatus string `json:"fulfillment_status"`
	Source            string `json:"source"`
	StoreID           int64  `json:"store_id"`
}

var orderRelations = []string{"items.components", "fulfillments.items", "refunds.items", "payments", "tax_lines", "discounts"}

func IndexOrders(r *web.Request) *web.Response {
	f, err := r.Query[orderFilters]()
	if err != nil {
		return web.Fail(err)
	}

	found, err := model.Query[models.Order]().
		WhereEqIf(f.Status != "", "status", f.Status).
		WhereEqIf(f.PaymentStatus != "", "payment_status", f.PaymentStatus).
		WhereEqIf(f.FulfillmentStatus != "", "fulfillment_status", f.FulfillmentStatus).
		WhereEqIf(f.Source != "", "source", f.Source).
		WhereEqIf(f.StoreID != 0, "store_id", f.StoreID).
		With(orderRelations...).
		OrderBy("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(pageOf(found))
}

func ShowOrder(r *web.Request) *web.Response {
	order, err := model.Query[models.Order]().With(orderRelations...).FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(order)
}

type shipment struct {
	TrackingCompany string            `json:"tracking_company"`
	Service         string            `json:"service"`
	TrackingNumber  string            `json:"tracking_number"`
	TrackingURL     string            `json:"tracking_url"`
	Quantities      orders.Quantities `json:"quantities"`
}

func (f *shipment) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.TrackingCompany, rule.Max(100)),
		rule.Field(&f.Service, rule.Max(100)),
		rule.Field(&f.TrackingNumber, rule.Max(100)),
		rule.Field(&f.TrackingURL, rule.URLSchemes("http", "https")),
	)
}

func StoreFulfillment(r *web.Request) *web.Response {
	order, err := model.FromRoute[models.Order](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[shipment]()
	if err != nil {
		return web.Fail(err)
	}

	fulfillment, err := orders.Fulfill(r, order.ID, orders.Shipment(f), nil)
	if err != nil {
		return problems.Fail(err)
	}

	return web.Created(fulfillment)
}

func StoreRelease(r *web.Request) *web.Response {
	release, err := sites.Receive(r, r, apikeys.From(r).Name)
	if err != nil {
		return problems.Fail(err)
	}

	return web.Created(release)
}

func kept(q *db.Query) *db.Query { return q.WhereNull("deleted_at") }
