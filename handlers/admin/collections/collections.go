package collections

import (
	"context"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type row struct {
	models.Collection
	ProductCount int    `json:"product_count"`
	Thumbnail    string `json:"thumbnail_url"`
}

func Index(r *web.Request) *web.Response {
	found, err := model.Query[models.Collection]().With("stored_image").WhereEq("store_id", store.Managed(r).ID).
		OrderBy("title").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	counts, err := catalog.Counts(r, found, true)
	if err != nil {
		return web.Fail(err)
	}

	rows := make([]row, len(found))
	for i, c := range found {
		rows[i] = row{Collection: c, ProductCount: counts[c.ID]}
		if picture := c.Picture(); picture != nil {
			rows[i].Thumbnail = images.Thumbnail(r, *picture)
		}
	}

	return inertia.Render("Admin/Collections/Index", inertia.Props{"collections": rows})
}

func Create(r *web.Request) *web.Response {
	return edit(r, models.Collection{StoreID: store.Managed(r).ID, Rules: db.NewJSON([]models.CollectionRule{}), Sort: models.SortNewest}, nil)
}

type member struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	Thumbnail string `json:"thumbnail_url"`
	// Picked says that staff put the product here by hand.
	Picked bool `json:"picked"`
}

func Edit(r *web.Request) *web.Response {
	collection, err := model.FromRoute[models.Collection](r)
	if err != nil {
		return web.Fail(err)
	}

	query, err := catalog.In(models.Kept[models.Product]().Scope(models.SoldIn(collection.StoreID)), collection)
	if err != nil {
		return web.Fail(err)
	}

	found, err := catalog.Order(query.With("media.stored_image", "media.video.poster"), collection.Sort, "v.price").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	ids := make([]int64, len(found.Items()))
	for i, p := range found.Items() {
		ids[i] = p.ID
	}

	picked, err := pickedAmong(r, collection.ID, ids)
	if err != nil {
		return web.Fail(err)
	}

	return edit(r, collection, found.Map(func(p models.Product) member {
		m := member{ID: p.ID, Title: p.Title, Status: p.Status, Picked: picked[p.ID]}
		if pictures := images.Of(p); len(pictures) > 0 {
			m.Thumbnail = images.Thumbnail(r, pictures[0])
		}

		return m
	}))
}

func pickedAmong(ctx context.Context, collectionID int64, productIDs []int64) (map[int64]bool, error) {
	ids, err := db.Select[int64](ctx, "select product_id from collection_product where collection_id = ? and product_id = any(?)", collectionID, productIDs)

	picked := map[int64]bool{}
	for _, id := range ids {
		picked[id] = true
	}

	return picked, err
}

// How many tags the form suggests.
const suggestions = 500

func edit(r *web.Request, collection models.Collection, products any) *web.Response {
	tags, err := db.Select[string](r, `
		select tag from products p, jsonb_array_elements_text(case jsonb_typeof(p.tags) when 'array' then p.tags else '[]'::jsonb end) tag
		where p.deleted_at is null group by tag order by count(*) desc, tag limit ?`, suggestions)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Collections/Edit", inertia.Props{"collection": collection, "products": products, "tags": tags})
}

type form struct {
	Title          string                  `json:"title"`
	Handle         string                  `json:"handle"`
	Description    string                  `json:"description"`
	Conditions     []models.CollectionRule `json:"rules"`
	AnyRule        bool                    `json:"any_rule"`
	Sort           string                  `json:"sort"`
	ImageURL       string                  `json:"image_url"`
	ImageAlt       string                  `json:"image_alt"`
	SEOTitle       string                  `json:"seo_title"`
	SEODescription string                  `json:"seo_description"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(255)),
		rule.Field(&f.Handle, rule.Max(255)),
		rule.Field(&f.ImageURL, rule.Max(2000)),
		rule.Field(&f.ImageAlt, rule.Max(1000)),
		rule.Field(&f.SEOTitle, rule.Max(255)),
		rule.Field(&f.SEODescription, rule.Max(1000)),
	)
}

func Store(r *web.Request) *web.Response {
	return save(r, models.Collection{StoreID: store.Managed(r).ID}, "Collection added.")
}

func Update(r *web.Request) *web.Response {
	collection, err := model.FromRoute[models.Collection](r)
	if err != nil {
		return web.Fail(err)
	}

	return save(r, collection, "Collection saved.")
}

func save(r *web.Request, collection models.Collection, message string) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	collection.Title, collection.Handle, collection.Description = f.Title, f.Handle, f.Description
	collection.Rules, collection.AnyRule, collection.Sort = db.NewJSON(f.Conditions), f.AnyRule, f.Sort
	collection.ImageURL, collection.ImageAlt = f.ImageURL, f.ImageAlt
	collection.SEOTitle, collection.SEODescription = f.SEOTitle, f.SEODescription

	collection, err = catalog.SaveCollection(r, collection)

	return respond.Moved(r, err, "/admin/collections/"+strconv.FormatInt(collection.ID, 10), message)
}

func Destroy(r *web.Request) *web.Response {
	collection, err := model.FromRoute[models.Collection](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, catalog.DeleteCollection(r, collection), "/admin/collections", "Collection deleted. Its products are still there.")
}

// StoreCount says how many products rules would find, before they are saved.
func StoreCount(r *web.Request) *web.Response {
	f, err := r.JSON[struct {
		Rules   []models.CollectionRule `json:"rules"`
		AnyRule bool                    `json:"any_rule"`
	}]()
	if err != nil {
		return web.Fail(err)
	}

	rules := models.Collection{StoreID: store.Managed(r).ID, Rules: db.NewJSON(f.Rules), AnyRule: f.AnyRule}

	counts, err := catalog.Counts(r, []models.Collection{rules}, true)
	if err != nil {
		return problems.Fail(err)
	}

	return web.JSON(map[string]int{"products": counts[0]})
}

type pick struct {
	ProductID int64 `json:"product_id"`
}

func (p *pick) Rules() validation.Rules {
	return validation.For(p, rule.Field(&p.ProductID, rule.Required))
}

func StoreProduct(r *web.Request) *web.Response {
	collection, err := model.FromRoute[models.Collection](r)
	if err != nil {
		return web.Fail(err)
	}

	p, err := r.Validate[pick]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, catalog.Pick(r, collection, p.ProductID), "Product added.")
}

func DestroyProduct(r *web.Request) *web.Response {
	collection, err := model.FromRoute[models.Collection](r)
	if err != nil {
		return web.Fail(err)
	}

	product, err := model.FromRoute[models.Product](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, catalog.Unpick(r, collection, product.ID), "Product taken out. If the rules find it, it's still here.")
}
