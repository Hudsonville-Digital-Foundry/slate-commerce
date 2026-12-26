package square

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
)

type (
	eventT    = outbox.Event
	linkQuery = *model.Builder[models.ExternalLink]
)

const (
	productDeleted   = outbox.ProductDeleted
	inventoryChanged = outbox.InventoryChanged

	// Square may list a change late, so each pull looks back a little. Every
	// change is applied once, however often it is seen.
	overlap = 15 * time.Minute
)

func asProblem(err error) (string, bool) {
	problem, ok := errors.AsType[*catalog.Problem](err)
	if !ok {
		return "", false
	}

	return problem.Message, true
}

func since(ctx context.Context, key string) (time.Time, error) {
	text, err := module.State(ctx, id, key)
	if err != nil {
		return time.Time{}, err
	}

	return time.Parse(time.RFC3339, text)
}

// takeCounts makes Slate's stock equal to Square's.
func (c client) takeCounts(ctx context.Context, locations map[string]int64) error {
	counts, err := c.counts(ctx, slices.Sorted(maps.Keys(locations)))
	if err != nil {
		return err
	}

	variants, err := module.Links(ctx, id, variationLink)
	if err != nil {
		return err
	}

	bundles, err := inventory.Bundled(ctx, slices.Collect(maps.Values(variants))...)
	if err != nil {
		return err
	}

	// A new key each time, so that starting over after a failure counts again...
	run := rand.Text()

	for _, n := range counts {
		variantID, linked := variants[n.VariationID]
		quantity, ok := whole(n.Quantity)
		if !linked || !ok || slices.Contains(bundles, variantID) {
			continue
		}

		key := saleKeyPrefix + "first:" + run + ":" + n.VariationID + ":" + n.LocationID
		if err := inventory.SetAvailable(ctx, quantity, inventory.Movement{
			VariantID: variantID, LocationID: locations[n.LocationID], Reason: "first count from Square", Source: id, Key: key,
		}); err != nil {
			return err
		}

		_, err := db.Exec(ctx, `
			update external_links set mark = (select coalesce(max(id), 0) from inventory_movements where variant_id = ?)
			where module = ? and kind = ? and local_id = ?`, variantID, id, variationLink, variantID)
		if err != nil {
			return err
		}
	}

	return nil
}

// sendCount tells Square how much of a variant there is, and marks which
// movements that includes.
func (c client) sendCount(ctx context.Context, variationID string, variantID int64, locations map[string]int64) error {
	type row struct {
		LocationID int64
		Available  int64
	}

	var levels []row
	var mark int64

	bundle, err := inventory.IsBundle(ctx, variantID)
	if err != nil {
		return err
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		// Nothing moves in the stock of a bundle, so there is nothing to lock...
		query := "select location_id, on_hand - committed as available from inventory_levels where variant_id = ? order by location_id for update"
		if bundle {
			query = "select location_id, on_hand - committed as available from stock_levels where variant_id = ? order by location_id"
		}

		var err error
		if levels, err = db.Select[row](ctx, query, variantID); err != nil {
			return err
		}

		mark, err = db.SelectOne[int64](ctx, "select coalesce(max(id), 0) from inventory_movements where variant_id = ?", variantID)

		return err
	})
	if err != nil {
		return err
	}

	var changes []map[string]any
	for _, squareID := range slices.Sorted(maps.Keys(locations)) {
		available := int64(0)
		for _, level := range levels {
			if level.LocationID == locations[squareID] {
				available = max(level.Available, 0)
			}
		}

		changes = append(changes, map[string]any{"type": "PHYSICAL_COUNT", "physical_count": map[string]any{
			"reference_id": fmt.Sprintf("%scount:%d", ownReference, mark), "catalog_object_id": variationID, "state": "IN_STOCK",
			"location_id": squareID, "quantity": strconv.FormatInt(available, 10), "occurred_at": date.Now(ctx).UTC().Format(time.RFC3339),
		}})
	}

	if err := c.sendChanges(ctx, "slate-count-"+rand.Text(), changes); err != nil {
		return err
	}

	_, err = model.Query[models.ExternalLink]().WhereEq("module", id).WhereEq("kind", variationLink).
		WhereEq("local_id", variantID).Update(ctx, db.Values{"mark": mark})

	return err
}

// countBundles tells Square how many there are of the bundles that have one of
// the variants in them, or that are one. Square doesn't know what is in a bundle.
func (c client) countBundles(ctx context.Context, variantIDs ...int64) error {
	bundles, err := db.Select[int64](ctx, `
		select distinct bundle_id from bundle_items where bundle_id = any(?) or variant_id = any(?) order by bundle_id`, variantIDs, variantIDs)
	if err != nil || len(bundles) == 0 {
		return err
	}

	links, err := model.Query[models.ExternalLink]().WhereEq("module", id).WhereEq("kind", variationLink).WhereIn("local_id", bundles).OrderBy("id").Get(ctx)
	if err != nil || len(links) == 0 {
		return err
	}

	locations, err := module.Links(ctx, id, locationLink)
	if err != nil {
		return err
	}

	for _, link := range links {
		if err := c.sendCount(ctx, link.ExternalID, link.LocalID, locations); err != nil {
			return err
		}
	}

	return nil
}

// pushMovement sends a change, not a total, so that sales made in the shop at
// the same moment aren't undone.
func (c client) pushMovement(ctx context.Context, m inventory.Changed, at time.Time) error {
	delta := m.OnHandDelta - m.CommittedDelta
	if m.Source == id || delta == 0 {
		return nil
	}

	link, err := model.Query[models.ExternalLink]().WhereEq("module", id).WhereEq("kind", variationLink).WhereEq("local_id", m.VariantID).First(ctx)
	if db.IsNotFound(err) || err == nil && m.MovementID <= link.Mark {
		return nil
	}
	if err != nil {
		return err
	}

	place, err := model.Query[models.ExternalLink]().WhereEq("module", id).WhereEq("kind", locationLink).WhereEq("local_id", m.LocationID).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	from, to := "NONE", "IN_STOCK"
	if delta < 0 {
		from, to = "IN_STOCK", "WASTE"
		if m.CommittedDelta > 0 {
			to = "SOLD"
		}
	}

	return c.sendChanges(ctx, fmt.Sprintf("slate-movement-%d", m.MovementID), []map[string]any{{
		"type": "ADJUSTMENT", "adjustment": map[string]any{
			"reference_id": fmt.Sprintf("%s%d", ownReference, m.MovementID), "catalog_object_id": link.ExternalID,
			"location_id": place.ExternalID, "from_state": from, "to_state": to,
			"quantity": strconv.FormatInt(max(delta, -delta), 10), "occurred_at": at.UTC().Format(time.RFC3339),
		},
	}})
}

func (c client) pullStock(ctx context.Context, locations map[string]int64) error {
	after, err := since(ctx, "stock_since")
	if err != nil {
		return err
	}

	connected, err := since(ctx, "connected_at")
	if err != nil {
		return err
	}

	started := date.Now(ctx)

	variants, err := module.Links(ctx, id, variationLink)
	if err != nil {
		return err
	}

	contents, err := inventory.Contents(ctx, slices.Collect(maps.Values(variants)))
	if err != nil {
		return err
	}

	// Changes from before the first count are already part of it...
	from := after.Add(-overlap)
	if from.Before(connected) {
		from = connected
	}

	err = c.changes(ctx, slices.Sorted(maps.Keys(locations)), from, func(changes []change) error {
		for _, ch := range changes {
			if err := applyChange(ctx, ch, variants, locations, contents); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return err
	}

	return module.Remember(ctx, id, "stock_since", started.UTC().Format(time.RFC3339))
}

func applyChange(ctx context.Context, ch change, variants, locations map[string]int64, contents map[int64][]models.BundleItem) error {
	switch {
	case ch.Adjustment != nil:
		a := ch.Adjustment
		quantity, ok := whole(a.Quantity)

		if strings.HasPrefix(a.ReferenceID, ownReference) || variants[a.VariationID] == 0 || locations[a.LocationID] == 0 || !ok {
			return nil
		}

		var delta int64
		if a.ToState == "IN_STOCK" {
			delta += quantity
		}
		if a.FromState == "IN_STOCK" {
			delta -= quantity
		}

		kind, reason := models.MovementAdjusted, "adjusted in Square"
		if a.ToState == "SOLD" {
			kind, reason = models.MovementSold, "sold in person"
		}

		m := inventory.Movement{
			VariantID: variants[a.VariationID], LocationID: locations[a.LocationID], OnHand: delta,
			Kind: kind, Reason: reason, Source: id, Key: saleKeyPrefix + a.ID,
		}

		return inventory.Apply(ctx, inventory.Unpack(m, contents[m.VariantID])...)
	case ch.Count != nil:
		n := ch.Count
		quantity, ok := whole(n.Quantity)

		// Counting a bundle doesn't say which of the things in it is missing...
		if strings.HasPrefix(n.ReferenceID, ownReference) || n.State != "IN_STOCK" || variants[n.VariationID] == 0 || len(contents[variants[n.VariationID]]) > 0 || locations[n.LocationID] == 0 || !ok {
			return nil
		}

		return inventory.SetAvailable(ctx, quantity, inventory.Movement{
			VariantID: variants[n.VariationID], LocationID: locations[n.LocationID], Reason: "counted in Square", Source: id, Key: saleKeyPrefix + n.ID,
		})
	}

	return nil
}

func (c client) pullSales(ctx context.Context, locations map[string]int64) error {
	after, err := since(ctx, "sales_since")
	if err != nil {
		return err
	}

	started := date.Now(ctx)

	variants, err := module.Links(ctx, id, variationLink)
	if err != nil {
		return err
	}

	for ids := range slices.Chunk(slices.Sorted(maps.Keys(locations)), 10) {
		err := c.sales(ctx, ids, after.Add(-overlap), func(s sale) error { return saveSale(ctx, s, variants) })
		if err != nil {
			return err
		}
	}

	return module.Remember(ctx, id, "sales_since", started.UTC().Format(time.RFC3339))
}

// saveSale lists a sale among the orders. It doesn't touch stock, because
// Square reports that separately.
func saveSale(ctx context.Context, s sale, variants map[string]int64) error {
	known, err := model.Query[models.Order]().WhereEq("source", id).WhereEq("external_id", s.ID).Exists(ctx)
	if err != nil || known || s.ClosedAt == nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		number, err := checkout.NextNumber(ctx)
		if err != nil {
			return err
		}

		order := models.Order{
			Number: number, Token: rand.Text(), Source: id, ExternalID: &s.ID, Currency: s.Total.Currency,
			Subtotal: s.Total.Amount - s.Tax.Amount + s.Discount.Amount, DiscountTotal: s.Discount.Amount, TaxTotal: s.Tax.Amount,
			Total: s.Total.Amount, Status: models.OrderCompleted, PaymentStatus: models.PaymentPaid, FulfillmentStatus: models.Fulfilled,
			PlacedAt: *s.ClosedAt, PaidAt: s.ClosedAt,
		}
		if err := model.Create(ctx, &order); err != nil {
			return err
		}

		items := make([]models.OrderItem, 0, len(s.Items))
		for _, line := range s.Items {
			quantity, ok := whole(line.Quantity)
			if !ok || quantity < 1 {
				quantity = 1
			}

			item := models.OrderItem{
				OrderID: order.ID, Title: line.Name, VariantTitle: line.Variation, Price: line.Price.Amount, Quantity: quantity,
				Discount: line.Discount.Amount, Tax: line.Tax.Amount, Total: line.Total.Amount, FulfilledQuantity: quantity,
			}
			if variantID, ok := variants[line.VariationID]; ok {
				item.VariantID = &variantID
			}

			items = append(items, item)
		}

		return model.InsertMany(ctx, items)
	})
}

// Reconcile compares both sides and lists what doesn't match. It never
// changes stock by itself, because it can't know which side is right.
func Reconcile(ctx context.Context) error {
	connected, err := module.State(ctx, id, "connected_at")
	if err != nil || connected == "" {
		return err
	}

	c, err := connect(ctx)
	if err != nil {
		return err
	}

	// Changes that are still on their way would look like differences...
	waiting, err := model.Query[models.OutboxDelivery]().WhereEq("subscriber", "module:"+id).WhereEq("status", "pending").Exists(ctx)
	if err != nil || waiting {
		return err
	}

	locations, err := module.Links(ctx, id, locationLink)
	if err != nil {
		return err
	}

	if err := c.pullStock(ctx, locations); err != nil {
		return err
	}

	variants, err := module.Links(ctx, id, variationLink)
	if err != nil {
		return err
	}

	counts, err := c.counts(ctx, slices.Sorted(maps.Keys(locations)))
	if err != nil {
		return err
	}

	bundles, err := inventory.Bundled(ctx, slices.Collect(maps.Values(variants))...)
	if err != nil {
		return err
	}

	var behind []int64

	for _, n := range counts {
		theirs, ok := whole(n.Quantity)
		if variants[n.VariationID] == 0 || locations[n.LocationID] == 0 || !ok {
			continue
		}

		// What is in a bundle says how many there are, so Square is never right...
		if variantID := variants[n.VariationID]; slices.Contains(bundles, variantID) {
			right, err := db.SelectOne[bool](ctx, "select exists (select 1 from stock_levels where variant_id = ? and location_id = ? and on_hand = ?)",
				variantID, locations[n.LocationID], theirs)
			if err != nil {
				return err
			}
			if !right {
				behind = append(behind, variantID)
			}

			continue
		}

		if err := compare(ctx, variants[n.VariationID], locations[n.LocationID], theirs); err != nil {
			return err
		}
	}

	return c.countBundles(ctx, behind...)
}

func compare(ctx context.Context, variantID, locationID, theirs int64) error {
	level, err := model.Query[models.InventoryLevel]().WhereEq("variant_id", variantID).WhereEq("location_id", locationID).
		With("variant.product", "location").First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	key := fmt.Sprintf("stock:%d:%d", variantID, locationID)
	if level.Available() == theirs || !level.Variant.TrackInventory {
		return module.Settle(ctx, id, key)
	}

	return module.Issue(ctx, id, key, fmt.Sprintf("%s (%s) at %s: Slate has %d for sale and Square has %d. Count it and correct the side that is wrong.",
		level.Variant.Product.Title, level.Variant.Title, level.Location.Name, level.Available(), theirs))
}
