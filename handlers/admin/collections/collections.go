package collections

import (
	"cmp"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type row struct {
	models.Collection
	ProductCount int64 `json:"product_count"`
}

func Index(r *web.Request) *web.Response {
	found, err := db.Select[row](r, `
		select c.*, (select count(*) from collection_product cp where cp.collection_id = c.id) as product_count
		from collections c where c.store_id = ? order by c.title, c.id`, store.Managed(r).ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Collections", inertia.Props{"collections": found})
}

type form struct {
	Title       string `json:"title"`
	Handle      string `json:"handle"`
	Description string `json:"description"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Title, rule.Required, rule.Max(255)), rule.Field(&f.Handle, rule.Max(255)))
}

func Store(r *web.Request) *web.Response {
	return save(r, models.Collection{StoreID: store.Managed(r).ID})
}

func Update(r *web.Request) *web.Response {
	collection, err := model.FromRoute[models.Collection](r)
	if err != nil {
		return web.Fail(err)
	}

	return save(r, collection)
}

func save(r *web.Request, collection models.Collection) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	collection.Title = f.Title
	collection.Handle = catalog.Handle(cmp.Or(f.Handle, f.Title))
	collection.Description = f.Description

	err = models.Save(r, collection.ID, &collection)
	if db.IsUniqueViolation(err) {
		return web.Invalid("handle", "Another collection already has this handle. Stores can't share one.")
	}

	return respond.Saved(r, err, "Collection saved.")
}

func Destroy(r *web.Request) *web.Response {
	collection, err := model.FromRoute[models.Collection](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &collection), "Collection deleted. Its products are still there.")
}
