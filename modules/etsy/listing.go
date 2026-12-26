package etsy

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// The states that Slate remembers.
const (
	// A draft isn't for sale through Slate yet. Once it is ready, its counts are
	// on Etsy, and it can be for sale if the last answer got lost.
	draft = "draft"
	ready = "ready"
	live  = "live"
	// Slate paused a listing because nothing is left. Etsy has no listings with
	// a count of zero.
	paused = "paused"
	ended  = "ended"
)

// The states that a listing has at Etsy.
const (
	active   = "active"
	inactive = "inactive"
	soldOut  = "sold_out"
)

// Listing connects something that Slate listed to its listing on Etsy.
type Listing struct {
	model.Model

	ID               int64
	SyncConnectionID int64
	ListingKey       string
	ListingID        int64
	State            string
	Kept             db.JSON[kept]
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

func (Listing) TableName() string { return "etsy_listings" }

// kept is what Slate has to remember because Etsy can't tell. The first three
// are by SKU.
type kept struct {
	// Counts are what a draft is going to offer.
	Counts map[string]int64 `json:"counts,omitempty"`
	// Held are the units above what fits in a listing.
	Held map[string]int64 `json:"held,omitempty"`
	// Prices are the ones to have, for when a listing can't be changed until
	// there is stock again.
	Prices map[string]string `json:"prices,omitempty"`
	// Images are Etsy's IDs of the pictures, by address.
	Images map[string]int64 `json:"images,omitempty"`
	// Attributes are the ones that Slate has set.
	Attributes []string `json:"attributes,omitempty"`
}

func (l Listing) path() string { return listingPath(l.ListingID) }

func listingPath(id int64) string { return "/listings/" + strconv.FormatInt(id, 10) }

func (c *client) listings() *model.Builder[Listing] {
	return model.Query[Listing]().WhereEq("sync_connection_id", c.account.ID).OrderBy("id")
}

// known finds what Slate remembers about a listing. Its ID is zero when that is
// nothing.
func (c *client) known(ctx context.Context, key string) (Listing, error) {
	found, err := c.listings().WhereEq("listing_key", key).Get(ctx)
	if err != nil || len(found) == 0 {
		return Listing{SyncConnectionID: c.account.ID, ListingKey: key, State: draft}, err
	}

	return found[0], nil
}

func remember(ctx context.Context, l *Listing) error { return models.Save(ctx, l.ID, l) }

// theirs is a listing at Etsy.
type theirs struct {
	ID     int64  `json:"listing_id"`
	ShopID int64  `json:"shop_id"`
	State  string `json:"state"`
	URL    string `json:"url"`
	Type   string `json:"listing_type"`
}

type property struct {
	ID       int64    `json:"property_id"`
	Name     string   `json:"property_name"`
	ScaleID  *int64   `json:"scale_id"`
	ValueIDs []int64  `json:"value_ids"`
	Values   []string `json:"values"`
}

type offering struct {
	Quantity  int64  `json:"quantity"`
	Enabled   bool   `json:"is_enabled"`
	Deleted   bool   `json:"is_deleted"`
	Price     amount `json:"price"`
	Readiness *int64 `json:"readiness_state_id"`
}

type product struct {
	SKU        string     `json:"sku"`
	Deleted    bool       `json:"is_deleted"`
	Offerings  []offering `json:"offerings"`
	Properties []property `json:"property_values"`
}

// inventory is everything that shoppers can choose from in a listing.
type inventory struct {
	Products            []product `json:"products"`
	PriceOnProperty     []int64   `json:"price_on_property"`
	QuantityOnProperty  []int64   `json:"quantity_on_property"`
	SKUOnProperty       []int64   `json:"sku_on_property"`
	ReadinessOnProperty []int64   `json:"readiness_state_on_property"`
}

// shown is how many units of each SKU the listing says there are.
func (i inventory) shown() map[string]int64 {
	counts := map[string]int64{}

	for _, p := range i.Products {
		if p.Deleted {
			continue
		}

		counts[p.SKU] += 0
		for _, o := range p.Offerings {
			if o.Enabled && !o.Deleted {
				counts[p.SKU] += o.Quantity
			}
		}
	}

	return counts
}

func (c *client) listing(ctx context.Context, id int64) (found theirs, gone bool, err error) {
	if err = c.do(ctx, call{path: listingPath(id)}, &found); missing(err) {
		return found, true, nil
	}

	return found, false, err
}

func (c *client) inventory(ctx context.Context, id int64) (found inventory, err error) {
	err = c.do(ctx, call{path: listingPath(id) + "/inventory"}, &found)

	return found, err
}

// change writes some of a listing's own fields.
func (c *client) change(ctx context.Context, l Listing, fields url.Values) error {
	shop, err := c.shop(ctx)
	if err != nil {
		return err
	}

	return c.do(ctx, call{method: http.MethodPatch, path: shop + l.path(), form: fields}, nil)
}

func sum(counts map[string]int64) (total int64) {
	for _, count := range counts {
		total += count
	}

	return total
}

// offered is what can be sold of a listing, by SKU.
func (l Listing) offered(state string, shown map[string]int64) map[string]int64 {
	counts := map[string]int64{}

	for sku, count := range shown {
		if l.State == paused {
			count = 0
		} else if state == soldOut {
			count = l.Kept.V.Held[sku]
		} else {
			count += l.Kept.V.Held[sku]
		}

		counts[sku] = count
	}

	return counts
}

// describe is what the engine knows about a listing.
func (l Listing) describe(counts map[string]int64) (connector.Product, []connector.Level) {
	described := connector.Product{ID: l.ListingKey}
	var levels []connector.Level

	skus := []string{}
	for sku := range counts {
		skus = append(skus, sku)
	}
	slices.Sort(skus)

	for _, sku := range skus {
		described.Variants = append(described.Variants, connector.Variant{ID: sku, Fields: connector.Fields{connector.SKU: sku}})
		levels = append(levels, connector.Level{VariantID: sku, LocationID: onlyLocation, Quantity: counts[sku]})
	}

	return described, levels
}
