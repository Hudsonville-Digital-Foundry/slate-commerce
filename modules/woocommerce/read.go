package woocommerce

import (
	"cmp"
	"context"
	"fmt"
	"html"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/woocommerce"
)

const (
	simple   = "simple"
	variable = "variable"
)

func (c *client) Read(ctx context.Context, since time.Time, yield func(connector.Batch) error) error {
	if since.IsZero() {
		return c.ReadFrom(ctx, "", yield)
	}

	query := everything()

	moment := since.UTC().Format("2006-01-02T15:04:05")
	query.Set("modified_after", moment)
	query.Set("dates_are_gmt", "true")

	read := map[int64]bool{}
	if err := c.readProducts(ctx, query, func(batch connector.Batch) error {
		for _, p := range batch.Products {
			id, _ := strconv.ParseInt(p.ID, 10, 64)
			read[id] = true
		}

		return yield(batch)
	}); err != nil {
		return err
	}

	// An order takes stock without changing when the product was modified...
	var sold []string
	err := woocommerce.All(ctx, c.api, "/orders", url.Values{"modified_after": {moment}, "dates_are_gmt": {"true"}, "status": {"any"}, "orderby": {"id"}},
		func(orders []woocommerce.Order) error {
			for _, order := range orders {
				for _, item := range order.Items {
					if item.ProductID != 0 && !read[item.ProductID] {
						read[item.ProductID] = true
						sold = append(sold, strconv.FormatInt(item.ProductID, 10))
					}
				}
			}

			return nil
		})
	if err != nil {
		return err
	}

	for ids := range slices.Chunk(sold, 100) {
		query := url.Values{"include": {strings.Join(ids, ",")}, "status": {"any"}, "orderby": {"id"}}
		if err := c.readProducts(ctx, query, yield); err != nil {
			return err
		}
	}

	return nil
}

func everything() url.Values {
	return url.Values{"orderby": {"id"}, "order": {"asc"}, "status": {"any"}}
}

// ReadFrom uses the number of a page and the last ID on it as its bookmark.
func (c *client) ReadFrom(ctx context.Context, bookmark string, yield func(connector.Batch) error) error {
	number, id, _ := strings.Cut(bookmark, " ")
	start, _ := strconv.Atoi(number)
	after, _ := strconv.ParseInt(id, 10, 64)

	page := max(start, 1)
	products, last, err := c.page(ctx, page)

	// When products are deleted, the ones after them move to earlier pages...
	for err == nil && page > 1 && (len(products) == 0 || products[0].ID > after) {
		page--
		products, last, err = c.page(ctx, page)
	}

	if err != nil {
		return err
	}

	for {
		batch, err := c.batch(ctx, slices.DeleteFunc(slices.Clone(products), func(p woocommerce.Product) bool { return p.ID <= after }))
		if err != nil {
			return err
		}

		if len(products) > 0 {
			batch.Bookmark = fmt.Sprintf("%d %d", page, products[len(products)-1].ID)
		}

		if err := yield(batch); err != nil || last {
			return err
		}

		page++
		if products, last, err = c.page(ctx, page); err != nil {
			return err
		}
	}
}

func (c *client) page(ctx context.Context, page int) ([]woocommerce.Product, bool, error) {
	return woocommerce.Page[woocommerce.Product](ctx, c.api, "/products", everything(), page)
}

func (c *client) readProducts(ctx context.Context, query url.Values, yield func(connector.Batch) error) error {
	return woocommerce.All(ctx, c.api, "/products", query, func(products []woocommerce.Product) error {
		batch, err := c.batch(ctx, products)
		if err != nil {
			return err
		}

		return yield(batch)
	})
}

func (c *client) batch(ctx context.Context, products []woocommerce.Product) (connector.Batch, error) {
	var batch connector.Batch

	for _, p := range products {
		// Groups and links to other shops have nothing of their own to sell...
		if p.Type != simple && p.Type != variable {
			continue
		}

		described, levels, err := c.complete(ctx, p)
		if err != nil {
			return batch, err
		}

		batch.Products = append(batch.Products, described)
		batch.Levels = append(batch.Levels, levels...)
	}

	return batch, nil
}

// complete adds a product's variations.
func (c *client) complete(ctx context.Context, p woocommerce.Product) (connector.Product, []connector.Level, error) {
	variants := []woocommerce.Product{p}

	if p.Type == variable {
		var err error
		if variants, err = c.api.Variations(ctx, p.ID); err != nil {
			return connector.Product{}, nil, err
		}
	}

	described := c.describe(p, variants)

	var levels []connector.Level
	for _, v := range variants {
		if v.ManageStock && v.StockQuantity != nil {
			levels = append(levels, connector.Level{VariantID: strconv.FormatInt(v.ID, 10), LocationID: onlyLocation, Quantity: int64(*v.StockQuantity)})
		}
	}

	return described, levels, nil
}

func (c *client) describe(p woocommerce.Product, variants []woocommerce.Product) connector.Product {
	images := make([]string, len(p.Images))
	for i, image := range p.Images {
		images[i] = image.Src
	}

	described := connector.Product{ID: strconv.FormatInt(p.ID, 10), Fields: connector.Fields{
		connector.Title: plain(p.Name), connector.Description: p.Description, connector.Vendor: first(p.Brands),
		connector.ProductType: first(p.Categories), connector.Tags: connector.TagList(names(p.Tags)),
		connector.Images: connector.List(images), connector.Status: connector.Draft,
	}}
	if p.Status == "publish" {
		described.Fields[connector.Status] = connector.Active
	}

	if p.Type == variable {
		for _, a := range p.Attributes {
			if a.Variation {
				described.Options = append(described.Options, plain(a.Name))
			}
		}
	}

	for _, v := range variants {
		price, before := c.prices(v)
		found := connector.Variant{ID: strconv.FormatInt(v.ID, 10), Untracked: !bool(v.ManageStock) || v.StockQuantity == nil, Fields: connector.Fields{
			connector.SKU: v.SKU, connector.Barcode: v.GlobalUniqueID, connector.Price: price, connector.CompareAtPrice: before,
		}}

		// A variation without a SKU answers with the one of its product...
		if p.Type == variable && v.SKU == p.SKU {
			found.Fields[connector.SKU] = ""
		}

		for _, option := range described.Options {
			at := slices.IndexFunc(v.Attributes, func(a woocommerce.Attribute) bool { return strings.EqualFold(plain(a.Name), option) })
			if at < 0 {
				found.OptionValues = append(found.OptionValues, "Any")
			} else {
				found.OptionValues = append(found.OptionValues, cmp.Or(plain(v.Attributes[at].Option), "Any"))
			}
		}

		described.Variants = append(described.Variants, found)
	}

	return described
}

// prices tells what a product costs now, and what it cost before the sale.
func (c *client) prices(p woocommerce.Product) (price, before string) {
	regular := connector.Money(p.RegularPrice, c.account.Currency)
	if p.OnSale && p.SalePrice != "" {
		return connector.Money(p.SalePrice, c.account.Currency), regular
	}

	return regular, ""
}

// plain undoes what WordPress does to names, which it keeps ready for use in a
// web page, such as "Salt &amp; pepper".
func plain(name string) string { return html.UnescapeString(name) }

func names(terms []woocommerce.Term) []string {
	names := make([]string, len(terms))
	for i, t := range terms {
		names[i] = plain(t.Name)
	}

	return names
}

func first(terms []woocommerce.Term) string {
	if len(terms) == 0 {
		return ""
	}

	return plain(terms[0].Name)
}
