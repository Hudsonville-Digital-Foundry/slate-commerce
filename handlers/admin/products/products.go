package products

import (
	"errors"
	"log/slog"
	"os"
	"path"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/plans"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
	"github.com/hudsonville-digital-foundry/slate-commerce/tax"
)

type filters struct {
	Search  string `json:"search"`
	Status  string `json:"status"`
	StoreID int64  `json:"store_id"`
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	found, err := models.Kept[models.Product]().
		WhereContainsIf(f.Search != "", "title", f.Search).
		WhereEqIf(f.Status != "", "status", f.Status).
		When(f.StoreID != 0, models.SoldIn(f.StoreID)).
		OrderByDesc("id").Paginate(r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}

	if err := catalog.Load(r, found.Items(), "variants.contents", "stores"); err != nil {
		return web.Fail(err)
	}
	for i, p := range found.Items() {
		found.Items()[i].StoreIDs = p.SoldBy()
	}

	var ids []int64
	for _, p := range found.Items() {
		for _, v := range p.Variants {
			ids = append(ids, v.ID)
		}
	}

	available, err := inventory.Available(r, ids)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Products/Index", inertia.Props{"products": found, "available": available, "filters": f})
}

func Create(r *web.Request) *web.Response {
	return edit(r, catalog.Product{
		Status: models.ProductDraft, Tags: []string{}, Options: []string{}, Media: []catalog.Medium{}, CollectionIDs: []int64{}, PlanIDs: []int64{},
		StoreIDs: []int64{store.Managed(r).ID},
		Variants: []catalog.Variant{{OptionValues: []string{}, TrackInventory: true, RequiresShipping: true, Taxable: true}},
	})
}

func Edit(r *web.Request) *web.Response {
	product, err := models.Kept[models.Product]().FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	found := []models.Product{product}
	if err := catalog.Load(r, found, "variants.downloads", "variants.contents.variant.product", "collections", "stores", "plans"); err != nil {
		return web.Fail(err)
	}

	described := catalog.Describe(found[0])
	described.StoreIDs = found[0].SoldBy()

	described.PlanIDs = []int64{}
	for _, plan := range found[0].Plans {
		described.PlanIDs = append(described.PlanIDs, plan.ID)
	}

	return edit(r, described)
}

func edit(r *web.Request, product catalog.Product) *web.Response {
	collections, err := model.Query[models.Collection]().OrderBy("title").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	ways := []models.SubscriptionPlan{}
	if on, err := module.Enabled(r, plans.Module); err != nil {
		return web.Fail(err)
	} else if on {
		if ways, err = plans.All(r); err != nil {
			return web.Fail(err)
		}
	}

	provider, _, err := module.From(r).Tax(r)
	if err != nil {
		return web.Fail(err)
	}

	_, classifies := provider.(tax.Classifier)

	marketplaces, err := syncing.Marketplaces(r)
	if err != nil {
		return web.Fail(err)
	}

	listings, err := model.Query[models.SyncListing]().WhereEq("product_id", product.ID).WhereNe("status", models.ListingEnded).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	if !access.From(r).Can(access.ViewCosts) {
		product.HideCosts()
	}

	return inertia.Render("Admin/Products/Edit", inertia.Props{
		"product": product, "collections": collections, "has_tax_codes": classifies, "marketplaces": marketplaces, "listings": listings, "plans": ways,
	})
}

// read takes what staff filled in. Those who can't see costs can't change them
// either.
func read(r *web.Request) (catalog.Product, error) {
	input, err := r.JSON[catalog.Product]()
	if !access.From(r).Can(access.ViewCosts) {
		input.HideCosts()
	}

	return input, err
}

func Store(r *web.Request) *web.Response {
	input, err := read(r)
	if err != nil {
		return web.Fail(err)
	}

	if err := catalog.CheckTaxCode(r, input.TaxCode); err != nil {
		return respond.Saved(r, err, "")
	}

	input.ID = 0
	product, err := catalog.Save(r, input)

	return respond.Moved(r, err, "/admin/products/"+strconv.FormatInt(product.ID, 10), "Product created.")
}

func Update(r *web.Request) *web.Response {
	product, err := models.Kept[models.Product]().FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	input, err := read(r)
	if err != nil {
		return web.Fail(err)
	}

	if err := catalog.CheckTaxCode(r, input.TaxCode); err != nil {
		return respond.Saved(r, err, "")
	}

	input.ID = product.ID
	_, err = catalog.Save(r, input)

	return respond.Saved(r, err, "Product saved.")
}

func Destroy(r *web.Request) *web.Response {
	product, err := models.Kept[models.Product]().FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, catalog.Delete(r, product), "/admin/products", "Product deleted.")
}

type upload struct {
	Image *web.Upload `json:"image"`
}

func (u *upload) Rules() validation.Rules {
	return validation.For(u, rule.Field(&u.Image, rule.Required, rule.Mimes("jpg", "png", "webp", "gif", "avif"), rule.Max(10*1024)))
}

// StoreImage keeps an image and returns its address, for the product form to
// save with the rest.
func StoreImage(r *web.Request) *web.Response {
	form, err := r.Validate[upload]()
	if err != nil {
		return web.Fail(err)
	}

	contents, err := os.ReadFile(form.Image.Path())
	if err != nil {
		return web.Fail(err)
	}

	stored, err := images.Keep(r, contents, form.Image.Extension())
	if errors.Is(err, images.ErrDamaged) {
		return web.Invalid("image", "This image is damaged. Save it again in an image editor, then upload that.")
	}
	if err != nil {
		slog.ErrorContext(r, "an image could not be stored", "error", err)

		return web.Invalid("image", "Slate couldn't store the image. The log says why.")
	}

	image := models.ProductMedium{URL: images.URL(stored), StoredImage: &stored}

	return web.Created(catalog.Medium{URL: image.URL, Thumbnail: images.Thumbnail(r, image)})
}

type download struct {
	File *web.Upload `json:"file"`
}

func (d *download) Rules() validation.Rules {
	return validation.For(d, rule.Field(&d.File, rule.Required, rule.Max(catalog.LargestDownload/1024)))
}

// StoreDownload keeps a file that shoppers will buy, and answers with what to
// save it with on a variant.
func StoreDownload(r *web.Request) *web.Response {
	form, err := r.Validate[download]()
	if err != nil {
		return web.Fail(err)
	}

	folder, name := path.Split(catalog.NewDownloadPath(form.File.Name))

	file, err := form.File.StoreAs(r, catalog.DownloadDisk(), folder, name)
	if err != nil {
		return web.Fail(err)
	}

	return web.Created(catalog.Download{Name: form.File.Name, File: file, Size: form.File.Size})
}
