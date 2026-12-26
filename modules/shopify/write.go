package shopify

import (
	"context"
	"crypto/rand"
	"slices"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

var productInputs = map[connector.Field]string{
	connector.Title: "title", connector.Description: "descriptionHtml", connector.Vendor: "vendor", connector.ProductType: "productType",
}

func (c *client) Save(ctx context.Context, change connector.ProductChange) (connector.Product, error) {
	id := change.ID

	var err error
	if id == "" {
		id, err = c.create(ctx, change)
	} else {
		err = c.update(ctx, change)
	}
	if err != nil {
		return connector.Product{}, err
	}

	shortcoming := ""
	if err := c.publish(ctx, id, change.Channels); err != nil {
		// Trying to add it again would make a second one...
		if change.ID != "" {
			return connector.Product{}, err
		}
		shortcoming = "This product was added, but not to your sales channels. Add it to them in Shopify. The reason: " + err.Error()
	}

	saved, err := c.product(ctx, id)
	if err != nil {
		return connector.Product{}, err
	}

	described := c.describe(saved)
	described.Shortcoming = shortcoming

	return described, nil
}

// publish puts a product in sales channels. Without that, nobody can see it,
// even when it is active.
func (c *client) publish(ctx context.Context, id string, channels []string) error {
	if len(channels) == 0 {
		return nil
	}

	input := make([]vars, len(channels))
	for i, channel := range channels {
		input[i] = vars{"publicationId": channel}
	}

	var result struct{ PublishablePublish payload }

	err := c.query(ctx, `
		mutation ($id: ID!, $input: [PublicationInput!]!) { publishablePublish(id: $id, input: $input) { userErrors { field message } } }`,
		vars{"id": id, "input": input}, &result)
	if err != nil {
		return err
	}

	return result.PublishablePublish.problem()
}

func productInput(fields connector.Fields) vars {
	input := vars{}

	for field, name := range productInputs {
		if value, ok := fields[field]; ok {
			input[name] = value
		}
	}

	if tags, ok := fields[connector.Tags]; ok {
		input["tags"] = connector.Split(tags)
	}

	if status, ok := fields[connector.Status]; ok {
		input["status"] = strings.ToUpper(status)
	}

	return input
}

// files replaces the images among a product's media. Shopify removes whatever
// isn't in the list, so everything else has to be in it too.
func files(images string, now []media) []vars {
	files, added := []vars{}, connector.Split(images)
	add := func(address string) {
		files = append(files, vars{"originalSource": address, "contentType": "IMAGE"})
	}

	for _, m := range now {
		if m.MediaContentType != "IMAGE" {
			files = append(files, vars{"id": m.ID})
		} else if len(added) > 0 {
			add(added[0])
			added = added[1:]
		}
	}

	for _, address := range added {
		add(address)
	}

	return files
}

func (c *client) variantInput(fields connector.Fields) (input, item vars) {
	input, item = vars{}, vars{}

	if price, ok := fields[connector.Price]; ok {
		input["price"] = connector.Decimal(price, c.account.Currency)
	}

	if before, ok := fields[connector.CompareAtPrice]; ok {
		if input["compareAtPrice"] = nil; connector.ParseAmount(before) > 0 {
			input["compareAtPrice"] = connector.Decimal(before, c.account.Currency)
		}
	}

	if barcode, ok := fields[connector.Barcode]; ok {
		input["barcode"] = barcode
	}

	if sku, ok := fields[connector.SKU]; ok {
		item["sku"] = sku
	}

	if cost, ok := fields[connector.Cost]; ok {
		if item["cost"] = nil; cost != "" {
			item["cost"] = connector.Decimal(cost, c.account.Currency)
		}
	}

	return input, item
}

func optionValues(options, values []string) []vars {
	if len(options) == 0 {
		return []vars{{"optionName": "Title", "name": "Default Title"}}
	}

	chosen := make([]vars, len(options))
	for i, name := range options {
		chosen[i] = vars{"optionName": name, "name": values[i]}
	}

	return chosen
}

func (c *client) create(ctx context.Context, change connector.ProductChange) (string, error) {
	input := productInput(change.Fields)
	if images := change.Fields[connector.Images]; images != "" {
		input["files"] = files(images, nil)
	}

	names := change.Options
	if len(names) == 0 {
		names = []string{"Title"}
	}

	options := make([]vars, len(names))
	for i, name := range names {
		values := []string{"Default Title"}

		if len(change.Options) > 0 {
			values = nil
			for _, v := range change.Variants {
				if !slices.Contains(values, v.OptionValues[i]) {
					values = append(values, v.OptionValues[i])
				}
			}
		}

		choices := make([]vars, len(values))
		for j, value := range values {
			choices[j] = vars{"name": value}
		}

		options[i] = vars{"name": name, "values": choices}
	}
	input["productOptions"] = options

	variants := make([]vars, len(change.Variants))
	for i, v := range change.Variants {
		variant, item := c.variantInput(v.Fields)
		if sku, ok := item["sku"]; ok {
			variant["sku"] = sku
			delete(item, "sku")
		}

		item["tracked"] = true
		variant["inventoryItem"] = item
		variant["optionValues"] = optionValues(change.Options, v.OptionValues)
		variants[i] = variant
	}
	input["variants"] = variants

	return c.set(ctx, vars{"input": input})
}

// set runs productSet, which leaves alone what the input doesn't mention.
func (c *client) set(ctx context.Context, variables vars) (string, error) {
	var result struct {
		ProductSet struct {
			payload
			Product *struct{ ID string }
		}
	}

	err := c.query(ctx, `
		mutation ($input: ProductSetInput!, $identifier: ProductSetIdentifiers) {
			productSet(synchronous: true, input: $input, identifier: $identifier) { product { id } userErrors { code field message } }
		}`, variables, &result)
	if err != nil {
		return "", err
	}

	if err := result.ProductSet.problem(); err != nil || result.ProductSet.Product == nil {
		return "", err
	}

	return result.ProductSet.Product.ID, nil
}

func (c *client) update(ctx context.Context, change connector.ProductChange) error {
	if input := productInput(change.Fields); len(input) > 0 {
		input["id"] = change.ID

		var result struct{ ProductUpdate payload }

		err := c.query(ctx, `
			mutation ($product: ProductUpdateInput!) { productUpdate(product: $product) { userErrors { field message } } }`,
			vars{"product": input}, &result)
		if err != nil {
			return err
		}

		if err := result.ProductUpdate.problem(); err != nil {
			return err
		}
	}

	if images, ok := change.Fields[connector.Images]; ok {
		now, err := c.product(ctx, change.ID)
		if err != nil {
			return err
		}

		if _, err := c.set(ctx, vars{"identifier": vars{"id": change.ID}, "input": vars{"files": files(images, now.Media.Nodes)}}); err != nil {
			return err
		}
	}

	var updated, added []vars

	for _, v := range change.Variants {
		input, item := c.variantInput(v.Fields)

		if v.ID == "" {
			item["tracked"] = true
			input["optionValues"] = optionValues(change.Options, v.OptionValues)
			input["inventoryItem"] = item
			added = append(added, input)

			continue
		}

		if input["id"] = v.ID; len(item) > 0 {
			input["inventoryItem"] = item
		}
		updated = append(updated, input)
	}

	for _, write := range []struct {
		mutation string
		variants []vars
	}{
		{`mutation ($id: ID!, $variants: [ProductVariantsBulkInput!]!) {
			result: productVariantsBulkUpdate(productId: $id, variants: $variants) { userErrors { field message } }
		}`, updated},
		{`mutation ($id: ID!, $variants: [ProductVariantsBulkInput!]!) {
			result: productVariantsBulkCreate(productId: $id, variants: $variants) { userErrors { field message } }
		}`, added},
	} {
		for variants := range slices.Chunk(write.variants, 100) {
			var answer struct{ Result payload }

			if err := c.query(ctx, write.mutation, vars{"id": change.ID, "variants": variants}, &answer); err != nil {
				return err
			}

			if err := answer.Result.problem(); err != nil {
				return err
			}
		}
	}

	return nil
}

func (c *client) SetStock(ctx context.Context, changes []connector.StockChange) ([]connector.StockResult, error) {
	results := make([]connector.StockResult, len(changes))

	var known []int
	for i, change := range changes {
		if change.From != nil {
			known = append(known, i)

			continue
		}

		var err error
		if results[i], err = c.stockAt(ctx, change); err != nil {
			return nil, err
		}
	}

	if len(known) == 0 {
		return results, nil
	}

	// Shopify writes all of them or none, so when one is refused, each is
	// tried by itself...
	refused, err := c.setQuantities(ctx, changes, known)
	if err != nil {
		return nil, err
	}

	for _, i := range known {
		if len(refused.UserErrors) == 0 {
			results[i].Quantity = changes[i].To

			continue
		}

		if results[i], err = c.setQuantity(ctx, changes[i]); err != nil {
			return nil, err
		}
	}

	return results, nil
}

func (c *client) setQuantity(ctx context.Context, change connector.StockChange) (connector.StockResult, error) {
	refused, err := c.setQuantities(ctx, []connector.StockChange{change}, []int{0})
	if err != nil {
		return connector.StockResult{}, err
	}

	if len(refused.UserErrors) == 0 {
		return connector.StockResult{Quantity: change.To}, nil
	}

	now, stocked, err := c.quantity(ctx, change)

	switch {
	case err != nil:
		return connector.StockResult{}, err
	case !stocked:
		return c.stockAt(ctx, change)
	case refused.UserErrors[0].Code == "CHANGE_FROM_QUANTITY_STALE":
		return connector.StockResult{Quantity: now}, nil
	default:
		return connector.StockResult{Err: refused.problem()}, nil
	}
}

func (c *client) setQuantities(ctx context.Context, changes []connector.StockChange, chosen []int) (payload, error) {
	rows := make([]vars, len(chosen))
	for i, at := range chosen {
		change := changes[at]
		rows[i] = vars{
			"inventoryItemId": change.StockID, "locationId": change.LocationID, "quantity": change.To, "changeFromQuantity": *change.From,
		}
	}

	var result struct{ InventorySetQuantities payload }

	err := c.query(ctx, `
		mutation ($input: InventorySetQuantitiesInput!, $key: String!) {
			inventorySetQuantities(input: $input) @idempotent(key: $key) { userErrors { code field message } }
		}`, vars{"key": rand.Text(), "input": vars{"name": "available", "reason": "correction", "quantities": rows}}, &result)

	return result.InventorySetQuantities, err
}

// stockAt starts keeping stock of an item at a location.
func (c *client) stockAt(ctx context.Context, change connector.StockChange) (connector.StockResult, error) {
	if now, stocked, err := c.quantity(ctx, change); err != nil || stocked {
		return connector.StockResult{Quantity: now}, err
	}

	var result struct{ InventoryActivate payload }

	err := c.query(ctx, `
		mutation ($item: ID!, $location: ID!, $available: Int!, $key: String!) {
			inventoryActivate(inventoryItemId: $item, locationId: $location, available: $available) @idempotent(key: $key) { userErrors { field message } }
		}`, vars{"key": rand.Text(), "item": change.StockID, "location": change.LocationID, "available": change.To}, &result)
	if err != nil {
		return connector.StockResult{}, err
	}

	return connector.StockResult{Quantity: change.To, Err: result.InventoryActivate.problem()}, nil
}

func (c *client) quantity(ctx context.Context, change connector.StockChange) (available int64, stocked bool, err error) {
	var found struct {
		InventoryItem *struct {
			InventoryLevel *struct{ Quantities quantities }
		}
	}

	err = c.query(ctx, `
		query ($item: ID!, $location: ID!) {
			inventoryItem(id: $item) { inventoryLevel(locationId: $location) { quantities(names: ["available"]) { quantity } } }
		}`, vars{"item": change.StockID, "location": change.LocationID}, &found)
	if err != nil || found.InventoryItem == nil || found.InventoryItem.InventoryLevel == nil || len(found.InventoryItem.InventoryLevel.Quantities) == 0 {
		return 0, false, err
	}

	return found.InventoryItem.InventoryLevel.Quantities[0].Quantity, true, nil
}
