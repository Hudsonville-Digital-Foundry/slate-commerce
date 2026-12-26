package square

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func handle(ctx context.Context, event eventT) error {
	connected, err := module.State(ctx, id, "connected_at")
	if err != nil || connected == "" {
		// The first connection sends everything as it is by then...
		return err
	}

	var data struct {
		inventory.Changed
		ProductID  int64   `json:"product_id"`
		VariantIDs []int64 `json:"variant_ids"`
	}
	if err := json.Unmarshal(event.Data, &data); err != nil {
		return err
	}

	c, err := connect(ctx)
	if err != nil {
		return err
	}

	switch event.Topic {
	case productDeleted:
		return forget(ctx, data.ProductID, data.VariantIDs)
	case inventoryChanged:
		if err := c.pushMovement(ctx, data.Changed, event.OccurredAt); err != nil {
			return err
		}

		return c.countBundles(ctx, data.VariantID)
	}

	return c.pushProduct(ctx, data.ProductID)
}

// forget keeps the item in Square, where receipts may still refer to it.
func forget(ctx context.Context, productID int64, variantIDs []int64) error {
	_, err := model.Query[models.ExternalLink]().WhereEq("module", id).WhereGroup(func(q linkQuery) linkQuery {
		return q.WhereGroup(func(q linkQuery) linkQuery { return q.WhereEq("kind", itemLink).WhereEq("local_id", productID) }).
			OrWhereGroup(func(q linkQuery) linkQuery { return q.WhereEq("kind", variationLink).WhereIn("local_id", variantIDs) })
	}).Delete(ctx)

	return err
}

// linkLocations matches Square's locations with Slate's by name, and creates
// the ones Slate doesn't have. It returns Slate's ID by Square's.
func (c client) linkLocations(ctx context.Context) (map[string]int64, error) {
	theirs, err := c.locations(ctx)
	if err != nil {
		return nil, err
	}

	linked, err := module.Links(ctx, id, locationLink)
	if err != nil {
		return nil, err
	}

	ours, err := models.Kept[models.Location]().OrderBy("position").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	active := map[string]int64{}

	for i, their := range theirs {
		if localID, ok := linked[their.ID]; ok && slices.ContainsFunc(ours, func(l models.Location) bool { return l.ID == localID }) {
			active[their.ID] = localID

			continue
		}

		at := slices.IndexFunc(ours, func(l models.Location) bool { return l.Name == their.Name })
		if at < 0 && len(ours) == 1 && len(theirs) == 1 {
			// With one location on each side, they can only be the same place...
			at = 0
		}

		location := models.Location{Name: their.Name, SellsOnline: true, Position: len(ours) + i}
		if at >= 0 {
			location = ours[at]
		} else if err := model.Create(ctx, &location); err != nil {
			return nil, err
		}

		if err := module.Link(ctx, id, locationLink, their.ID, location.ID); err != nil {
			return nil, err
		}

		active[their.ID] = location.ID
	}

	return active, nil
}

// connectCatalog runs once. It links what both sides have by SKU, copies the
// rest across, and settles on one set of stock counts.
func (c client) connectCatalog(ctx context.Context, locations map[string]int64) error {
	started := date.Now(ctx)

	items, err := c.items(ctx)
	if err != nil {
		return err
	}

	for _, it := range items {
		if it.IsDeleted || it.Data.IsArchived {
			continue
		}

		if err := c.linkItem(ctx, it); err != nil {
			return fmt.Errorf("%s: %w", it.Data.Name, err)
		}
	}

	if c.settings["first_counts"] == "square" {
		if err := c.takeCounts(ctx, locations); err != nil {
			return err
		}

		variations, err := module.Links(ctx, id, variationLink)
		if err != nil {
			return err
		}

		if err := c.countBundles(ctx, slices.Collect(maps.Values(variations))...); err != nil {
			return err
		}
	}

	ids, err := models.OnSale(models.FirstStore).OrderBy("id").Pluck[int64](ctx, "id")
	if err != nil {
		return err
	}

	for _, productID := range ids {
		if err := c.pushProduct(ctx, productID); err != nil {
			return err
		}
	}

	if c.settings["first_counts"] == "slate" {
		variations, err := module.Links(ctx, id, variationLink)
		if err != nil {
			return err
		}

		for variationID, variantID := range variations {
			if err := c.sendCount(ctx, variationID, variantID, locations); err != nil {
				return err
			}
		}
	}

	now := started.UTC().Format(time.RFC3339)
	for _, key := range []string{"stock_since", "sales_since", "connected_at"} {
		if err := module.Remember(ctx, id, key, now); err != nil {
			return err
		}
	}

	return nil
}

func (c client) linkItem(ctx context.Context, it item) error {
	linked, err := module.Links(ctx, id, variationLink)
	if err != nil {
		return err
	}

	matches := map[string]models.Variant{}

	for _, v := range it.Data.Variations {
		if _, ok := linked[v.ID]; ok {
			return nil
		}

		if v.IsDeleted || v.Data.SKU == "" {
			continue
		}

		found, err := models.Kept[models.Variant]().WhereEq("sku", v.Data.SKU).Limit(2).Get(ctx)
		if err != nil {
			return err
		}

		switch len(found) {
		case 1:
			matches[v.ID] = found[0]
		case 2:
			return module.Issue(ctx, id, "sku:"+v.ID, fmt.Sprintf("%s in Square was not linked, because several variants in Slate have the SKU %s.", it.Data.Name, v.Data.SKU))
		}
	}

	if len(matches) == 0 {
		return importItem(ctx, it)
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		for _, v := range it.Data.Variations {
			variant, ok := matches[v.ID]
			if !ok {
				message := fmt.Sprintf("%s (%s) exists in Square but not in Slate. Add a variant with the same SKU to Slate, or delete it in Square.", it.Data.Name, v.Data.Name)
				if err := module.Issue(ctx, id, "variation:"+v.ID, message); err != nil {
					return err
				}

				continue
			}

			if err := module.Link(ctx, id, variationLink, v.ID, variant.ID); err != nil {
				return err
			}

			if err := module.Link(ctx, id, itemLink, it.ID, variant.ProductID); err != nil {
				return err
			}
		}

		return nil
	})
}

// importItem copies an item that only Square has. It stays a draft, so that
// nothing appears in the online store by surprise.
func importItem(ctx context.Context, it item) error {
	input := catalog.Product{Title: it.Data.Name, Description: it.Data.Description, Status: models.ProductDraft}
	input.Handle = catalog.Handle(it.Data.Name)

	taken, err := models.Kept[models.Product]().WhereEq("handle", input.Handle).Exists(ctx)
	if err != nil {
		return err
	}
	if taken || input.Handle == "" {
		input.Handle = catalog.Handle(it.Data.Name + "-" + it.ID)
	}

	kept := slices.DeleteFunc(slices.Clone(it.Data.Variations), func(v variation) bool { return v.IsDeleted })
	if len(kept) > 1 {
		input.Options = []string{"Variation"}
	}

	for _, v := range kept {
		variant := catalog.Variant{
			SKU: v.Data.SKU, Barcode: v.Data.UPC, TrackInventory: true, RequiresShipping: true, Taxable: true, OptionValues: []string{},
		}
		if v.Data.Price != nil {
			variant.Price = v.Data.Price.Amount
		}
		if len(kept) > 1 {
			variant.OptionValues = []string{cmp.Or(v.Data.Name, v.ID)}
		}

		input.Variants = append(input.Variants, variant)
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		product, err := catalog.Save(ctx, input)
		if err != nil {
			return err
		}

		ids, err := models.Kept[models.Variant]().WhereEq("product_id", product.ID).OrderBy("position").Pluck[int64](ctx, "id")
		if err != nil {
			return err
		}

		for i, v := range kept {
			if err := module.Link(ctx, id, variationLink, v.ID, ids[i]); err != nil {
				return err
			}
		}

		return module.Link(ctx, id, itemLink, it.ID, product.ID)
	})

	if problem, ok := asProblem(err); ok {
		return module.Issue(ctx, id, "item:"+it.ID, it.Data.Name+" in Square could not be copied to Slate: "+problem)
	}

	return err
}

type object = map[string]any

// pushProduct writes a product to Square. Square replaces an item as a whole,
// so what Slate doesn't know about, such as its tax settings, is sent back
// the way Square had it.
func (c client) pushProduct(ctx context.Context, productID int64) error {
	product, err := models.Kept[models.Product]().Find(ctx, productID)
	if db.IsNotFound(err) || err == nil && product.Status != models.ProductActive {
		return nil
	}
	if err != nil {
		return err
	}

	if err := model.Load(ctx, &product, "variants"); err != nil {
		return err
	}
	slices.SortFunc(product.Variants, func(a, b models.Variant) int { return cmp.Compare(a.Position, b.Position) })

	links, err := model.Query[models.ExternalLink]().WhereEq("module", id).WhereIn("kind", []string{itemLink, variationLink}).Get(ctx)
	if err != nil {
		return err
	}

	itemID, variationIDs := "", map[int64]string{}
	for _, link := range links {
		if link.Kind == itemLink && link.LocalID == productID {
			itemID = link.ExternalID
		} else if link.Kind == variationLink {
			variationIDs[link.LocalID] = link.ExternalID
		}
	}

	current := object{"type": "ITEM", "id": "#item", "present_at_all_locations": true}
	if itemID != "" {
		found, err := post[struct {
			Objects []object `json:"objects"`
		}](ctx, c, "/v2/catalog/batch-retrieve", object{"object_ids": []string{itemID}})
		if err != nil {
			return err
		}

		if len(found.Objects) == 0 || found.Objects[0]["is_deleted"] == true {
			return module.Issue(ctx, id, "deleted:"+itemID, product.Title+" was deleted in Square. Slate won't send it again.")
		}

		current = found.Objects[0]
	}

	c.describe(current, product, variationIDs, store.From(ctx).Currency)

	body, err := json.Marshal(current)
	if err != nil {
		return err
	}

	// The same change always gets the same key, so a repeated event does nothing...
	saved, err := post[struct {
		Mappings []struct {
			ClientID string `json:"client_object_id"`
			ID       string `json:"object_id"`
		} `json:"id_mappings"`
	}](ctx, c, "/v2/catalog/batch-upsert", object{
		"idempotency_key": fmt.Sprintf("slate-%d-%x", product.ID, sha256.Sum256(body)),
		"batches":         []object{{"objects": []json.RawMessage{body}}},
	})
	if err != nil {
		return err
	}

	added := map[string]int64{}
	for _, mapping := range saved.Mappings {
		if mapping.ClientID == "#item" {
			err = module.Link(ctx, id, itemLink, mapping.ID, product.ID)
		} else if variantID, parseErr := strconv.ParseInt(mapping.ClientID[1:], 10, 64); parseErr == nil {
			added[mapping.ID] = variantID
			err = module.Link(ctx, id, variationLink, mapping.ID, variantID)
		}
		if err != nil {
			return err
		}
	}

	if len(added) == 0 {
		ids := make([]int64, len(product.Variants))
		for i, v := range product.Variants {
			ids[i] = v.ID
		}

		// What is in a bundle may have changed...
		return c.countBundles(ctx, ids...)
	}

	locations, err := module.Links(ctx, id, locationLink)
	if err != nil {
		return err
	}

	for variationID, variantID := range added {
		if err := c.sendCount(ctx, variationID, variantID, locations); err != nil {
			return err
		}
	}

	return nil
}

func (c client) describe(target object, product models.Product, variationIDs map[int64]string, currency string) {
	data, _ := target["item_data"].(object)
	if data == nil {
		data = object{}
	}

	before, _ := data["variations"].([]any)
	variations := make([]any, 0, len(product.Variants))
	known := map[string]bool{}

	for _, v := range product.Variants {
		variationID, linked := variationIDs[v.ID]
		if !linked {
			variationID = "#" + strconv.FormatInt(v.ID, 10)
		}
		known[variationID] = true

		entry := object{"type": "ITEM_VARIATION", "id": variationID, "present_at_all_locations": true}
		for _, b := range before {
			if b, ok := b.(object); ok && b["id"] == variationID {
				entry = b
			}
		}

		details, _ := entry["item_variation_data"].(object)
		if details == nil {
			details = object{}
		}

		details["item_id"] = target["id"]
		details["name"] = v.Title
		details["sku"] = v.SKU
		details["pricing_type"] = "FIXED_PRICING"
		details["price_money"] = object{"amount": v.Price, "currency": currency}
		details["track_inventory"] = v.TrackInventory

		if len(v.Barcode) >= 12 && len(v.Barcode) <= 14 {
			details["upc"] = v.Barcode
		}

		entry["item_variation_data"] = details
		variations = append(variations, entry)
	}

	// Leaving a variation out would delete it, so the ones only Square has stay...
	for _, b := range before {
		if b, ok := b.(object); ok && !known[fmt.Sprint(b["id"])] {
			variations = append(variations, b)
		}
	}

	data["name"] = product.Title
	data["description_html"] = product.Description
	data["variations"] = variations
	target["item_data"] = data
}
