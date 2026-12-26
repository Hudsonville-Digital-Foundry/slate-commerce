// Package slate connects this store's own catalog to the sync engine, as one
// system among the others.
package slate

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/videos"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

// stockSource marks changes that the sync engine made in the stock ledger.
const stockSource = "sync"

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{ID: syncing.SlateConnector, Name: "Slate", Description: "This store's own products and stock."}
}

func (m Module) Register(app *module.Registrar) error {
	app.Connector(m)

	return nil
}

func (Module) Traits() connector.Traits {
	fields := slices.Concat(connector.ProductFields, []connector.Field{
		connector.SKU, connector.Barcode, connector.Price, connector.CompareAtPrice, connector.Cost, connector.Stock,
	})

	// Changes are announced right away, so looking for them is only a
	// safeguard...
	return connector.Traits{Reads: fields, Writes: fields, Creates: true, Single: true, Every: 5 * time.Minute}
}

func (Module) Open(*connector.Account) connector.Client { return client{} }

type client struct{}

func (client) Check(ctx context.Context) (connector.Profile, error) {
	s := store.First(ctx)

	return connector.Profile{ID: syncing.SlateConnector, Name: s.Name, Currency: s.Currency}, nil
}

func (client) Locations(ctx context.Context) ([]connector.Location, error) {
	found, err := models.Kept[models.Location]().OrderBy("position").OrderBy("id").Get(ctx)

	locations := make([]connector.Location, len(found))
	for i, l := range found {
		locations[i] = connector.Location{ID: text(l.ID), Name: l.Name}
	}

	return locations, err
}

const pageSize = 100

func (client) Read(ctx context.Context, since time.Time, yield func(connector.Batch) error) error {
	for last := int64(0); ; {
		products, err := models.Kept[models.Product]().WhereGt("id", last).WhereGe("updated_at", since).OrderBy("id").Limit(pageSize).Get(ctx)
		if err != nil {
			return err
		}
		if len(products) == 0 {
			break
		}
		last = products[len(products)-1].ID

		if err := catalog.Load(ctx, products); err != nil {
			return err
		}

		var batch connector.Batch
		for _, p := range products {
			batch.Products = append(batch.Products, describe(ctx, p))
		}

		if err := yield(batch); err != nil {
			return err
		}
	}

	for last := int64(0); ; {
		levels, err := db.Select[models.InventoryLevel](ctx, `
			select l.* from inventory_levels l join variants v on v.id = l.variant_id join locations o on o.id = l.location_id
			where v.track_inventory and v.deleted_at is null and o.deleted_at is null and v.id not in (select bundle_id from bundle_items) and l.id > ? and l.updated_at >= ? order by l.id limit ?`, last, since, pageSize)
		if err != nil {
			return err
		}
		if len(levels) == 0 {
			break
		}
		last = levels[len(levels)-1].ID

		var batch connector.Batch
		for _, l := range levels {
			batch.Levels = append(batch.Levels, connector.Level{VariantID: text(l.VariantID), LocationID: text(l.LocationID), Quantity: l.Available()})
		}

		if err := yield(batch); err != nil {
			return err
		}
	}

	return readBundles(ctx, since, yield)
}

// readBundles reads how many there are of each bundle, which changes along with
// what is in it.
func readBundles(ctx context.Context, since time.Time, yield func(connector.Batch) error) error {
	bundles, err := db.Select[int64](ctx, `
		select distinct b.bundle_id from bundle_items b join variants v on v.id = b.bundle_id
		where v.track_inventory and v.deleted_at is null order by b.bundle_id`)
	if err != nil {
		return err
	}

	for ids := range slices.Chunk(bundles, pageSize) {
		levels, err := db.Select[connector.Level](ctx, `
			select variant_id::text, location_id::text, on_hand as quantity from stock_levels
			where variant_id = any(?) and updated_at >= ? order by variant_id, location_id`, ids, since)
		if err != nil {
			return err
		}
		if len(levels) == 0 {
			continue
		}

		if err := yield(connector.Batch{Levels: levels}); err != nil {
			return err
		}
	}

	return nil
}

func describe(ctx context.Context, p models.Product) connector.Product {
	d := catalog.Describe(p)

	pictures := []string{}
	for _, image := range d.Pictures() {
		pictures = append(pictures, store.First(ctx).Absolute(image.URL))
	}

	described := connector.Product{ID: text(p.ID), Options: d.Options, Fields: connector.Fields{
		connector.Title: d.Title, connector.Description: images.AbsoluteIn(ctx, d.Description), connector.Vendor: d.Vendor, connector.ProductType: d.ProductType,
		connector.Tags: connector.TagList(d.Tags), connector.Images: connector.List(pictures), connector.Videos: connector.List(origins(ctx, p.Media)), connector.Status: d.Status,
	}}

	for _, v := range d.Variants {
		fields := connector.Fields{
			connector.SKU: v.SKU, connector.Barcode: v.Barcode, connector.Price: connector.Amount(v.Price), connector.CompareAtPrice: "", connector.Cost: "",
		}
		if v.CompareAtPrice != nil {
			fields[connector.CompareAtPrice] = connector.Amount(*v.CompareAtPrice)
		}
		if cost := v.Cost.Amount; cost != nil {
			fields[connector.Cost] = connector.Amount(*cost)
		}

		described.Variants = append(described.Variants, connector.Variant{
			ID: text(v.ID), Fields: fields, OptionValues: v.OptionValues, Untracked: !v.TrackInventory,
		})
	}

	return described
}

// origins are the addresses that a product's videos come from. A connection
// that Slate copied a video from still knows it by that.
func origins(ctx context.Context, images []models.ProductMedium) []string {
	found := []string{}
	for _, image := range images {
		if image.Video != nil {
			found = append(found, store.First(ctx).Absolute(videos.Origin(*image.Video)))
		}
	}

	return found
}

func (client) Save(ctx context.Context, change connector.ProductChange) (connector.Product, error) {
	saved, err := db.TransactionValue(ctx, func(ctx context.Context) (models.Product, error) {
		product, existing := catalog.Product{Options: change.Options, StoreIDs: change.StoreIDs}, []models.ProductMedium{}

		if change.ID != "" {
			found, err := models.Kept[models.Product]().LockForUpdate().Find(ctx, change.ID)
			if db.IsNotFound(err) {
				return found, &connector.Problem{Message: "Slate doesn't have this product anymore."}
			}
			if err != nil {
				return found, err
			}

			if err := model.Load(ctx, &found, "media.stored_image", "media.video", "variants", "collections"); err != nil {
				return found, err
			}

			product = catalog.Describe(found)
			existing = found.Media
		}

		apply(ctx, &product, existing, change.Fields)

		for _, v := range change.Variants {
			at := slices.IndexFunc(product.Variants, func(existing catalog.Variant) bool { return text(existing.ID) == v.ID })
			if at < 0 {
				if v.ID != "" {
					return models.Product{}, &connector.Problem{Message: "Slate doesn't have this variant anymore."}
				}

				at = len(product.Variants)
				product.Variants = append(product.Variants, catalog.Variant{
					OptionValues: v.OptionValues, TrackInventory: true, RequiresShipping: true, Taxable: true,
				})
			}

			applyVariant(&product.Variants[at], v.Fields)
		}

		if change.ID == "" {
			handle, err := freeHandle(ctx, product.Title)
			if err != nil {
				return models.Product{}, err
			}
			product.Handle = handle
		}

		return catalog.Save(ctx, product)
	})
	if refused, ok := errors.AsType[*catalog.Problem](err); ok {
		err = &connector.Problem{Message: refused.Message}
	}
	if err != nil {
		return connector.Product{}, err
	}

	products := []models.Product{saved}
	if err := catalog.Load(ctx, products); err != nil {
		return connector.Product{}, err
	}

	return describe(ctx, products[0]), nil
}

func apply(ctx context.Context, product *catalog.Product, existing []models.ProductMedium, fields connector.Fields) {
	for field, target := range map[connector.Field]*string{
		connector.Title: &product.Title, connector.Description: &product.Description, connector.Vendor: &product.Vendor,
		connector.ProductType: &product.ProductType, connector.Status: &product.Status,
	} {
		if value, ok := fields[field]; ok {
			*target = value
		}
	}

	if tags, ok := fields[connector.Tags]; ok {
		product.Tags = connector.Split(tags)
	}

	// What stays keeps its description...
	known := map[string]catalog.Medium{}
	for i, image := range product.Media {
		known[store.First(ctx).Absolute(image.URL)] = image
		if video := existing[i].Video; video != nil {
			known[store.First(ctx).Absolute(videos.Origin(*video))] = image
		}
	}

	named := func(addresses string) []catalog.Medium {
		images := []catalog.Medium{}
		for _, address := range connector.Split(addresses) {
			image, ok := known[address]
			if !ok {
				image.URL = address
			}

			images = append(images, image)
		}

		return images
	}

	if addresses, ok := fields[connector.Images]; ok {
		product.SetPictures(named(addresses))
	}

	if addresses, ok := fields[connector.Videos]; ok {
		product.SetVideos(slices.DeleteFunc(named(addresses), func(i catalog.Medium) bool { return !videos.Is(i.URL) }))
	}
}

func applyVariant(variant *catalog.Variant, fields connector.Fields) {
	if sku, ok := fields[connector.SKU]; ok {
		variant.SKU = sku
	}

	if barcode, ok := fields[connector.Barcode]; ok {
		variant.Barcode = barcode
	}

	if price, ok := fields[connector.Price]; ok {
		variant.Price = connector.ParseAmount(price)
	}

	if before, ok := fields[connector.CompareAtPrice]; ok {
		if variant.CompareAtPrice = nil; before != "" {
			variant.CompareAtPrice = new(connector.ParseAmount(before))
		}
	}

	if cost, ok := fields[connector.Cost]; ok {
		variant.Cost = catalog.Cost{Set: true}

		// Lightspeed says 0 for an item that nobody gave a cost...
		if amount := connector.ParseAmount(cost); amount != 0 {
			variant.Cost.Amount = &amount
		}
	}
}

func freeHandle(ctx context.Context, title string) (string, error) {
	base := catalog.Handle(title)

	for n := 1; ; n++ {
		handle := base
		if n > 1 {
			handle += "-" + strconv.Itoa(n)
		}

		taken, err := models.Kept[models.Product]().WhereEq("handle", handle).Exists(ctx)
		if err != nil || !taken {
			return handle, err
		}
	}
}

func (client) SetStock(ctx context.Context, changes []connector.StockChange) ([]connector.StockResult, error) {
	results := make([]connector.StockResult, len(changes))

	ids := make([]int64, len(changes))
	for i, change := range changes {
		ids[i], _ = strconv.ParseInt(change.VariantID, 10, 64)
	}

	contents, err := inventory.Contents(ctx, ids)
	if err != nil {
		return nil, err
	}

	// Selling a bundle and selling what is in it change the same stock, so those
	// changes have to be compared before any of them is made...
	if len(contents) > 0 {
		err := db.Transaction(ctx, func(ctx context.Context) error {
			var err error
			results, err = setTogether(ctx, changes, ids, contents)

			return err
		})

		return results, err
	}

	for i, change := range changes {
		// A sale waits for this lock, so nothing can be sold between comparing
		// and writing...
		err := db.Transaction(ctx, func(ctx context.Context) error {
			var err error
			results[i], err = setStock(ctx, change)

			return err
		})
		if err != nil {
			return nil, err
		}
	}

	return results, nil
}

// setTogether makes changes of which some are about bundles. Each is the
// difference to what the others still see, and a bundle's goes to what is in it.
func setTogether(ctx context.Context, changes []connector.StockChange, ids []int64, contents map[int64][]models.BundleItem) ([]connector.StockResult, error) {
	involved := slices.Clone(ids)
	for _, items := range contents {
		for _, item := range items {
			involved = append(involved, item.VariantID)
		}
	}

	if _, err := db.Select[int64](ctx, "select id from inventory_levels where variant_id = any(?) order by variant_id, location_id for update", involved); err != nil {
		return nil, err
	}

	results := make([]connector.StockResult, len(changes))

	var movements []inventory.Movement
	for i, change := range changes {
		locationID, _ := strconv.ParseInt(change.LocationID, 10, 64)

		found, err := db.Select[int64](ctx, "select on_hand - committed from stock_levels where variant_id = ? and location_id = ?", ids[i], locationID)
		if err != nil {
			return nil, err
		}

		now := int64(0)
		if len(found) > 0 {
			now = found[0]
		}

		// Without knowing what was there before, there is no telling what was sold...
		if bundle := len(contents[ids[i]]) > 0; bundle && change.From == nil || len(found) > 0 && (now == change.To || change.From != nil && now != *change.From) {
			results[i].Quantity = now

			continue
		}

		exists, err := models.Kept[models.Variant]().WhereEq("id", ids[i]).Exists(ctx)
		if err != nil {
			return nil, err
		}
		if !exists {
			results[i].Err = &connector.Problem{Message: "Slate doesn't have this variant anymore."}

			continue
		}

		results[i].Quantity = change.To
		movements = append(movements, inventory.Unpack(inventory.Movement{
			VariantID: ids[i], LocationID: locationID, OnHand: change.To - now, Kind: models.MovementCounted, Reason: "synced",
			Source: stockSource, Key: "sync:" + rand.Text(),
		}, contents[ids[i]])...)
	}

	return results, inventory.Apply(ctx, movements...)
}

func setStock(ctx context.Context, change connector.StockChange) (connector.StockResult, error) {
	variantID, _ := strconv.ParseInt(change.VariantID, 10, 64)
	locationID, _ := strconv.ParseInt(change.LocationID, 10, 64)

	var now *int64

	level, err := model.Query[models.InventoryLevel]().WhereEq("variant_id", variantID).WhereEq("location_id", locationID).LockForUpdate().First(ctx)
	if err == nil {
		now = new(level.Available())
	} else if !db.IsNotFound(err) {
		return connector.StockResult{}, err
	}

	if now != nil && (*now == change.To || change.From != nil && *now != *change.From) {
		return connector.StockResult{Quantity: *now}, nil
	}

	exists, err := models.Kept[models.Variant]().WhereEq("id", variantID).Exists(ctx)
	if err != nil {
		return connector.StockResult{}, err
	}
	if !exists {
		return connector.StockResult{Err: &connector.Problem{Message: "Slate doesn't have this variant anymore."}}, nil
	}

	err = inventory.SetAvailable(ctx, change.To, inventory.Movement{
		VariantID: variantID, LocationID: locationID, Reason: "synced", Source: stockSource, Key: "sync:" + rand.Text(),
	})

	return connector.StockResult{Quantity: change.To}, err
}

func text(id int64) string { return strconv.FormatInt(id, 10) }
