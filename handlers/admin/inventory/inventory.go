package inventory

import (
	"crypto/rand"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type filters struct {
	Search string `json:"search"`
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	variants, err := models.Kept[models.Variant]().WhereEq("track_inventory", true).
		WhereRaw("id not in (select bundle_id from bundle_items)").
		When(f.Search == "", leaveOutSold).
		When(f.Search != "", func(q *model.Builder[models.Variant]) *model.Builder[models.Variant] {
			return q.WhereGroup(func(q *model.Builder[models.Variant]) *model.Builder[models.Variant] {
				return q.WhereContains("sku", f.Search).
					OrHasWhere("product", func(p *model.Builder[models.Product]) *model.Builder[models.Product] {
						return p.WhereContains("title", f.Search)
					})
			})
		}).
		With("product", "levels").OrderBy("product_id").OrderBy("position").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	locations, err := models.Kept[models.Location]().OrderBy("position").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Inventory/Index", inertia.Props{"variants": variants, "locations": locations, "filters": f})
}

// leaveOutSold keeps one-of-a-kind copies that sold from filling the list. A
// search still finds them.
func leaveOutSold(q *model.Builder[models.Variant]) *model.Builder[models.Variant] {
	return q.WhereRaw("not " + inventory.SoldSQL)
}

// Show lists what happened to a variant's stock.
func Show(r *web.Request) *web.Response {
	variant, err := model.Query[models.Variant]().With("product", "levels.location").FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	movements, err := model.Query[models.InventoryMovement]().WhereEq("variant_id", variant.ID).
		With("location", "order", "user").OrderByDesc("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	// Stores share their stock, but not everyone may see the orders behind a change...
	may := access.From(r)
	for i, m := range movements.Items() {
		if m.Order != nil && !(may.Can(access.ViewOrders) && may.InStore(m.Order.StoreID)) {
			movements.Items()[i].Order = nil
		}
	}

	return inertia.Render("Admin/Inventory/Show", inertia.Props{"variant": variant, "movements": movements})
}

type count struct {
	VariantID  int64  `json:"variant_id"`
	LocationID int64  `json:"location_id"`
	OnHand     int64  `json:"on_hand"`
	Reason     string `json:"reason"`
}

func (c *count) Rules() validation.Rules {
	return validation.For(c,
		rule.Field(&c.VariantID, rule.Required, rule.Exists("variants", "id").WhereGroup(kept)),
		rule.Field(&c.LocationID, rule.Required, rule.Exists("locations", "id").WhereGroup(kept)),
		rule.Field(&c.OnHand, rule.Between(int64(-1_000_000), int64(1_000_000))),
		rule.Field(&c.Reason, rule.Max(100)),
	)
}

func Update(r *web.Request) *web.Response {
	f, err := r.Validate[count]()
	if err != nil {
		return web.Fail(err)
	}

	bundle, err := inventory.IsBundle(r, f.VariantID)
	if err != nil {
		return web.Fail(err)
	}
	if bundle {
		return web.Invalid("variant_id", "This is a bundle, so it has no stock of its own. Count what's in it instead.")
	}

	err = inventory.SetOnHand(r, f.OnHand, inventory.Movement{
		VariantID: f.VariantID, LocationID: f.LocationID, Reason: f.Reason, Key: "count:" + rand.Text(),
		Cause: inventory.Cause{UserID: &models.CurrentUser(r).ID},
	})

	return respond.Saved(r, err, "Stock updated.")
}

func kept(q *db.Query) *db.Query { return q.WhereNull("deleted_at") }
