// Package listings puts products up for sale on marketplaces, such as eBay.
package listings

import (
	"fmt"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

const maxTitle = 80

func Edit(r *web.Request) *web.Response {
	product, err := models.Kept[models.Product]().FromRoute(r, "product")
	if err != nil {
		return web.Fail(err)
	}

	connection, err := model.FromRoute[models.SyncConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}

	found := []models.Product{product}
	if err := catalog.Load(r, found); err != nil {
		return web.Fail(err)
	}
	product = found[0]

	listings, err := model.Query[models.SyncListing]().WhereEq("sync_connection_id", connection.ID).WhereEq("product_id", product.ID).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	variantID, _ := strconv.ParseInt(r.URL.Query().Get("variant"), 10, 64)
	details := suggest(product, variantID)

	existing := false
	for _, l := range listings {
		if l.VariantID == nil && variantID == 0 || l.VariantID != nil && *l.VariantID == variantID {
			details, existing = l.Details.V, true
		}
	}

	if !existing {
		// Whoever sells more of the same kind makes the same choices again...
		similar, err := model.Query[models.SyncListing]().WhereEq("sync_connection_id", connection.ID).
			OrderByRaw("exists (select 1 from products p where p.id = sync_listings.product_id and p.product_type = ?) desc", product.ProductType).
			OrderByDesc("id").First(r)
		if err != nil && !db.IsNotFound(err) {
			return web.Fail(err)
		}

		if err == nil {
			last := similar.Details.V
			details.CategoryID, details.CategoryName, details.Condition, details.Terms = last.CategoryID, last.CategoryName, last.Condition, last.Terms
		}
	}

	return inertia.Render("Admin/Products/Listing", inertia.Props{
		"product": product, "connection": connection, "listings": listings, "variant_id": variantID, "details": details,
	})
}

// suggest fills in what Slate knows already.
func suggest(product models.Product, variantID int64) connector.ListingDetails {
	title := product.Title
	specifics := map[string]string{}

	if product.Vendor != "" {
		specifics["Brand"] = product.Vendor
	}

	for _, v := range product.Variants {
		if v.ID != variantID {
			continue
		}

		for i, value := range v.OptionValues.V {
			title += " " + value
			specifics[product.Options.V[i].Name] = value
		}
	}

	if letters := []rune(title); len(letters) > maxTitle {
		title = string(letters[:maxTitle])
	}

	return connector.ListingDetails{Title: title, Specifics: specifics, ConditionDetails: map[string]string{}, Terms: map[string]string{}}
}

type form struct {
	VariantID *int64                   `json:"variant_id"`
	Details   connector.ListingDetails `json:"details"`
}

func Update(r *web.Request) *web.Response {
	product, err := models.Kept[models.Product]().FromRoute(r, "product")
	if err != nil {
		return web.Fail(err)
	}

	connection, err := model.FromRoute[models.SyncConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[form]()
	if err != nil {
		return web.Fail(err)
	}

	_, err = syncing.SaveListing(r, connection, product.ID, f.VariantID, f.Details)

	return respond.Moved(r, err, page(product.ID, connection.ID, f.VariantID), "Slate is sending this to "+connection.Name+".")
}

func Destroy(r *web.Request) *web.Response {
	listing, err := model.FromRoute[models.SyncListing](r, "listing")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, syncing.EndListing(r, listing), page(listing.ProductID, listing.SyncConnectionID, listing.VariantID), "Slate is taking this off sale.")
}

func page(productID, connectionID int64, variantID *int64) string {
	path := fmt.Sprintf("/admin/products/%d/listings/%d", productID, connectionID)
	if variantID != nil {
		path += fmt.Sprintf("?variant=%d", *variantID)
	}

	return path
}

func IndexCategories(r *web.Request) *web.Response {
	connection, err := model.FromRoute[models.SyncConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}

	found, err := syncing.Categories(r, connection, r.URL.Query().Get("search"))
	if err != nil {
		return problems.Fail(err)
	}

	return web.JSON(found)
}

func ShowRequirements(r *web.Request) *web.Response {
	connection, err := model.FromRoute[models.SyncConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}

	needed, err := syncing.Requirements(r, connection, r.URL.Query().Get("category"))
	if err != nil {
		return problems.Fail(err)
	}

	return web.JSON(needed)
}
