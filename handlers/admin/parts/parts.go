// Package parts is where staff see and order what they repair things with.
package parts

import (
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/parts"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type filters struct {
	Search string `json:"search"`
	// ID finds one of them, or everything when it is 0.
	ID int64 `json:"id,omitzero"`
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	found, err := model.Query[models.Part]().With("supplier", "variant.product", "variant.levels").
		WhereRaw(`variant_id in (
			select v.id from variants v join products p on p.id = v.product_id
			where v.deleted_at is null and p.deleted_at is null
				and strpos(lower(p.title || ' ' || v.title || ' ' || v.sku || ' ' || parts.supplier_sku), lower(?)) > 0)`, strings.TrimSpace(f.Search)).
		When(f.ID != 0, func(q *model.Builder[models.Part]) *model.Builder[models.Part] { return q.WhereEq("id", f.ID) }).
		OrderByDesc("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	suppliers, err := model.Query[models.Supplier]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	needs, err := parts.Needs(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Parts/Index", inertia.Props{"parts": found, "suppliers": suppliers, "needed": len(needs), "filters": f})
}

type partForm struct {
	parts.Details

	// VariantID is a product that the store has, or nil to add one with the title.
	VariantID *int64 `json:"variant_id"`
	Title     string `json:"title"`
	SKU       string `json:"sku"`
	Price     int64  `json:"price"`
}

func (f *partForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Max(255)),
		rule.Field(&f.SKU, rule.Max(100)),
		rule.Field(&f.SupplierSKU, rule.Max(100)),
	)
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[partForm]()
	if err != nil {
		return web.Fail(err)
	}

	if f.VariantID != nil {
		err = parts.Add(r, *f.VariantID, f.Details)
	} else {
		err = parts.AddNew(r, parts.New{Title: f.Title, SKU: f.SKU, Price: f.Price}, f.Details)
	}

	return respond.Saved(r, err, "Part added.")
}

func Update(r *web.Request) *web.Response {
	part, err := model.FromRoute[models.Part](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[partForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, parts.Update(r, &part, f.Details), "Part saved.")
}

// Destroy takes a product off the list of parts. The product stays.
func Destroy(r *web.Request) *web.Response {
	part, err := model.FromRoute[models.Part](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &part), "Taken off the list of parts.")
}

type supplierForm struct {
	Name    string `json:"name"`
	Contact string `json:"contact"`
}

func (f *supplierForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(255)), rule.Field(&f.Contact, rule.Max(255)))
}

func StoreSupplier(r *web.Request) *web.Response {
	f, err := r.Validate[supplierForm]()
	if err != nil {
		return web.Fail(err)
	}

	err = model.Create(r, &models.Supplier{Name: strings.TrimSpace(f.Name), Contact: strings.TrimSpace(f.Contact)})

	return respond.Saved(r, named(err), "Supplier added.")
}

func UpdateSupplier(r *web.Request) *web.Response {
	supplier, err := model.FromRoute[models.Supplier](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[supplierForm]()
	if err != nil {
		return web.Fail(err)
	}

	err = model.Update(r, &supplier, db.Values{"name": strings.TrimSpace(f.Name), "contact": strings.TrimSpace(f.Contact)})

	return respond.Saved(r, named(err), "Supplier saved.")
}

func named(err error) error {
	if db.IsUniqueViolation(err) {
		return &parts.Problem{Field: "name", Message: "There is a supplier with this name already."}
	}

	return err
}
