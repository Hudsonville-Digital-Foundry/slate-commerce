package etsy

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

const (
	// mostUnits is how many fit in a listing.
	mostUnits = 999
	// together is how many listings to ask about at once.
	together = 100

	gone = "This isn't for sale on Etsy anymore. List it again from the product's page."
)

// allocate says how many units of each SKU to show when there are more than fit
// in a listing. Slate keeps the others, and adds them once some have been sold.
func allocate(counts map[string]int64) (shown, held map[string]int64) {
	shown, held = maps.Clone(counts), map[string]int64{}
	if sum(counts) <= mostUnits {
		return shown, held
	}

	share := int64(mostUnits / len(counts))
	for sku, count := range counts {
		if count > share {
			shown[sku], held[sku] = share, count-share
		}
	}

	return shown, held
}

// offer writes what a listing has to offer, and puts it up for sale or pauses
// it. Of what Slate holds back, the lower number is remembered while nobody
// knows which one is right, because the higher one could sell a unit twice.
func (c *client) offer(ctx context.Context, l *Listing, state string, now inventory, counts map[string]int64) error {
	if sum(counts) == 0 {
		return c.pause(ctx, l, state)
	}

	shown, held := allocate(counts)
	before := l.Kept.V.Held

	l.Kept.V.Held = map[string]int64{}
	for sku, units := range held {
		if units = min(units, before[sku]); units > 0 {
			l.Kept.V.Held[sku] = units
		}
	}
	// A listing that sold out has to be renewed before it can be changed. Etsy
	// shows one unit then, which isn't a count to go by...
	if state == soldOut {
		l.State = paused
	}
	if err := remember(ctx, l); err != nil {
		return err
	}

	if state == soldOut {
		if err := c.change(ctx, *l, url.Values{"state": {active}}); err != nil {
			return err
		}
	}

	if err := c.write(ctx, *l, now, shown); err != nil {
		if state == soldOut && isProblem(err) {
			err = errors.Join(err, c.change(ctx, *l, url.Values{"state": {inactive}}))
		}

		return err
	}

	l.Kept.V.Held = held
	if l.State == draft {
		l.State = ready
	}
	if err := remember(ctx, l); err != nil {
		return err
	}

	if state != active && state != soldOut {
		if err := c.change(ctx, *l, url.Values{"state": {active}}); err != nil {
			return err
		}
	}

	l.State, l.Kept.V.Counts = live, nil

	return remember(ctx, l)
}

func (c *client) pause(ctx context.Context, l *Listing, state string) error {
	if state != active {
		return nil
	}

	// This is noted first. Otherwise it would look as if the seller had taken the
	// listing off sale if the answer gets lost...
	before := *l
	l.State, l.Kept.V.Held = paused, nil
	if err := remember(ctx, l); err != nil {
		return err
	}

	err := c.change(ctx, *l, url.Values{"state": {inactive}})
	if isProblem(err) {
		*l = before
		if stored := remember(ctx, l); stored != nil {
			return stored
		}
	}

	return err
}

// write replaces what shoppers can choose from. Etsy only takes all of it at
// once.
func (c *client) write(ctx context.Context, l Listing, now inventory, shown map[string]int64) error {
	products, skus := []values{}, []string{}

	for _, p := range now.Products {
		if p.Deleted {
			continue
		}

		properties := []values{}
		for _, property := range p.Properties {
			properties = append(properties, values{
				"property_id": property.ID, "property_name": property.Name, "scale_id": property.ScaleID,
				"value_ids": property.ValueIDs, "values": property.Values,
			})
		}

		price, readiness := l.Kept.V.Prices[p.SKU], (*int64)(nil)
		for _, o := range p.Offerings {
			if !o.Deleted {
				readiness = o.Readiness
				if price == "" {
					price = o.Price.decimal()
				}

				break
			}
		}

		asked, _ := strconv.ParseFloat(price, 64)
		offering := values{"price": asked, "quantity": shown[p.SKU], "is_enabled": true}
		if readiness != nil {
			offering["readiness_state_id"] = *readiness
		}

		products, skus = append(products, values{"sku": p.SKU, "property_values": properties, "offerings": []values{offering}}), append(skus, p.SKU)
	}

	query := url.Values{}
	if len(now.SKUOnProperty) > 2 {
		query.Set("max_variations_supported", strconv.Itoa(len(now.SKUOnProperty)))
	}

	var saved inventory
	if err := c.do(ctx, call{method: http.MethodPut, path: l.path() + "/inventory", query: query, body: values{
		"products": products, "price_on_property": list(now.PriceOnProperty), "quantity_on_property": list(now.QuantityOnProperty),
		"sku_on_property": list(now.SKUOnProperty), "readiness_state_on_property": list(now.ReadinessOnProperty),
	}}, &saved); err != nil {
		return err
	}

	// Slate only recognizes a sale by its SKU...
	kept := saved.shown()
	for _, sku := range skus {
		if _, ok := kept[sku]; !ok {
			return &connector.Problem{Message: "Etsy didn't keep the SKU " + sku + ", so Slate couldn't count its sales. Give it a shorter one with only letters, digits, and hyphens."}
		}
	}

	return nil
}

func list(ids []int64) []int64 {
	if ids == nil {
		return []int64{}
	}

	return ids
}

// SetStock writes the counts of each listing together.
func (c *client) SetStock(ctx context.Context, changes []connector.StockChange) ([]connector.StockResult, error) {
	results := make([]connector.StockResult, len(changes))

	of := map[string][]int{}
	for i, change := range changes {
		of[change.ProductID] = append(of[change.ProductID], i)
	}

	for key, places := range of {
		if err := c.setStock(ctx, key, places, changes, results); err != nil {
			return nil, err
		}
	}

	return results, nil
}

func (c *client) setStock(ctx context.Context, key string, places []int, changes []connector.StockChange, results []connector.StockResult) error {
	refuse := func(places []int, err error) error {
		if err = explain(err); !isProblem(err) {
			return err
		}
		for _, i := range places {
			results[i] = connector.StockResult{Err: err}
		}

		return nil
	}

	l, err := c.known(ctx, key)
	if err != nil {
		return err
	}
	if l.State != live && l.State != paused {
		return refuse(places, &connector.Problem{Message: gone})
	}

	listing, missing, err := c.listing(ctx, l.ListingID)
	if err != nil {
		return refuse(places, err)
	}
	if missing || l.over(listing.State) {
		return refuse(places, &connector.Problem{Message: gone})
	}

	now, err := c.inventory(ctx, l.ListingID)
	if err != nil {
		return refuse(places, err)
	}

	counts := l.offered(listing.State, now.shown())
	wanted, accepted := maps.Clone(counts), []int{}

	for _, i := range places {
		change := changes[i]
		count, ok := counts[change.VariantID]

		switch {
		case !ok:
			results[i] = connector.StockResult{Err: &connector.Problem{Message: gone}}
		case change.From != nil && count != *change.From:
			// Etsy can't compare before it writes, so this was read right before...
			results[i] = connector.StockResult{Quantity: count}
		default:
			results[i] = connector.StockResult{Quantity: change.To}
			wanted[change.VariantID] = change.To
			accepted = append(accepted, i)
		}
	}

	if maps.Equal(wanted, counts) {
		return nil
	}

	if err := c.offer(ctx, &l, listing.State, now, wanted); err != nil {
		return refuse(accepted, err)
	}

	return nil
}

// over reports whether someone took the listing off sale at Etsy, or whether it
// ran out there.
func (l Listing) over(state string) bool {
	switch state {
	case active, soldOut:
		return false
	case inactive:
		return l.State != paused
	}

	return true
}

func (c *client) Read(ctx context.Context, since time.Time, yield func(connector.Batch) error) error {
	listings, err := c.listings().WhereNe("state", ended).Get(ctx)
	if err != nil || len(listings) == 0 {
		return err
	}

	if !since.IsZero() {
		// Nothing but a sale changes a listing that Slate looks after...
		sold := map[int64]bool{}
		if err := c.receipts(ctx, since, func(receipts []receipt) error {
			for _, r := range receipts {
				for _, t := range r.Transactions {
					sold[t.ListingID] = true
				}
			}

			return nil
		}); err != nil {
			return err
		}

		listings = slices.DeleteFunc(listings, func(l Listing) bool { return !sold[l.ListingID] })
	}

	for some := range slices.Chunk(listings, together) {
		if err := c.readListings(ctx, some, yield); err != nil {
			return err
		}
	}

	return nil
}

func (c *client) readListings(ctx context.Context, listings []Listing, yield func(connector.Batch) error) error {
	ids := make([]int64, len(listings))
	for i, l := range listings {
		ids[i] = l.ListingID
	}

	found, err := c.statesOf(ctx, ids)
	if err != nil {
		return err
	}

	inventories, err := c.inventoriesOf(ctx, slices.Collect(maps.Keys(found)))
	if err != nil {
		return err
	}

	var batch connector.Batch
	after := []func() error{}

	for _, l := range listings {
		now, exists := found[l.ListingID]
		counts := l.offered(now.State, inventories[l.ListingID].shown())

		switch {
		case l.State == draft || l.State == ready && now.State != active:
			if l.Kept.V.Counts == nil {
				continue
			}

			// It never went on sale...
			batch.Products = append(batch.Products, connector.Product{ID: l.ListingKey, Ended: true})
			after = append(after, func() error {
				l.State, l.Kept.V.Counts, l.Kept.V.Held = draft, nil, nil

				return remember(ctx, &l)
			})

			continue
		case !exists || l.over(now.State):
			product, levels := l.describe(counts)
			product.Ended = true
			batch.Products, batch.Levels = append(batch.Products, product), append(batch.Levels, levels...)

			after = append(after, func() error {
				l.State, l.Kept.V.Held = ended, nil

				return remember(ctx, &l)
			})

			continue
		case l.State == ready:
			l.State, l.Kept.V.Counts = live, nil
			after = append(after, func() error { return remember(ctx, &l) })
		case l.State == paused && now.State == active:
			// Nothing is left, whatever Etsy shows...
			after = append(after, func() error { return c.change(ctx, l, url.Values{"state": {inactive}}) })
		case len(l.Kept.V.Held) > 0 && sum(inventories[l.ListingID].shown()) <= mostUnits/2:
			after = append(after, func() error { return c.offer(ctx, &l, now.State, inventories[l.ListingID], counts) })
		}

		product, levels := l.describe(counts)
		batch.Products, batch.Levels = append(batch.Products, product), append(batch.Levels, levels...)
	}

	if err := yield(batch); err != nil {
		return err
	}

	for _, finish := range after {
		if err := finish(); err != nil {
			return err
		}
	}

	return nil
}

func joined(ids []int64) string {
	texts := make([]string, len(ids))
	for i, id := range ids {
		texts[i] = strconv.FormatInt(id, 10)
	}

	return strings.Join(texts, ",")
}

// statesOf leaves out the listings that don't exist anymore.
func (c *client) statesOf(ctx context.Context, ids []int64) (map[int64]theirs, error) {
	var answer struct {
		Results []theirs `json:"results"`
	}
	if err := c.do(ctx, call{path: "/listings/batch", query: url.Values{"listing_ids": {joined(ids)}}}, &answer); err != nil && !missing(err) {
		return nil, err
	}

	found := map[int64]theirs{}
	for _, listing := range answer.Results {
		found[listing.ID] = listing
	}

	// Etsy doesn't say that this list is complete, and taking a listing for
	// deleted would end it...
	for _, id := range ids {
		if _, ok := found[id]; ok {
			continue
		}

		listing, gone, err := c.listing(ctx, id)
		if err != nil {
			return nil, err
		}
		if !gone {
			found[id] = listing
		}
	}

	return found, nil
}

func (c *client) inventoriesOf(ctx context.Context, ids []int64) (map[int64]inventory, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	var answer struct {
		Results []struct {
			ID        int64      `json:"listing_id"`
			Inventory *inventory `json:"inventory"`
		} `json:"results"`
	}
	if err := c.do(ctx, call{path: "/listings/batch/inventory", query: url.Values{"listing_ids": {joined(ids)}}}, &answer); err != nil && !missing(err) {
		return nil, err
	}

	found := map[int64]inventory{}
	for _, result := range answer.Results {
		if result.Inventory != nil {
			found[result.ID] = *result.Inventory
		}
	}

	// One listing without an inventory fails all of them...
	for _, id := range ids {
		if _, ok := found[id]; ok {
			continue
		}

		one, err := c.inventory(ctx, id)
		if err != nil && !missing(err) {
			return nil, err
		}
		found[id] = one
	}

	return found, nil
}
