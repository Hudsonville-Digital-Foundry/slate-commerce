package lightspeed

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

type values map[string]any

func (c *client) Save(ctx context.Context, change connector.ProductChange) (connector.Product, error) {
	if change.ID == "" {
		return c.create(ctx, change)
	}

	if id, ok := strings.CutPrefix(change.ID, matrixPrefix); ok {
		return c.saveMatrix(ctx, id, change)
	}

	id := strings.TrimPrefix(change.ID, itemPrefix)

	body, err := c.productBody(ctx, change.Fields)
	if err != nil {
		return connector.Product{}, err
	}

	for _, v := range change.Variants {
		if v.ID != id {
			return connector.Product{}, addMatrix()
		}

		fields, err := c.variantBody(v.Fields)
		if err != nil {
			return connector.Product{}, err
		}
		maps.Copy(body, fields)
	}

	if err := c.write(ctx, http.MethodPut, "Item/"+url.PathEscape(id), body, &struct{}{}); err != nil {
		return connector.Product{}, err
	}

	return c.saved(ctx, url.Values{"itemID": {id}})
}

// Lightspeed ties the sizes and colors of a matrix to sets that are defined in
// the account, which Slate can't guess.
func addMatrix() error {
	return &connector.Problem{Message: "Slate can't add products with variants to Lightspeed. Add it there as a matrix with the same SKUs, and it will be matched."}
}

func (c *client) create(ctx context.Context, change connector.ProductChange) (connector.Product, error) {
	if len(change.Variants) != 1 || len(change.Options) > 0 {
		return connector.Product{}, addMatrix()
	}

	body, err := c.productBody(ctx, change.Fields)
	if err != nil {
		return connector.Product{}, err
	}

	fields, err := c.variantBody(change.Variants[0].Fields)
	if err != nil {
		return connector.Product{}, err
	}
	maps.Copy(body, fields)

	var created struct{ Item item }
	if err := c.write(ctx, http.MethodPost, "Item", body, &created); err != nil {
		return connector.Product{}, err
	}

	return c.saved(ctx, url.Values{"itemID": {created.Item.ID}})
}

func (c *client) saveMatrix(ctx context.Context, id string, change connector.ProductChange) (connector.Product, error) {
	for _, v := range change.Variants {
		if v.ID == "" {
			return connector.Product{}, addMatrix()
		}
	}

	if len(change.Fields) > 0 {
		body, err := c.productBody(ctx, change.Fields)
		if err != nil {
			return connector.Product{}, err
		}

		if err := c.write(ctx, http.MethodPut, "ItemMatrix/"+url.PathEscape(id), body, &struct{}{}); err != nil {
			return connector.Product{}, err
		}
	}

	for _, v := range change.Variants {
		body, err := c.variantBody(v.Fields)
		if err != nil {
			return connector.Product{}, err
		}

		if err := c.write(ctx, http.MethodPut, "Item/"+url.PathEscape(v.ID), body, &struct{}{}); err != nil {
			return connector.Product{}, err
		}
	}

	return c.saved(ctx, url.Values{"itemMatrixID": {id}})
}

func (c *client) saved(ctx context.Context, query url.Values) (connector.Product, error) {
	query.Set("load_relations", itemRelations)

	var items []item
	if err := pages(ctx, c, "Item", query, func(found []item) error {
		items = append(items, found...)

		return nil
	}); err != nil {
		return connector.Product{}, err
	}

	batch, err := c.describe(ctx, items)
	if err != nil {
		return connector.Product{}, err
	}

	if len(batch.Products) != 1 {
		return connector.Product{}, &connector.Problem{Message: "Lightspeed doesn't have this item anymore."}
	}

	return batch.Products[0], nil
}

func (c *client) write(ctx context.Context, method, name string, body values, result any) error {
	address, err := c.resource(ctx, name)
	if err != nil {
		return err
	}

	return c.request(ctx, method, address, body, result)
}

func (c *client) productBody(ctx context.Context, fields connector.Fields) (values, error) {
	body := values{}

	if title, ok := fields[connector.Title]; ok {
		body["description"] = title
	}

	if vendor, ok := fields[connector.Vendor]; ok {
		id, err := c.manufacturer(ctx, vendor)
		if err != nil {
			return nil, err
		}

		body["manufacturerID"] = id
	}

	return body, nil
}

// manufacturer finds or adds a brand.
func (c *client) manufacturer(ctx context.Context, name string) (string, error) {
	if name == "" {
		return "0", nil
	}

	type manufacturer struct {
		ID   string `json:"manufacturerID"`
		Name string `json:"name"`
	}

	id := ""
	err := pages(ctx, c, "Manufacturer", url.Values{"name": {name}}, func(found []manufacturer) error {
		for _, m := range found {
			if strings.EqualFold(m.Name, name) {
				id = m.ID
			}
		}

		return nil
	})
	if err != nil || id != "" {
		return id, err
	}

	var created struct{ Manufacturer manufacturer }
	err = c.write(ctx, http.MethodPost, "Manufacturer", values{"name": name}, &created)

	return created.Manufacturer.ID, err
}

const eanDigits = 13

func (c *client) variantBody(fields connector.Fields) (values, error) {
	body := values{}

	for field, value := range fields {
		switch field {
		case connector.SKU:
			switch c.account.Settings["sku"] {
			case systemID:
				return nil, &connector.Problem{Message: "Lightspeed gives out its system IDs itself, so the SKU can't be changed. Choose the custom SKU in the connection's settings, or make Lightspeed the source of truth for SKUs."}
			case manufacturerSKU:
				body["manufacturerSku"] = value
			default:
				body["customSku"] = value
			}
		case connector.Barcode:
			if len(value) == eanDigits {
				body["ean"], body["upc"] = value, ""
			} else {
				body["upc"], body["ean"] = value, ""
			}
		case connector.Cost:
			body["defaultCost"] = connector.Decimal(value, c.account.Currency)
		case connector.Price:
			body["Prices"] = values{"ItemPrice": []values{{"amount": connector.Decimal(value, c.account.Currency), "useTypeID": "1", "useType": "Default"}}}
		}
	}

	return body, nil
}

func (c *client) SetStock(ctx context.Context, changes []connector.StockChange) ([]connector.StockResult, error) {
	results := make([]connector.StockResult, len(changes))

	for i, change := range changes {
		var err error
		if results[i], err = c.setStock(ctx, change); err != nil {
			return nil, err
		}
	}

	return results, nil
}

// setStock replaces one count. Lightspeed can't compare before it writes, so
// the count is read right before.
func (c *client) setStock(ctx context.Context, change connector.StockChange) (connector.StockResult, error) {
	address, err := c.resource(ctx, "Item/"+url.PathEscape(change.VariantID))
	if err != nil {
		return connector.StockResult{}, err
	}

	var found struct{ Item item }
	if err := c.get(ctx, address, url.Values{"load_relations": {`["ItemShops"]`}}, &found); err != nil {
		return refused(err)
	}

	at := slices.IndexFunc(found.Item.ItemShops.ItemShop, func(s itemShop) bool { return s.ShopID == change.LocationID })
	if at < 0 {
		return refused(&connector.Problem{Message: "Lightspeed doesn't keep this item in this shop."})
	}

	shop := found.Item.ItemShops.ItemShop[at]
	if now := shop.available(); now == change.To || change.From != nil && now != *change.From {
		return connector.StockResult{Quantity: now}, nil
	}

	body := values{"ItemShops": values{"ItemShop": []values{{
		"itemShopID": shop.ID, "shopID": shop.ShopID, "qoh": strconv.FormatInt(change.To+shop.reserved(), 10),
	}}}}
	if err := c.request(ctx, http.MethodPut, address, body, &struct{}{}); err != nil {
		return refused(err)
	}

	return connector.StockResult{Quantity: change.To}, nil
}

// refused tells a change that was turned down from one that nobody knows the
// outcome of.
func refused(err error) (connector.StockResult, error) {
	if _, ok := errors.AsType[*connector.Problem](err); ok {
		return connector.StockResult{Err: err}, nil
	}

	return connector.StockResult{}, err
}
