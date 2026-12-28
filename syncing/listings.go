package syncing

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const listingBatch = 5

// Marketplaces are the connections that things can be listed on.
func Marketplaces(ctx context.Context) ([]models.SyncConnection, error) {
	connections, err := model.Query[models.SyncConnection]().OrderBy("id").Get(ctx)

	return slices.DeleteFunc(connections, func(c models.SyncConnection) bool {
		_, found, ok := module.From(ctx).Connector(c.Connector)

		return !ok || !found.Traits().Lists
	}), err
}

func marketplace(ctx context.Context, c models.SyncConnection) (connector.Lister, error) {
	client, err := Open(ctx, c)
	if err != nil {
		return nil, err
	}

	lister, ok := client.(connector.Lister)
	if !ok {
		return nil, errors.New("nothing can be listed there")
	}

	return lister, nil
}

// Categories asks a marketplace where something belongs.
func Categories(ctx context.Context, c models.SyncConnection, text string) ([]connector.Category, error) {
	lister, err := marketplace(ctx, c)
	if err != nil {
		return nil, err
	}

	found, err := lister.Categories(ctx, text)
	if err != nil {
		return nil, &Problem{"category", explain(err)}
	}

	return found, nil
}

// Requirements asks a marketplace what it wants to know in a category.
func Requirements(ctx context.Context, c models.SyncConnection, categoryID string) (connector.Requirements, error) {
	lister, err := marketplace(ctx, c)
	if err != nil {
		return connector.Requirements{}, err
	}

	needed, err := lister.Requirements(ctx, categoryID)
	if err != nil {
		return needed, &Problem{"category", explain(err)}
	}

	return needed, nil
}

// SaveListing puts a product up for sale on a marketplace, or changes how it is
// listed. With a variant ID, only that variant is.
func SaveListing(ctx context.Context, c models.SyncConnection, productID int64, variantID *int64, details connector.ListingDetails) (models.SyncListing, error) {
	var listing models.SyncListing

	_, found, _ := module.From(ctx).Connector(c.Connector)

	for _, required := range []struct{ field, value, message string }{
		{"title", details.Title, "Enter a title."},
		{"category_id", details.CategoryID, "Choose a category."},
		{"condition", details.Condition, "Choose a condition."},
	} {
		if required.field == "condition" && (found == nil || !found.Traits().Conditions) {
			continue
		}

		if strings.TrimSpace(required.value) == "" {
			return listing, &Problem{required.field, required.message}
		}
	}

	err := changing(ctx, nil, func(ctx context.Context, e *engine) error {
		if err := e.canList(ctx, c); err != nil {
			return err
		}

		if _, _, err := listed(ctx, productID, variantID); err != nil {
			return err
		}

		sold, err := models.Kept[models.Product]().WhereEq("id", productID).Scope(models.SoldIn(c.StoreID)).Exists(ctx)
		if err != nil {
			return err
		}
		if !sold {
			return &Problem{"listing", c.Name + " belongs to a store that doesn't sell this product. Choose that store under Sold in first."}
		}

		others, err := model.Query[models.SyncListing]().WhereEq("sync_connection_id", c.ID).WhereEq("product_id", productID).Get(ctx)
		if err != nil {
			return err
		}

		for _, other := range others {
			switch {
			case value64(other.VariantID) == value64(variantID):
				listing = other
			case other.Status != models.ListingEnded && other.VariantID == nil:
				return &Problem{"variant_id", "The whole product is listed on " + c.Name + " already. End that listing first."}
			case other.Status != models.ListingEnded && variantID == nil:
				return &Problem{"variant_id", "Some of the variants are listed on " + c.Name + " by themselves. End those listings first."}
			}
		}

		if listing.Status == models.ListingEnding {
			return &Problem{"listing", "The listing is being ended right now. Try again in a minute."}
		}

		listing.SyncConnectionID, listing.ProductID, listing.VariantID = c.ID, productID, variantID
		listing.Details, listing.Status = db.NewJSON(details), models.ListingWaiting
		listing.Error, listing.Attempts, listing.RetryAt = "", 0, nil

		return models.Save(ctx, listing.ID, &listing)
	})

	return listing, err
}

func (e *engine) canList(ctx context.Context, c models.SyncConnection) error {
	if !e.traits[c.ID].Lists {
		return &Problem{"listing", "Nothing can be listed on " + c.Name + "."}
	}

	if c.Account == "" || !c.Enabled {
		return &Problem{"listing", c.Name + " isn't connected, or it is paused. Check it on the Sync page."}
	}

	if !c.Sends {
		return &Problem{"listing", "Slate may not send anything to " + c.Name + " right now. Allow it on the Sync page first."}
	}

	// Otherwise something that was sold there would stay for sale here...
	if e.direction(connector.Stock, c.ID) != models.SyncBoth {
		return &Problem{"listing", "Stock has to sync both ways, so that a sale on " + c.Name + " counts everywhere. Change that on the Sync page first."}
	}

	mapped, err := model.Query[models.SyncLocation]().WhereEq("sync_connection_id", c.ID).WhereNotNull("sync_place_id").Exists(ctx)
	if err != nil || mapped {
		return err
	}

	return &Problem{"listing", "Choose which location " + c.Name + " sells from on the Sync page first. If you just connected it, wait a minute."}
}

// listed loads what a listing is about, and makes sure that it can be sold.
func listed(ctx context.Context, productID int64, variantID *int64) (models.Product, []models.Variant, error) {
	product, err := models.Kept[models.Product]().Find(ctx, productID)
	if err != nil {
		return product, nil, err
	}

	products := []models.Product{product}
	if err := catalog.Load(ctx, products); err != nil {
		return product, nil, err
	}
	product = products[0]

	variants := slices.DeleteFunc(slices.Clone(product.Variants), func(v models.Variant) bool { return variantID != nil && v.ID != *variantID })

	switch {
	case product.Status != connector.Active:
		return product, nil, &Problem{"listing", "Make the product active first."}
	case len(variants) == 0:
		return product, nil, &Problem{"variant_id", "Choose another variant."}
	}

	for _, v := range variants {
		if v.SKU == "" {
			return product, nil, &Problem{"listing", "Every variant that is listed needs a SKU."}
		}

		if !v.TrackInventory {
			return product, nil, &Problem{"listing", "Turn on stock tracking for " + v.SKU + " first, so that it can't be sold twice."}
		}

		copies, err := models.Kept[models.Variant]().WhereRaw("lower(sku) = lower(?)", v.SKU).Count(ctx)
		if err != nil {
			return product, nil, err
		}
		if copies > 1 {
			return product, nil, &Problem{"listing", "Several variants have the SKU " + v.SKU + ". Give each its own first."}
		}
	}

	return product, variants, nil
}

// EndListing takes something off a marketplace.
func EndListing(ctx context.Context, listing models.SyncListing) error {
	if listing.Status == models.ListingEnded {
		return nil
	}

	_, err := model.Query[models.SyncListing]().WhereEq("id", listing.ID).Update(ctx, db.Values{
		"status": models.ListingEnding, "error": "", "attempts": 0, "retry_at": nil,
	})

	return err
}

// waitingListings are the ones to send or to end. That includes what is for
// sale although its product isn't active anymore.
func waitingListings(ctx context.Context, c models.SyncConnection, limit int) ([]models.SyncListing, error) {
	return model.Query[models.SyncListing]().WhereEq("sync_connection_id", c.ID).WhereNe("status", models.ListingEnded).
		WhereRaw("(status in (?, ?) or "+unsellable+")", models.ListingWaiting, models.ListingEnding).
		WhereRaw("(retry_at is null or retry_at <= ?)", date.Now(ctx)).OrderBy("updated_at").OrderBy("id").Limit(limit).Get(ctx)
}

var unsellable = `(
	exists (select 1 from products p where p.id = sync_listings.product_id and (p.deleted_at is not null or p.status <> 'active'))
	or exists (select 1 from variants v where v.id = sync_listings.variant_id and v.deleted_at is not null)
	or exists (select 1 from sync_connections c where c.id = sync_listings.sync_connection_id and not ` + strings.ReplaceAll(models.SoldInSQL("sync_listings.product_id"), "?", "c.store_id") + `))`

func (r *run) sendListings(ctx context.Context) (bool, error) {
	if !r.traits.Lists {
		return false, nil
	}

	listings, err := waitingListings(ctx, r.connection, listingBatch)
	if err != nil {
		return false, err
	}

	for _, l := range listings {
		ends, err := model.Query[models.SyncListing]().WhereEq("id", l.ID).WhereRaw("(status = ? or "+unsellable+")", models.ListingEnding).Exists(ctx)
		if err != nil {
			return false, err
		}

		if ends {
			err = r.unlist(ctx, l)
		} else {
			err = r.list(ctx, l)
		}
		if err == nil {
			r.job.Sent++

			continue
		}

		if stored := refuseListing(ctx, l, ends, err); stored != nil {
			return false, errors.Join(err, stored)
		}

		if !refused(err) {
			return false, err
		}
		r.job.Failed++
	}

	return len(listings) > 0, nil
}

func refused(err error) bool {
	_, theirs := errors.AsType[*connector.Problem](err)
	_, ours := errors.AsType[*Problem](err)

	return theirs || ours
}

// refuseListing notes why a listing couldn't be sent. Staff have to correct it,
// unless the trouble passes by itself. Ending one is always tried again.
func refuseListing(ctx context.Context, l models.SyncListing, ends bool, failure error) error {
	values := db.Values{"error": explain(failure), "attempts": l.Attempts + 1, "retry_at": retryAt(ctx, l.Attempts)}
	if refused(failure) && !ends {
		values["status"], values["retry_at"] = models.ListingRefused, nil
	}

	// Staff may have changed it in the meantime...
	_, err := model.Query[models.SyncListing]().WhereEq("id", l.ID).WhereEq("updated_at", l.UpdatedAt).Update(ctx, values)

	return err
}

func (r *run) list(ctx context.Context, l models.SyncListing) error {
	listing, written, err := r.describeListing(ctx, l)
	if err != nil {
		return err
	}

	if err := r.expect(ctx, listing, written); err != nil {
		return err
	}

	saved, err := r.client.(connector.Lister).List(ctx, listing)
	if err != nil {
		if refused(err) && l.ExternalID == "" {
			return errors.Join(err, r.listingEnded(ctx, listing.Key))
		}

		return err
	}

	return changing(ctx, &r.job.ID, func(ctx context.Context, e *engine) error {
		if err := r.forgetOldPrices(ctx, written); err != nil {
			return err
		}

		// This is what was sold there until now, also of what is no longer in the
		// listing...
		if err := r.recount(ctx, e, saved.Levels); err != nil {
			return err
		}

		skus := make([]string, len(saved.Product.Variants))
		for i, v := range saved.Product.Variants {
			skus[i] = v.ID
		}

		// A variant can have another SKU than the last time...
		if _, err := model.Query[models.SyncRecord]().WhereEq("sync_connection_id", r.connection.ID).WhereEq("parent_id", listing.Key).
			WhereNotIn("external_id", skus).Update(ctx, db.Values{"missing": true}); err != nil {
			return err
		}

		if _, err := e.absorb(ctx, r.connection.ID, saved.Product, written); err != nil {
			return err
		}

		if err := r.recount(ctx, e, saved.Levels); err != nil {
			return err
		}

		if _, err := model.Query[models.SyncListing]().WhereEq("id", l.ID).WhereEq("updated_at", l.UpdatedAt).
			Update(ctx, db.Values{"status": models.ListingLive, "error": "", "attempts": 0, "retry_at": nil}); err != nil {
			return err
		}

		_, err := model.Query[models.SyncListing]().WhereEq("id", l.ID).Update(ctx, db.Values{"external_id": saved.ID, "url": saved.URL})

		return err
	})
}

// expect notes what is about to be for sale. If the answer gets lost, a sale is
// then still recognized as one.
func (r *run) expect(ctx context.Context, listing connector.Listing, written delivery) error {
	known, err := model.Query[models.SyncRecord]().WhereEq("sync_connection_id", r.connection.ID).WhereEq("external_id", listing.Key).
		WhereNull("sync_variant_id").WhereEq("missing", false).Exists(ctx)
	if err != nil || known {
		return err
	}

	locations, err := r.client.Locations(ctx)
	if err != nil {
		return err
	}

	product := connector.Product{ID: listing.Key}
	var levels []connector.Level

	for _, v := range listing.Variants {
		product.Variants = append(product.Variants, connector.Variant{ID: v.SKU, Fields: connector.Fields{connector.SKU: v.SKU}})
		for _, location := range locations {
			levels = append(levels, connector.Level{VariantID: v.SKU, LocationID: location.ID, Quantity: v.Quantity})
		}
	}

	return changing(ctx, &r.job.ID, func(ctx context.Context, e *engine) error {
		if _, err := e.absorb(ctx, r.connection.ID, product, delivery{productID: written.productID, variants: written.variants}); err != nil {
			return err
		}

		return r.recount(ctx, e, levels)
	})
}

func (r *run) recount(ctx context.Context, e *engine, levels []connector.Level) error {
	received, err := e.count(ctx, r.connection.ID, levels)
	r.job.Received += received

	return err
}

type listedVariant struct {
	SyncProductID int64
	SyncVariantID int64
	VariantID     string
	Quantity      int64
}

// describeListing puts together what a marketplace has to know. Prices, the
// description and the pictures are what every connection should have.
func (r *run) describeListing(ctx context.Context, l models.SyncListing) (connector.Listing, delivery, error) {
	var written delivery
	listing := connector.Listing{Key: l.Key(), Details: l.Details.V}

	product, variants, err := listed(ctx, l.ProductID, l.VariantID)
	if err != nil {
		return listing, written, err
	}

	ids := make([]string, len(variants))
	for i, v := range variants {
		ids[i] = strconv.FormatInt(v.ID, 10)
	}

	known, err := db.Select[listedVariant](ctx, `
		select r.sync_product_id, r.sync_variant_id, r.external_id as variant_id, greatest(coalesce((
			select s.quantity from sync_stocks s join sync_locations o on o.sync_place_id = s.sync_place_id
			where s.sync_variant_id = r.sync_variant_id and o.sync_connection_id = ? limit 1
		), 0), 0) as quantity
		from sync_records r join sync_connections c on c.id = r.sync_connection_id
		where c.connector = ? and r.sync_variant_id is not null and not r.missing and r.external_id = any(?)`, r.connection.ID, SlateConnector, ids)
	if err != nil {
		return listing, written, err
	}
	if len(known) < len(variants) {
		return listing, written, errors.New("the product is too new, so this will be tried again in a moment")
	}

	e, err := load(ctx)
	if err != nil {
		return listing, written, err
	}

	f, err := e.family(ctx, known[0].SyncProductID)
	if err != nil {
		return listing, written, err
	}

	written = delivery{productID: f.product.ID, variants: map[string]int64{}, fields: map[string]connector.Fields{
		"": pick(f.product.Fields.V, []connector.Field{connector.Description, connector.Images}),
	}}
	listing.Description, listing.Images = written.fields[""][connector.Description], written.fields[""][connector.Images]

	if len(variants) > 1 {
		for _, option := range product.Options.V {
			listing.Options = append(listing.Options, option.Name)
		}
	}

	for i, v := range variants {
		at := known[slices.IndexFunc(known, func(k listedVariant) bool { return k.VariantID == ids[i] })]

		ours := f.variant(at.SyncVariantID)
		if ours == nil {
			return listing, written, &Problem{"listing", "The variants of this product are separate products on the Sync page. List them one by one."}
		}

		written.variants[v.SKU] = ours.ID
		written.fields[v.SKU] = pick(ours.Fields.V, []connector.Field{connector.Price})

		described := connector.ListingVariant{
			SKU: v.SKU, Barcode: v.Barcode, Price: cmp.Or(ours.Fields.V[connector.Price], connector.Amount(v.Price)),
			Quantity: at.Quantity, Weight: v.WeightGrams, OptionValues: v.OptionValues.V,
		}
		if image := images.Showing(product, v); image != nil {
			described.Image = store.From(ctx).Absolute(image.URL)
		}

		listing.Variants = append(listing.Variants, described)
	}

	return listing, written, nil
}

func (r *run) unlist(ctx context.Context, l models.SyncListing) error {
	levels, err := r.client.(connector.Lister).Unlist(ctx, l.Key())
	if err != nil {
		return err
	}

	if err := changing(ctx, &r.job.ID, func(ctx context.Context, e *engine) error { return r.recount(ctx, e, levels) }); err != nil {
		return err
	}

	if _, err := model.Query[models.SyncListing]().WhereEq("id", l.ID).Update(ctx, db.Values{
		"status": models.ListingEnded, "external_id": "", "error": "", "attempts": 0, "retry_at": nil,
	}); err != nil {
		return err
	}

	return r.listingEnded(ctx, l.Key())
}

// knows reports whether a listing that has ended was known in the first place.
// Everything else is welcome.
func (e *engine) knows(ctx context.Context, connectionID int64, p connector.Product) (bool, error) {
	if !p.Ended {
		return true, nil
	}

	return model.Query[models.SyncRecord]().WhereEq("sync_connection_id", connectionID).WhereEq("external_id", p.ID).WhereNull("sync_variant_id").Exists(ctx)
}

// listingEnded notes that something isn't for sale on the marketplace anymore,
// because it sold out or because someone ended it there.
func (r *run) listingEnded(ctx context.Context, key string) error {
	return changing(ctx, &r.job.ID, func(ctx context.Context, e *engine) error {
		id, _ := strconv.ParseInt(strings.TrimPrefix(key, "slate-"), 10, 64)

		if _, err := model.Query[models.SyncListing]().WhereEq("id", id).WhereEq("sync_connection_id", r.connection.ID).WhereNe("external_id", "").
			Update(ctx, db.Values{"status": models.ListingEnded, "external_id": "", "error": "", "attempts": 0, "retry_at": nil}); err != nil {
			return err
		}

		productIDs, err := model.Query[models.SyncRecord]().WhereEq("sync_connection_id", r.connection.ID).WhereEq("external_id", key).
			WhereNull("sync_variant_id").Pluck[int64](ctx, "sync_product_id")
		if err != nil {
			return err
		}

		for _, productID := range productIDs {
			f, err := e.family(ctx, productID)
			if err != nil {
				return err
			}

			for _, record := range f.records {
				if record.SyncConnectionID == r.connection.ID && (value(record.ExternalID) == key || record.ParentID == key) {
					record.Missing = true
				}
			}

			f.settle()

			if err := f.save(ctx); err != nil {
				return err
			}
		}

		return nil
	})
}
