package lightspeed

import (
	"cmp"
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

type item struct {
	ID              string `json:"itemID"`
	Type            string `json:"itemType"`
	Description     string `json:"description"`
	SystemSKU       string `json:"systemSku"`
	CustomSKU       string `json:"customSku"`
	ManufacturerSKU string `json:"manufacturerSku"`
	UPC             string `json:"upc"`
	EAN             string `json:"ean"`
	Cost            string `json:"defaultCost"`
	MatrixID        string `json:"itemMatrixID"`
	Prices          struct {
		ItemPrice list[struct {
			Amount string `json:"amount"`
			Type   string `json:"useType"`
		}]
	}
	Manufacturer struct {
		Name string `json:"name"`
	}
	Category struct {
		Name string `json:"name"`
	}
	Tags struct {
		Tag list[tag] `json:"tag"`
	}
	Images struct {
		Image list[struct {
			Base     string `json:"baseImageURL"`
			PublicID string `json:"publicID"`
		}]
	}
	ItemAttributes struct {
		First  string `json:"attribute1"`
		Second string `json:"attribute2"`
		Third  string `json:"attribute3"`
	}
	ItemShops struct {
		ItemShop list[itemShop]
	}
}

// tag arrives as text, or as an object with a name.
type tag string

func (t *tag) UnmarshalJSON(data []byte) error {
	var named struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(data, &named) == nil {
		*t = tag(named.Name)

		return nil
	}

	return json.Unmarshal(data, (*string)(t))
}

type itemShop struct {
	ID       string  `json:"itemShopID"`
	ShopID   string  `json:"shopID"`
	OnHand   number  `json:"qoh"`
	Sellable *number `json:"sellable"`
}

// reserved is how many units on the shelf belong to someone already, such as
// those on a layaway.
func (s itemShop) reserved() int64 {
	if s.Sellable == nil {
		return 0
	}

	return max(0, int64(s.OnHand)-int64(*s.Sellable))
}

func (s itemShop) available() int64 { return int64(s.OnHand) - s.reserved() }

// matrix is a product with variants. Each variant is an item.
type matrix struct {
	ID               string `json:"itemMatrixID"`
	Description      string `json:"description"`
	ItemAttributeSet struct {
		First  string `json:"attributeName1"`
		Second string `json:"attributeName2"`
		Third  string `json:"attributeName3"`
	}
}

const (
	itemPrefix    = "item:"
	matrixPrefix  = "matrix:"
	itemRelations = `["ItemShops","Images","Tags","Manufacturer","Category","ItemAttributes"]`
	noInventory   = "non_inventory"
)

func (c *client) Read(ctx context.Context, since time.Time, yield func(connector.Batch) error) error {
	if since.IsZero() {
		return c.ReadFrom(ctx, "", yield)
	}

	query := url.Values{"load_relations": {itemRelations}, "sort": {"itemID"}}
	moment := ">," + since.UTC().Format(time.RFC3339)
	query.Set("timeStamp", moment)

	read := map[string]bool{}
	if err := c.readItems(ctx, query, func(batch connector.Batch) error {
		for _, p := range batch.Products {
			for _, v := range p.Variants {
				read[v.ID] = true
			}
		}

		return yield(batch)
	}); err != nil {
		return err
	}

	// A sale doesn't count as a change to the item...
	var moved []string
	err := pages(ctx, c, "InventoryLog", url.Values{"createTime": {moment}}, func(lines []struct {
		ItemID string `json:"itemID"`
	}) error {
		for _, line := range lines {
			if !read[line.ItemID] {
				read[line.ItemID] = true
				moved = append(moved, line.ItemID)
			}
		}

		return nil
	})
	if err != nil {
		return err
	}

	for ids := range slices.Chunk(moved, 100) {
		if err := c.readItems(ctx, url.Values{"load_relations": {itemRelations}, "itemID": {in(ids)}}, yield); err != nil {
			return err
		}
	}

	return nil
}

// ReadFrom uses the ID of the last item as its bookmark, because Lightspeed's
// own addresses of pages may expire.
func (c *client) ReadFrom(ctx context.Context, bookmark string, yield func(connector.Batch) error) error {
	query := url.Values{"load_relations": {itemRelations}, "sort": {"itemID"}}
	if bookmark != "" {
		query.Set("itemID", ">,"+bookmark)
	}

	return c.readItems(ctx, query, yield)
}

func in(ids []string) string { return "IN,[" + strings.Join(ids, ",") + "]" }

func (c *client) readItems(ctx context.Context, query url.Values, yield func(connector.Batch) error) error {
	last, sorted := int64(0), true

	return pages(ctx, c, "Item", query, func(items []item) error {
		batch, err := c.describe(ctx, items)
		if err != nil {
			return err
		}

		// Items that arrive in another order would be skipped...
		for _, i := range items {
			id, err := strconv.ParseInt(i.ID, 10, 64)
			sorted = sorted && err == nil && id > last
			last = id
		}
		if sorted && len(items) > 0 {
			batch.Bookmark = strconv.FormatInt(last, 10)
		}

		return yield(batch)
	})
}

func (i item) productID() string {
	if i.MatrixID != "" && i.MatrixID != "0" {
		return matrixPrefix + i.MatrixID
	}

	return itemPrefix + i.ID
}

func (c *client) describe(ctx context.Context, items []item) (connector.Batch, error) {
	var ids []string
	for _, i := range items {
		if id, ok := strings.CutPrefix(i.productID(), matrixPrefix); ok && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}

	matrices := map[string]matrix{}
	for chunk := range slices.Chunk(ids, 100) {
		query := url.Values{"itemMatrixID": {in(chunk)}, "load_relations": {`["ItemAttributeSet"]`}}

		err := pages(ctx, c, "ItemMatrix", query, func(found []matrix) error {
			for _, m := range found {
				matrices[matrixPrefix+m.ID] = m
			}

			return nil
		})
		if err != nil {
			return connector.Batch{}, err
		}
	}

	var batch connector.Batch
	at := map[string]int{}

	for _, i := range items {
		id := i.productID()
		m, varies := matrices[id]

		if _, ok := at[id]; !ok {
			at[id] = len(batch.Products)
			batch.Products = append(batch.Products, c.product(id, i, m))
		}

		p := &batch.Products[at[id]]
		p.Variants = append(p.Variants, c.variant(i, len(p.Options)))
		p.Partial = varies

		for _, s := range i.ItemShops.ItemShop {
			// Shop 0 is the total of the others...
			if s.ShopID != "0" && i.Type != noInventory {
				batch.Levels = append(batch.Levels, connector.Level{VariantID: i.ID, LocationID: s.ShopID, Quantity: s.available()})
			}
		}
	}

	return batch, nil
}

func (c *client) product(id string, i item, m matrix) connector.Product {
	tags := make([]string, len(i.Tags.Tag))
	for at, t := range i.Tags.Tag {
		tags[at] = string(t)
	}

	images := []string{}
	for _, image := range i.Images.Image {
		if image.Base != "" && image.PublicID != "" {
			images = append(images, strings.TrimRight(image.Base, "/")+"/"+image.PublicID)
		}
	}

	p := connector.Product{ID: id, Fields: connector.Fields{
		connector.Title: strings.TrimSpace(cmp.Or(m.Description, i.Description)), connector.Vendor: i.Manufacturer.Name,
		connector.ProductType: i.Category.Name, connector.Tags: connector.TagList(tags), connector.Images: connector.List(images),
	}}

	for _, name := range []string{m.ItemAttributeSet.First, m.ItemAttributeSet.Second, m.ItemAttributeSet.Third} {
		if name != "" {
			p.Options = append(p.Options, name)
		}
	}

	return p
}

func (c *client) sku(i item) string {
	switch c.account.Settings["sku"] {
	case systemID:
		return i.SystemSKU
	case manufacturerSKU:
		return strings.TrimSpace(i.ManufacturerSKU)
	default:
		return strings.TrimSpace(i.CustomSKU)
	}
}

func (c *client) variant(i item, options int) connector.Variant {
	v := connector.Variant{ID: i.ID, Untracked: i.Type == noInventory, Fields: connector.Fields{
		connector.Barcode: cmp.Or(i.UPC, i.EAN), connector.Cost: connector.Money(i.Cost, c.account.Currency),
		connector.SKU: c.sku(i),
	}}

	for _, price := range i.Prices.ItemPrice {
		if price.Type == "Default" {
			v.Fields[connector.Price] = connector.Money(price.Amount, c.account.Currency)
		}
	}

	attributes := []string{i.ItemAttributes.First, i.ItemAttributes.Second, i.ItemAttributes.Third}
	v.OptionValues = append(v.OptionValues, attributes[:min(options, len(attributes))]...)

	return v
}
