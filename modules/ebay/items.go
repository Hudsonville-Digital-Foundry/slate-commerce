package ebay

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const (
	inventory = "/sell/inventory/v1"
	published = "PUBLISHED"
	// workers is how many items are looked at side by side.
	workers = 6
)

// Item is something that Slate listed. eBay's documentation doesn't say whether
// its count of an item goes down with each sale, so Slate remembers the last
// count that it wrote and how many had been sold by then.
type Item struct {
	model.Model

	ID               int64
	SyncConnectionID int64
	SKU              string `db:"sku"`
	ListingKey       string
	// Grouped items share a listing as its variations.
	Grouped   bool
	Quantity  int64
	Sold      int64
	CountedAt time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (Item) TableName() string { return "ebay_items" }

func (c *client) items() *model.Builder[Item] {
	return model.Query[Item]().WhereEq("sync_connection_id", c.account.ID).OrderBy("id")
}

func (c *client) remember(ctx context.Context, item Item) error {
	item.SyncConnectionID = c.account.ID

	existing, err := c.items().WhereEq("sku", item.SKU).Get(ctx)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		item.ID, item.CreatedAt = existing[0].ID, existing[0].CreatedAt
	}

	return models.Save(ctx, item.ID, &item)
}

func (c *client) forget(ctx context.Context, items ...Item) error {
	for _, item := range items {
		if _, err := model.Query[Item]().WhereEq("id", item.ID).Delete(ctx); err != nil {
			return err
		}
	}

	return nil
}

type offer struct {
	ID      string `json:"offerId"`
	Status  string `json:"status"`
	Listing *struct {
		ID   string `json:"listingId"`
		Sold int64  `json:"soldQuantity"`
	} `json:"listing"`
}

func (o offer) live() bool { return o.Status == published }

func (o offer) sold() int64 {
	if o.Listing == nil {
		return 0
	}

	return o.Listing.Sold
}

func itemPath(sku string) string { return inventory + "/inventory_item/" + url.PathEscape(sku) }

// offer finds what eBay offers an item for in the marketplace. The ID is empty
// when there is no offer.
func (c *client) offer(ctx context.Context, sku string) (offer, error) {
	var found struct {
		Offers []offer `json:"offers"`
	}

	err := c.do(ctx, call{path: inventory + "/offer", query: url.Values{
		"sku": {sku}, "marketplace_id": {c.marketplace().id}, "format": {"FIXED_PRICE"},
	}}, &found)
	if missing(err) || err == nil && len(found.Offers) == 0 {
		return offer{}, nil
	}
	if err != nil {
		return offer{}, err
	}

	return found.Offers[0], nil
}

// state is how an item is doing on eBay.
type state struct {
	offer offer
	// gone items were deleted on eBay, so that nobody knows their count.
	gone bool
	// written is the count that eBay has, and available what is left of it.
	written, available int64
}

func (c *client) state(ctx context.Context, item Item) (state, error) {
	var found struct {
		Availability struct {
			ShipToLocation struct {
				Quantity int64 `json:"quantity"`
			} `json:"shipToLocationAvailability"`
		} `json:"availability"`
	}

	err := c.do(ctx, call{path: itemPath(item.SKU)}, &found)
	if missing(err) {
		return state{gone: true}, nil
	}
	if err != nil {
		return state{}, err
	}

	s := state{written: found.Availability.ShipToLocation.Quantity}
	if s.offer, err = c.offer(ctx, item.SKU); err != nil {
		return state{}, err
	}

	sold := max(0, s.offer.sold()-item.Sold)
	if s.offer.Listing == nil {
		// A listing that has ended may not say anymore how many were sold...
		if sold, err = c.ordered(ctx, item.SKU, item.CountedAt); err != nil {
			return state{}, err
		}
	}

	s.available = max(0, min(s.written, item.Quantity-sold))

	return s, nil
}

func (c *client) states(ctx context.Context, items []Item) ([]state, error) {
	states, errs := make([]state, len(items)), make([]error, len(items))
	slots := make(chan struct{}, workers)

	var group sync.WaitGroup
	for i, item := range items {
		slots <- struct{}{}

		group.Go(func() {
			defer func() { <-slots }()
			states[i], errs[i] = c.state(ctx, item)
		})
	}
	group.Wait()

	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}

	return states, nil
}

func (c *client) Read(ctx context.Context, since time.Time, yield func(connector.Batch) error) error {
	items, err := c.items().Get(ctx)
	if err != nil || len(items) == 0 {
		return err
	}

	listings, order := map[string][]Item{}, []string{}
	for _, item := range items {
		if listings[item.ListingKey] == nil {
			order = append(order, item.ListingKey)
		}
		listings[item.ListingKey] = append(listings[item.ListingKey], item)
	}

	if !since.IsZero() {
		// Nothing but a sale changes a listing that Slate looks after...
		sold := map[string]bool{}
		if err := c.orders(ctx, "lastmodifieddate", since, func(orders []sale) error {
			for _, o := range orders {
				for _, line := range o.Lines {
					sold[line.SKU] = true
				}
			}

			return nil
		}); err != nil {
			return err
		}

		order = slices.DeleteFunc(order, func(key string) bool {
			return !slices.ContainsFunc(listings[key], func(item Item) bool { return sold[item.SKU] })
		})
	}

	for keys := range slices.Chunk(order, 20) {
		if err := c.readListings(ctx, keys, listings, yield); err != nil {
			return err
		}
	}

	return nil
}

func (c *client) readListings(ctx context.Context, keys []string, listings map[string][]Item, yield func(connector.Batch) error) error {
	var items []Item
	for _, key := range keys {
		items = append(items, listings[key]...)
	}

	states, err := c.states(ctx, items)
	if err != nil {
		return err
	}

	var batch connector.Batch
	var ended []Item
	at := 0

	for _, key := range keys {
		listing := listings[key]
		product, levels, live := describe(key, listing, states[at:at+len(listing)])
		at += len(listing)

		if product.Ended = !live; !live {
			ended = append(ended, listing...)
		}

		batch.Products = append(batch.Products, product)
		batch.Levels = append(batch.Levels, levels...)
	}

	if err := yield(batch); err != nil {
		return err
	}

	// A listing that sold out can end by itself. It is only forgotten now that
	// the sale has been counted...
	return c.forget(ctx, ended...)
}

// describe tells how a listing is doing, and whether it is still for sale.
func describe(key string, items []Item, states []state) (product connector.Product, levels []connector.Level, live bool) {
	product.ID = key

	for i, item := range items {
		product.Variants = append(product.Variants, connector.Variant{ID: item.SKU, Fields: connector.Fields{connector.SKU: item.SKU}})
		live = live || states[i].offer.live()

		if !states[i].gone {
			levels = append(levels, connector.Level{VariantID: item.SKU, LocationID: onlyLocation, Quantity: states[i].available})
		}
	}

	return product, levels, live
}

const ended = "This isn't for sale on eBay anymore. List it again from the product's page."

func (c *client) SetStock(ctx context.Context, changes []connector.StockChange) ([]connector.StockResult, error) {
	results := make([]connector.StockResult, len(changes))

	for i, change := range changes {
		var err error
		if results[i], err = c.setStock(ctx, change); err != nil {
			if err = explain(err); !isProblem(err) {
				return nil, err
			}

			results[i] = connector.StockResult{Err: err}
		}
	}

	return results, nil
}

// setStock replaces one count. eBay can't compare before it writes, so the
// count is read right before.
func (c *client) setStock(ctx context.Context, change connector.StockChange) (connector.StockResult, error) {
	found, err := c.items().WhereEq("sku", change.VariantID).Get(ctx)
	if err != nil {
		return connector.StockResult{}, err
	}
	if len(found) == 0 {
		return connector.StockResult{}, &connector.Problem{Message: ended}
	}
	item := found[0]

	now, err := c.state(ctx, item)
	if err != nil {
		return connector.StockResult{}, err
	}

	switch {
	case now.gone:
		return connector.StockResult{}, &connector.Problem{Message: ended}
	case change.From != nil && now.available != *change.From:
		return connector.StockResult{Quantity: now.available}, nil
	case !now.offer.live():
		return connector.StockResult{}, &connector.Problem{Message: ended}
	case now.available == change.To && now.written == change.To:
		return connector.StockResult{Quantity: change.To}, nil
	}

	item.Quantity, item.Sold, item.CountedAt = change.To, now.offer.sold(), date.Now(ctx)

	err = c.update(ctx, item.SKU, values{
		"sku": item.SKU, "shipToLocationAvailability": values{"quantity": change.To},
		"offers": []values{{"offerId": now.offer.ID, "availableQuantity": change.To}},
	})

	// Without eBay's out-of-stock option a listing can't stay at zero. Ending it
	// is what keeps the item from being sold twice...
	if change.To == 0 && !item.Grouped && isProblem(explain(err)) {
		err = c.withdraw(ctx, now.offer)
	}
	if err != nil {
		return connector.StockResult{}, err
	}

	return connector.StockResult{Quantity: change.To}, c.remember(ctx, item)
}

// update writes an item's count or price.
func (c *client) update(ctx context.Context, sku string, change values) error {
	var answer struct {
		Responses []struct {
			SKU    string   `json:"sku"`
			Status int      `json:"statusCode"`
			Errors []notice `json:"errors"`
		} `json:"responses"`
	}

	err := c.do(ctx, call{method: http.MethodPost, path: inventory + "/bulk_update_price_quantity", body: values{"requests": []values{change}}}, &answer)
	if err != nil {
		return err
	}

	for _, response := range answer.Responses {
		if response.Status >= 300 {
			message := "eBay didn't accept the change to " + sku + "."
			if len(response.Errors) > 0 {
				message = "eBay says: " + response.Errors[0].text()
			}

			return &refusal{response.Status, message}
		}
	}

	return nil
}

func (c *client) withdraw(ctx context.Context, o offer) error {
	if !o.live() {
		return nil
	}

	return c.do(ctx, call{method: http.MethodPost, path: inventory + "/offer/" + url.PathEscape(o.ID) + "/withdraw"}, nil)
}
