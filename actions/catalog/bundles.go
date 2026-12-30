package catalog

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
)

const (
	maxBundleItems    = 50
	maxBundleQuantity = 1000
)

// BundleItem is something in a bundle. Only VariantID and Quantity are saved,
// and the rest is for showing.
type BundleItem struct {
	VariantID    int64  `json:"variant_id"`
	Quantity     int64  `json:"quantity"`
	ProductID    int64  `json:"product_id"`
	Title        string `json:"title"`
	VariantTitle string `json:"variant_title"`
	SKU          string `json:"sku"`
	Price        int64  `json:"price"`
}

// NameOf is what a variant with its product is called, such as Mug (Blue).
func NameOf(v models.Variant) string {
	if title := TitleIn(v); title != "" {
		return v.Product.Title + " (" + title + ")"
	}

	return v.Product.Title
}

// TitleIn is the title of a variant with its product, or empty for the only one
// that the product has.
func TitleIn(v models.Variant) string {
	if len(v.Product.Options.V) == 0 {
		return ""
	}

	return v.Title
}

func describeContents(contents []models.BundleItem) []BundleItem {
	if contents == nil {
		return nil
	}

	models.SortContents(contents)

	described := make([]BundleItem, len(contents))
	for i, c := range contents {
		described[i] = BundleItem{
			VariantID: c.VariantID, Quantity: c.Quantity, ProductID: c.Variant.ProductID, Title: c.Variant.Product.Title,
			VariantTitle: TitleIn(*c.Variant), SKU: c.Variant.SKU, Price: c.Variant.Price,
		}
	}

	return described
}

// lockBundles lets one change to bundles, or to what is in them, happen at a
// time. Each of them can touch the other's products.
func lockBundles(ctx context.Context, product Product) error {
	bundled := slices.ContainsFunc(product.Variants, func(v Variant) bool { return len(v.Bundle) > 0 })
	if !bundled && product.ID != 0 {
		var err error
		if bundled, err = db.SelectOne[bool](ctx, `
			select exists (select 1 from bundle_items b join variants v on v.id in (b.bundle_id, b.variant_id) where v.product_id = ?)`, product.ID); err != nil {
			return err
		}
	}
	if !bundled {
		return nil
	}

	_, err := db.Exec(ctx, "select pg_advisory_xact_lock(hashtext('slate-bundles'))")

	return err
}

// saveContents replaces what is in a bundle. An empty list makes it a usual
// variant again.
func saveContents(ctx context.Context, bundle models.Variant, items []BundleItem, field string) error {
	before, err := model.Query[models.BundleItem]().WhereEq("bundle_id", bundle.ID).OrderBy("position").OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	same := slices.EqualFunc(before, items, func(a models.BundleItem, b BundleItem) bool {
		return a.VariantID == b.VariantID && a.Quantity == b.Quantity
	})
	if same {
		return nil
	}

	if len(items) > 0 {
		if err := checkContents(ctx, bundle, items, field, len(before) == 0); err != nil {
			return err
		}
	}

	if _, err := model.Query[models.BundleItem]().WhereEq("bundle_id", bundle.ID).Delete(ctx); err != nil {
		return err
	}

	rows := make([]models.BundleItem, len(items))
	for i, item := range items {
		rows[i] = models.BundleItem{BundleID: bundle.ID, VariantID: item.VariantID, Quantity: item.Quantity, Position: i}
	}
	if len(rows) > 0 {
		return model.InsertMany(ctx, rows)
	}

	// Whoever follows the stock has to hear that there is none of its own...
	_, err = db.Exec(ctx, `
		insert into inventory_levels (variant_id, location_id, created_at, updated_at)
		select ?::bigint, id, now(), now() from locations where deleted_at is null
		on conflict (variant_id, location_id) do update set updated_at = excluded.updated_at`, bundle.ID)

	return err
}

func checkContents(ctx context.Context, bundle models.Variant, items []BundleItem, field string, isNew bool) error {
	if len(items) > maxBundleItems {
		return &Problem{field, fmt.Sprintf("A bundle can have up to %d different things in it.", maxBundleItems)}
	}

	ids := make([]int64, len(items))
	for i, item := range items {
		at := field + "." + strconv.Itoa(i)

		switch {
		case item.VariantID == bundle.ID:
			return &Problem{at, "A bundle can't be in itself."}
		case slices.Contains(ids, item.VariantID):
			return &Problem{at, "This is in the bundle twice. Change how many there are instead."}
		case item.Quantity < 1 || item.Quantity > maxBundleQuantity:
			return &Problem{at, "Enter a quantity between 1 and 1,000."}
		}
		ids[i] = item.VariantID
	}

	found, err := models.Kept[models.Variant]().WhereIn("id", ids).With("product").Get(ctx)
	if err != nil {
		return err
	}

	nested, err := inventory.Bundled(ctx, ids...)
	if err != nil {
		return err
	}

	consigned, err := model.Query[models.ConsignmentItem]().WhereIn("variant_id", append(ids, bundle.ID)).Pluck[int64](ctx, "variant_id")
	if err != nil {
		return err
	}

	if slices.Contains(consigned, bundle.ID) {
		return &Problem{field, "This is on consignment, so it can't be a bundle."}
	}

	for i, id := range ids {
		at := field + "." + strconv.Itoa(i)

		n := slices.IndexFunc(found, func(v models.Variant) bool { return v.ID == id })
		switch {
		case n < 0:
			return &Problem{at, "Slate doesn't have this product anymore. Take it out of the bundle."}
		case slices.Contains(nested, id):
			return &Problem{at, NameOf(found[n]) + " is a bundle too. Add what's in it instead."}
		case slices.Contains(consigned, id):
			return &Problem{at, NameOf(found[n]) + " is on consignment, so it can only be sold by itself."}
		}
	}

	if !isNew {
		return nil
	}

	if name, err := partOf(ctx, []int64{bundle.ID}); err != nil || name != "" {
		if err == nil {
			err = &Problem{field, "This is in the bundle " + name + ", so it can't be a bundle itself."}
		}

		return err
	}

	stocked, err := model.Query[models.InventoryLevel]().WhereEq("variant_id", bundle.ID).WhereRaw("(on_hand <> 0 or committed <> 0)").Exists(ctx)
	if err == nil && stocked {
		err = &Problem{field, "You still have stock of this. A bundle uses the stock of what's in it, so set this one's stock to 0 first."}
	}

	return err
}

// partOf names a bundle that has one of the variants in it, or is empty.
func partOf(ctx context.Context, variantIDs []int64) (string, error) {
	found, err := model.Query[models.BundleItem]().WhereIn("variant_id", variantIDs).OrderBy("bundle_id").First(ctx)
	if db.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	bundle, err := model.Query[models.Variant]().With("product").Find(ctx, found.BundleID)
	if err != nil {
		return "", err
	}

	return NameOf(bundle), nil
}

// settleBundles works out what follows from the contents of bundles, after a
// product was saved that is one or that is in one. Other products that changed
// are announced.
func settleBundles(ctx context.Context, productID int64, variantIDs []int64) error {
	products, err := db.Select[int64](ctx, `
		update variants v set track_inventory = c.tracked, made_to_order = c.made, requires_shipping = c.ships, weight_grams = c.weight, updated_at = now()
		from (
			select b.bundle_id, bool_or(p.track_inventory) as tracked, bool_or(p.requires_shipping) as ships,
				bool_or(p.track_inventory) and bool_and(p.made_to_order or not p.track_inventory) as made,
				least(sum(case when p.requires_shipping then p.weight_grams * b.quantity else 0 end), ?)::bigint as weight
			from bundle_items b join variants p on p.id = b.variant_id
			where b.bundle_id in (select bundle_id from bundle_items where bundle_id = any(?) or variant_id = any(?))
			group by b.bundle_id
		) c
		where c.bundle_id = v.id and (v.track_inventory, v.made_to_order, v.requires_shipping, v.weight_grams) is distinct from (c.tracked, c.made, c.ships, c.weight)
		returning v.product_id`, heaviest, variantIDs, variantIDs)
	if err != nil {
		return err
	}

	slices.Sort(products)
	for _, id := range slices.Compact(products) {
		if id == productID {
			continue
		}

		product, err := model.Find[models.Product](ctx, id)
		if err != nil {
			return err
		}

		if err := model.Update(ctx, &product, db.Values{"updated_at": date.Now(ctx)}); err != nil {
			return err
		}

		if err := outbox.Publish(ctx, outbox.ProductUpdated, about(product)); err != nil {
			return err
		}
	}

	return nil
}
