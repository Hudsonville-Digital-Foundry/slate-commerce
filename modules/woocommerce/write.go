package woocommerce

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/woocommerce"
)

type values map[string]any

func (c *client) Save(ctx context.Context, change connector.ProductChange) (connector.Product, error) {
	id := change.ID

	var err error
	if id == "" {
		id, err = c.create(ctx, change)
	} else {
		err = c.update(ctx, change)
	}
	if err != nil {
		return connector.Product{}, explain(err)
	}

	saved, err := c.api.Product(ctx, id)
	if err != nil {
		return connector.Product{}, explain(err)
	}

	described, _, err := c.complete(ctx, saved)

	return described, err
}

func (c *client) update(ctx context.Context, change connector.ProductChange) error {
	now, err := c.api.Product(ctx, change.ID)
	if err != nil {
		return err
	}

	body, err := c.productBody(ctx, change.Fields, now)
	if err != nil {
		return err
	}

	if now.Type != variable {
		for _, v := range change.Variants {
			if v.ID != change.ID {
				return &connector.Problem{Message: "This is a simple product in WooCommerce. Make it a variable product there to add variants."}
			}

			c.variantBody(body, v.Fields, now)
		}
	}

	if added := addedOptions(now, change); added != nil && now.Type == variable {
		body["attributes"] = added
	}

	if len(body) > 0 {
		if _, err := c.api.Do(ctx, http.MethodPut, "/products/"+change.ID, nil, body, nil); err != nil {
			return err
		}
	}

	if now.Type != variable || len(change.Variants) == 0 {
		return nil
	}

	return c.saveVariations(ctx, now.ID, change)
}

// addedOptions extends the product's attributes with the values of variants
// that are added, or returns nil when it has them all.
func addedOptions(now woocommerce.Product, change connector.ProductChange) []woocommerce.Attribute {
	extended := false
	attributes := slices.Clone(now.Attributes)

	for _, v := range change.Variants {
		if v.ID != "" {
			continue
		}

		for i, name := range change.Options {
			at := slices.IndexFunc(attributes, func(a woocommerce.Attribute) bool { return strings.EqualFold(plain(a.Name), name) })
			if at < 0 {
				continue
			}

			has := slices.ContainsFunc(attributes[at].Options, func(option string) bool { return plain(option) == v.OptionValues[i] })
			if !has {
				attributes[at].Options = append(slices.Clone(attributes[at].Options), v.OptionValues[i])
				extended = true
			}
		}
	}

	if !extended {
		return nil
	}

	return attributes
}

func (c *client) saveVariations(ctx context.Context, productID int64, change connector.ProductChange) error {
	current := map[string]woocommerce.Product{}

	if slices.ContainsFunc(change.Variants, func(v connector.VariantChange) bool { return v.ID != "" }) {
		variations, err := c.api.Variations(ctx, productID)
		if err != nil {
			return err
		}

		for _, v := range variations {
			current[strconv.FormatInt(v.ID, 10)] = v
		}
	}

	for variants := range slices.Chunk(change.Variants, 50) {
		created, updated := []values{}, []values{}

		for _, v := range variants {
			body := values{}
			c.variantBody(body, v.Fields, current[v.ID])

			if v.ID != "" {
				body["id"], _ = strconv.ParseInt(v.ID, 10, 64)
				updated = append(updated, body)

				continue
			}

			attributes := make([]woocommerce.Attribute, len(change.Options))
			for i, name := range change.Options {
				attributes[i] = woocommerce.Attribute{Name: name, Option: v.OptionValues[i]}
			}

			body["attributes"], body["manage_stock"], body["stock_quantity"] = attributes, true, 0
			created = append(created, body)
		}

		type outcome struct {
			ID    int64              `json:"id"`
			Error *woocommerce.Error `json:"error"`
		}
		var answer struct {
			Create []outcome `json:"create"`
			Update []outcome `json:"update"`
		}

		_, err := c.api.Do(ctx, http.MethodPost, fmt.Sprintf("/products/%d/variations/batch", productID), nil,
			values{"create": created, "update": updated}, &answer)
		if err != nil {
			return err
		}

		for _, o := range slices.Concat(answer.Create, answer.Update) {
			if o.Error != nil {
				o.Error.Status = http.StatusBadRequest

				return o.Error
			}
		}
	}

	return nil
}

func (c *client) create(ctx context.Context, change connector.ProductChange) (string, error) {
	body, err := c.productBody(ctx, change.Fields, woocommerce.Product{})
	if err != nil {
		return "", err
	}

	if len(change.Options) == 0 {
		body["type"], body["manage_stock"], body["stock_quantity"] = simple, true, 0
		for _, v := range change.Variants {
			c.variantBody(body, v.Fields, woocommerce.Product{})
		}
	} else {
		body["type"] = variable
		attributes := make([]woocommerce.Attribute, len(change.Options))

		for i, name := range change.Options {
			attributes[i] = woocommerce.Attribute{Name: name, Variation: true, Visible: true}
			for _, v := range change.Variants {
				if !slices.Contains(attributes[i].Options, v.OptionValues[i]) {
					attributes[i].Options = append(attributes[i].Options, v.OptionValues[i])
				}
			}
		}

		body["attributes"] = attributes
	}

	var created woocommerce.Product
	if _, err := c.api.Do(ctx, http.MethodPost, "/products", nil, body, &created); err != nil {
		return "", err
	}

	id := strconv.FormatInt(created.ID, 10)
	if len(change.Options) == 0 {
		return id, nil
	}

	if err := c.saveVariations(ctx, created.ID, change); err != nil {
		// Without this, a second attempt would leave two of them...
		_, undo := c.api.Do(ctx, http.MethodDelete, "/products/"+id, url.Values{"force": {"true"}}, nil, nil)
		if undo != nil {
			return "", fmt.Errorf("%w (and the unfinished product %s couldn't be removed: %w)", err, id, undo)
		}

		return "", err
	}

	return id, nil
}

func (c *client) productBody(ctx context.Context, fields connector.Fields, now woocommerce.Product) (values, error) {
	body := values{}

	for field, value := range fields {
		switch field {
		case connector.Title:
			body["name"] = value
		case connector.Description:
			body["description"] = value
		case connector.Status:
			if body["status"] = "draft"; value == connector.Active {
				body["status"] = "publish"
			}
		case connector.Tags:
			tags, err := c.terms(ctx, "tags", connector.Split(value))
			if err != nil {
				return nil, err
			}

			body["tags"] = tags
		case connector.Vendor:
			brands := []string{}
			if value != "" {
				brands = append(brands, value)
			}

			terms, err := c.terms(ctx, "brands", brands)
			if err != nil {
				return nil, err
			}

			body["brands"] = terms
		case connector.Images:
			images := []woocommerce.Image{}
			for _, address := range connector.Split(value) {
				image := woocommerce.Image{Src: address}

				// One that is there already must not be uploaded again...
				if at := slices.IndexFunc(now.Images, func(i woocommerce.Image) bool { return i.Src == address }); at >= 0 {
					image = woocommerce.Image{ID: now.Images[at].ID}
				}

				images = append(images, image)
			}

			body["images"] = images
		}
	}

	return body, nil
}

// terms finds or adds tags or brands by name.
func (c *client) terms(ctx context.Context, kind string, names []string) ([]values, error) {
	terms := []values{}

	for _, name := range names {
		var id int64

		err := woocommerce.All(ctx, c.api, "/products/"+kind, url.Values{"search": {name}}, func(found []woocommerce.Term) error {
			for _, t := range found {
				if strings.EqualFold(plain(t.Name), name) {
					id = t.ID
				}
			}

			return nil
		})
		if refused, ok := errors.AsType[*woocommerce.Error](err); ok && refused.Status == http.StatusNotFound && kind == "brands" {
			return nil, &connector.Problem{Message: "This WooCommerce has no brands. Update it to 9.6 or later, or don't sync the vendor."}
		}
		if err != nil {
			return nil, err
		}

		if id == 0 {
			var created woocommerce.Term
			_, err := c.api.Do(ctx, http.MethodPost, "/products/"+kind, nil, values{"name": name}, &created)

			if refused, ok := errors.AsType[*woocommerce.Error](err); ok && refused.Data.ResourceID != 0 {
				created.ID, err = refused.Data.ResourceID, nil
			}
			if err != nil {
				return nil, err
			}

			id = created.ID
		}

		terms = append(terms, values{"id": id})
	}

	return terms, nil
}

func (c *client) variantBody(body values, fields connector.Fields, now woocommerce.Product) {
	if sku, ok := fields[connector.SKU]; ok {
		body["sku"] = sku
	}

	if barcode, ok := fields[connector.Barcode]; ok {
		body["global_unique_id"] = barcode
	}

	price, priced := fields[connector.Price]
	before, compared := fields[connector.CompareAtPrice]
	if !priced && !compared {
		return
	}

	// WooCommerce has a regular and a sale price, so both follow from either
	// one of these...
	current, currentBefore := c.prices(now)
	if !priced {
		price = current
	}
	if !compared {
		before = currentBefore
	}

	if connector.ParseAmount(before) > connector.ParseAmount(price) {
		body["regular_price"], body["sale_price"] = connector.Decimal(before, c.account.Currency), connector.Decimal(price, c.account.Currency)
	} else {
		body["regular_price"], body["sale_price"] = connector.Decimal(price, c.account.Currency), ""
	}
}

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

func isProblem(err error) bool {
	_, ok := errors.AsType[*connector.Problem](err)

	return ok
}

// setStock replaces one count. WooCommerce can't compare before it writes, so
// the count is read right before.
func (c *client) setStock(ctx context.Context, change connector.StockChange) (connector.StockResult, error) {
	path := "/products/" + change.VariantID
	if change.VariantID != change.ProductID {
		path = "/products/" + change.ProductID + "/variations/" + change.VariantID
	}

	var now woocommerce.Product
	if _, err := c.api.Do(ctx, http.MethodGet, path, nil, nil, &now); err != nil {
		return connector.StockResult{}, err
	}

	if !now.ManageStock {
		return connector.StockResult{}, &connector.Problem{Message: "WooCommerce doesn't count this product's stock anymore."}
	}

	if now.StockQuantity != nil {
		quantity := int64(*now.StockQuantity)
		if quantity == change.To || change.From != nil && quantity != *change.From {
			return connector.StockResult{Quantity: quantity}, nil
		}
	}

	if _, err := c.api.Do(ctx, http.MethodPut, path, nil, values{"stock_quantity": change.To}, nil); err != nil {
		return connector.StockResult{}, err
	}

	return connector.StockResult{Quantity: change.To}, nil
}
