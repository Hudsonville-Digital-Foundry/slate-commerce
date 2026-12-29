// Package locations covers the places where the shop keeps its stock.
package locations

import (
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

func Index(r *web.Request) *web.Response {
	locations, err := models.Kept[models.Location]().OrderBy("position").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Settings/Locations", inertia.Props{"locations": locations})
}

type form struct {
	Name        string `json:"name"`
	SellsOnline bool   `json:"sells_online"`
	Position    int    `json:"position"`
	// Address is empty for a place that sends no parcels.
	Address models.Address `json:"address"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(255)))
}

func Store(r *web.Request) *web.Response {
	return save(r, models.Location{})
}

func Update(r *web.Request) *web.Response {
	location, err := models.Kept[models.Location]().FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	return save(r, location)
}

func save(r *web.Request, location models.Location) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	location.Name, location.SellsOnline, location.Position, location.Address = f.Name, f.SellsOnline, f.Position, nil

	if a := f.Address; !a.Empty() {
		if a.Address1 == "" || a.City == "" || a.PostalCode == "" || len(a.Country) != 2 {
			return web.Invalid("address", "An address needs a street, a city, a postal code and a two letter country code.")
		}

		a.Country = strings.ToUpper(a.Country)
		location.Address = new(db.NewJSON(a))
	}

	return respond.Saved(r, models.Save(r, location.ID, &location), "Location saved.")
}

func Destroy(r *web.Request) *web.Response {
	location, err := models.Kept[models.Location]().FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	stocked, err := model.Query[models.InventoryLevel]().WhereEq("location_id", location.ID).
		WhereRaw("(on_hand <> 0 and variant_id in (select id from variants where deleted_at is null) or committed <> 0)").Exists(r)
	if err != nil {
		return web.Fail(err)
	}

	others, err := models.Kept[models.Location]().WhereNe("id", location.ID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}

	if stocked || !others {
		return web.Invalid("location", "A location can only be deleted when it has no stock and there is another one.")
	}

	expecting, err := model.Query[models.PartOrder]().WhereEq("location_id", location.ID).WhereEq("status", models.PartsOrdered).Exists(r)
	if err != nil {
		return web.Fail(err)
	}

	if expecting {
		return web.Invalid("location", "Parts that you ordered are on their way there. Receive or close the order first.")
	}

	return respond.Saved(r, models.Delete[models.Location](r, location.ID), "Location deleted.")
}
