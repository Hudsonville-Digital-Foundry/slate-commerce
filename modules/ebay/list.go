package ebay

import (
	"cmp"
	"context"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/date"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

const (
	titleLength       = 80
	skuLength         = 50
	descriptionLength = 4000
	specificLength    = 65
	itemImages        = 24
	groupImages       = 12
)

// List writes the items first, then the group that holds them together when
// there are several, then the offers, and publishes at last. All but the last
// step can't be seen by shoppers, and each can be repeated.
func (c *client) List(ctx context.Context, listing connector.Listing) (connector.Listed, error) {
	listed, err := c.list(ctx, listing)

	return listed, explain(err)
}

func (c *client) list(ctx context.Context, listing connector.Listing) (connector.Listed, error) {
	if err := check(listing); err != nil {
		return connector.Listed{}, err
	}

	images := connector.Split(listing.Images)
	grouped := len(listing.Options) > 0

	known, err := c.items().WhereEq("listing_key", listing.Key).Get(ctx)
	if err != nil {
		return connector.Listed{}, err
	}

	if len(known) > 0 && known[0].Grouped != grouped {
		return connector.Listed{}, &connector.Problem{Message: "This product had one variant when it was listed and now has several, or the other way around. End the listing and list it again."}
	}

	details, err := c.conditionDetails(ctx, listing.Details)
	if err != nil {
		return connector.Listed{}, err
	}

	location, err := c.location(ctx)
	if err != nil {
		return connector.Listed{}, err
	}

	items, offers := make([]Item, len(listing.Variants)), make([]offer, len(listing.Variants))
	left := int64(0)

	for i, v := range listing.Variants {
		at := slices.IndexFunc(known, func(item Item) bool { return item.SKU == v.SKU })

		if at < 0 {
			if offers[i], err = c.offer(ctx, v.SKU); err != nil {
				return connector.Listed{}, err
			}
			if offers[i].live() {
				return connector.Listed{}, &connector.Problem{Message: "eBay has a listing with the SKU " + v.SKU + " already. End that one first."}
			}

			// This is noted before anything is for sale, so that the listing is
			// recognized if the answer gets lost...
			items[i] = Item{SKU: v.SKU, ListingKey: listing.Key, Grouped: grouped, Quantity: v.Quantity, Sold: offers[i].sold(), CountedAt: date.Now(ctx)}
			if err := c.remember(ctx, items[i]); err != nil {
				return connector.Listed{}, err
			}
		} else {
			items[i] = known[at]

			now, err := c.state(ctx, items[i])
			if err != nil {
				return connector.Listed{}, err
			}

			if offers[i] = now.offer; !now.gone {
				items[i].Quantity = now.available
			}
			items[i].Sold, items[i].CountedAt = now.offer.sold(), date.Now(ctx)
		}

		left += items[i].Quantity
	}

	live := slices.ContainsFunc(offers, offer.live)
	if left == 0 && !live {
		return connector.Listed{}, &connector.Problem{Message: "None are left to sell."}
	}

	for i, v := range listing.Variants {
		if err := c.do(ctx, call{method: http.MethodPut, path: itemPath(v.SKU), body: itemBody(listing, v, items[i].Quantity, details)}, nil); err != nil {
			return connector.Listed{}, err
		}
	}

	if grouped {
		if err := c.do(ctx, call{method: http.MethodPut, path: groupPath(listing.Key), body: groupBody(listing, images)}, nil); err != nil {
			return connector.Listed{}, err
		}
	}

	for i, v := range listing.Variants {
		if offers[i].ID, err = c.saveOffer(ctx, offers[i], listing, v, items[i].Quantity, location); err != nil {
			return connector.Listed{}, err
		}
	}

	listingID := ""
	if at := slices.IndexFunc(offers, offer.live); at >= 0 && offers[at].Listing != nil {
		listingID = offers[at].Listing.ID
	}

	if slices.ContainsFunc(offers, func(o offer) bool { return !o.live() }) {
		if listingID, err = c.publish(ctx, listing.Key, grouped, offers); err != nil {
			return connector.Listed{}, err
		}
	}

	product := connector.Product{ID: listing.Key}
	var levels []connector.Level

	for i, item := range items {
		if !offers[i].live() {
			// A new listing starts counting at zero...
			item.Sold = 0
		}
		if err := c.remember(ctx, item); err != nil {
			return connector.Listed{}, err
		}

		product.Variants = append(product.Variants, connector.Variant{ID: item.SKU, Fields: connector.Fields{connector.SKU: item.SKU}})
		levels = append(levels, connector.Level{VariantID: item.SKU, LocationID: onlyLocation, Quantity: item.Quantity})
	}

	dropped := slices.DeleteFunc(known, func(item Item) bool {
		return slices.ContainsFunc(items, func(i Item) bool { return i.SKU == item.SKU })
	})
	last, err := c.drop(ctx, dropped)
	if err != nil {
		return connector.Listed{}, err
	}

	return connector.Listed{ID: listingID, URL: c.listingURL(listingID), Product: product, Levels: append(levels, last...)}, nil
}

func check(listing connector.Listing) error {
	images := connector.Split(listing.Images)

	switch {
	case len(images) == 0:
		return &connector.Problem{Message: "eBay needs at least one picture."}
	case slices.ContainsFunc(images, func(address string) bool { return !strings.HasPrefix(address, "https://") }):
		return &connector.Problem{Message: "eBay only fetches pictures from an https address, and this store doesn't have one yet."}
	case len([]rune(listing.Details.Title)) > titleLength:
		return &connector.Problem{Message: fmt.Sprintf("The title has more than %d characters.", titleLength)}
	}

	for _, v := range listing.Variants {
		if len(v.SKU) > skuLength {
			return &connector.Problem{Message: fmt.Sprintf("The SKU %s has more than %d characters.", v.SKU, skuLength)}
		}
	}

	return nil
}

func (c *client) listingURL(id string) string {
	if c.testing() {
		return "https://www.sandbox.ebay.com/itm/" + id
	}

	return "https://www." + c.marketplace().site + "/itm/" + id
}

// location is where the items are, which eBay wants to know before anything
// can be listed. An address can't be corrected there, so another one gets
// another key.
func (c *client) location(ctx context.Context) (string, error) {
	country, code := strings.ToUpper(strings.TrimSpace(c.account.Settings["country"])), strings.ToUpper(strings.TrimSpace(c.account.Settings["postal_code"]))
	key := "slate-" + country + "-" + notKey.ReplaceAllString(code, "")

	path := inventory + "/location/" + url.PathEscape(key)

	err := c.do(ctx, call{path: path}, nil)
	if !missing(err) {
		return key, err
	}

	return key, c.do(ctx, call{method: http.MethodPost, path: path, body: values{
		"name": "Slate", "merchantLocationStatus": "ENABLED", "locationTypes": []string{"WAREHOUSE"},
		"location": values{"address": values{"postalCode": code, "country": country}},
	}}, nil)
}

var (
	notKey = regexp.MustCompile(`[^A-Z0-9]`)
	tag    = regexp.MustCompile(`<[^>]*>`)
	gaps   = regexp.MustCompile(`\s+`)
)

func plain(description, fallback string) string {
	text := strings.TrimSpace(gaps.ReplaceAllString(html.UnescapeString(tag.ReplaceAllString(description, " ")), " "))

	return cut(cmp.Or(text, fallback), descriptionLength)
}

func cut(text string, limit int) string {
	if letters := []rune(text); len(letters) > limit {
		return string(letters[:limit])
	}

	return text
}

func aspects(listing connector.Listing, optionValues []string) map[string][]string {
	found := map[string][]string{}

	for name, text := range listing.Details.Specifics {
		isOption := slices.ContainsFunc(listing.Options, func(option string) bool { return strings.EqualFold(option, name) })

		for value := range strings.SplitSeq(text, ";") {
			if value = strings.TrimSpace(value); value != "" && !isOption {
				found[name] = append(found[name], cut(value, specificLength))
			}
		}
	}

	for i, value := range optionValues {
		found[listing.Options[i]] = []string{cut(value, specificLength)}
	}

	return found
}

func itemBody(listing connector.Listing, v connector.ListingVariant, quantity int64, details []values) values {
	product := values{
		"title": listing.Details.Title, "description": plain(listing.Description, listing.Details.Title),
	}

	images, limit := connector.Split(listing.Images), itemImages
	options := []string(nil)
	if len(listing.Options) > 0 {
		images, limit, options = nil, groupImages, v.OptionValues
	}
	if v.Image != "" {
		images = append([]string{v.Image}, slices.DeleteFunc(images, func(image string) bool { return image == v.Image })...)
	}
	if len(images) > 0 {
		product["imageUrls"] = images[:min(len(images), limit)]
	}

	if found := aspects(listing, options); len(found) > 0 {
		product["aspects"] = found
	}

	switch len(v.Barcode) {
	case 12:
		product["upc"] = []string{v.Barcode}
	case 13:
		product["ean"] = []string{v.Barcode}
	}

	body := values{
		"availability": values{"shipToLocationAvailability": values{"quantity": quantity}},
		"condition":    listing.Details.Condition,
		"product":      product,
	}

	if note := strings.TrimSpace(listing.Details.ConditionNote); note != "" {
		body["conditionDescription"] = note
	}
	if len(details) > 0 {
		body["conditionDescriptors"] = details
	}
	if v.Weight > 0 {
		body["packageWeightAndSize"] = values{"weight": values{"value": v.Weight, "unit": "GRAM"}}
	}

	return body
}

func groupPath(key string) string {
	return inventory + "/inventory_item_group/" + url.PathEscape(key)
}

func groupBody(listing connector.Listing, images []string) values {
	skus, specifications := []string{}, []values{}

	for _, v := range listing.Variants {
		skus = append(skus, v.SKU)
	}

	for i, option := range listing.Options {
		offered := []string{}
		for _, v := range listing.Variants {
			if value := cut(v.OptionValues[i], specificLength); !slices.Contains(offered, value) {
				offered = append(offered, value)
			}
		}

		specifications = append(specifications, values{"name": option, "values": offered})
	}

	varies := values{"specifications": specifications}
	if option := pictured(listing); option != "" {
		varies["aspectsImageVariesBy"] = []string{option}
	}

	return values{
		"title": listing.Details.Title, "description": cmp.Or(listing.Description, listing.Details.Title), "imageUrls": images[:min(len(images), groupImages)],
		"aspects": aspects(connector.Listing{Details: listing.Details, Options: listing.Options}, nil), "variantSKUs": skus, "variesBy": varies,
	}
}

// pictured finds the option that the variants' pictures show, such as the
// color.
func pictured(listing connector.Listing) string {
	if !slices.ContainsFunc(listing.Variants, func(v connector.ListingVariant) bool { return v.Image != "" }) {
		return ""
	}

	for i, option := range listing.Options {
		shows := map[string]string{}

		if !slices.ContainsFunc(listing.Variants, func(v connector.ListingVariant) bool {
			before, seen := shows[v.OptionValues[i]]
			shows[v.OptionValues[i]] = v.Image

			return seen && before != v.Image
		}) {
			return option
		}
	}

	return ""
}

func (c *client) saveOffer(ctx context.Context, existing offer, listing connector.Listing, v connector.ListingVariant, quantity int64, location string) (string, error) {
	price, err := c.price(v.Price)
	if err != nil {
		return "", err
	}

	terms := listing.Details.Terms
	body := values{
		"sku": v.SKU, "marketplaceId": c.marketplace().id, "format": "FIXED_PRICE", "listingDuration": "GTC",
		"availableQuantity": quantity, "categoryId": listing.Details.CategoryID, "merchantLocationKey": location,
		"listingDescription": cmp.Or(listing.Description, listing.Details.Title), "pricingSummary": values{"price": price},
		"listingPolicies": values{
			"fulfillmentPolicyId": terms[shippingTerm], "paymentPolicyId": terms[paymentTerm], "returnPolicyId": terms[returnTerm],
			"bestOfferTerms": values{"bestOfferEnabled": terms[offersTerm] == "yes"},
		},
	}

	if len(listing.Options) > 0 {
		// Shoppers can't bargain over a listing with variations...
		delete(body["listingPolicies"].(values), "bestOfferTerms")
	}

	if existing.ID != "" {
		return existing.ID, c.do(ctx, call{method: http.MethodPut, path: offerPath(existing.ID), body: body}, nil)
	}

	var created struct {
		ID string `json:"offerId"`
	}
	err = c.do(ctx, call{method: http.MethodPost, path: inventory + "/offer", body: body}, &created)

	return created.ID, err
}

func offerPath(id string) string { return inventory + "/offer/" + url.PathEscape(id) }

func (c *client) publish(ctx context.Context, key string, grouped bool, offers []offer) (string, error) {
	request := call{method: http.MethodPost, path: offerPath(offers[0].ID) + "/publish"}
	if grouped {
		request.path = inventory + "/offer/publish_by_inventory_item_group"
		request.body = values{"inventoryItemGroupKey": key, "marketplaceId": c.marketplace().id}
	}

	var answer struct {
		ListingID string `json:"listingId"`
	}
	err := c.do(ctx, request, &answer)

	return answer.ListingID, err
}

// Unlist ends a listing. What was sold until then still has to be counted.
func (c *client) Unlist(ctx context.Context, key string) ([]connector.Level, error) {
	items, err := c.items().WhereEq("listing_key", key).Get(ctx)
	if err != nil {
		return nil, err
	}

	levels, err := c.drop(ctx, items)

	return levels, explain(err)
}

// drop takes items off sale, and forgets them.
func (c *client) drop(ctx context.Context, items []Item) ([]connector.Level, error) {
	var levels []connector.Level

	for _, item := range items {
		existing, err := c.offer(ctx, item.SKU)
		if err != nil {
			return nil, err
		}

		if err := c.withdraw(ctx, existing); err != nil {
			return nil, err
		}

		now, err := c.state(ctx, item)
		if err != nil {
			return nil, err
		}

		if !now.gone {
			levels = append(levels, connector.Level{VariantID: item.SKU, LocationID: onlyLocation, Quantity: now.available})
		}
	}

	return levels, c.forget(ctx, items...)
}

// Save writes prices, and the description and pictures of a whole listing.
// Everything else about a listing was chosen for eBay, and only changes there
// when staff change it.
func (c *client) Save(ctx context.Context, change connector.ProductChange) (connector.Product, error) {
	saved, err := c.save(ctx, change)

	return saved, explain(err)
}

func (c *client) save(ctx context.Context, change connector.ProductChange) (connector.Product, error) {
	items, err := c.items().WhereEq("listing_key", change.ID).Get(ctx)
	if err != nil {
		return connector.Product{}, err
	}
	if len(items) == 0 {
		return connector.Product{}, &connector.Problem{Message: ended}
	}

	description, describes := change.Fields[connector.Description]
	pictures, depicts := change.Fields[connector.Images]

	if depicts {
		if err := check(connector.Listing{Images: pictures}); err != nil {
			return connector.Product{}, err
		}
	}

	if describes || depicts {
		path, limit := itemPath(items[0].SKU), itemImages
		if items[0].Grouped {
			path, limit = groupPath(change.ID), groupImages
		}

		if err := c.revise(ctx, path, func(body values) {
			product := body
			if !items[0].Grouped {
				product, _ = body["product"].(values)
			}

			title, _ := product["title"].(string)
			if describes && items[0].Grouped {
				product["description"] = cmp.Or(description, title)
			} else if describes {
				product["description"] = plain(description, title)
			}

			if images := connector.Split(pictures); depicts {
				product["imageUrls"] = images[:min(len(images), limit)]
			}
		}); err != nil {
			return connector.Product{}, err
		}
	}

	product := connector.Product{ID: change.ID}

	for _, item := range items {
		product.Variants = append(product.Variants, connector.Variant{ID: item.SKU, Fields: connector.Fields{connector.SKU: item.SKU}})

		at := slices.IndexFunc(change.Variants, func(v connector.VariantChange) bool { return v.ID == item.SKU })
		if at < 0 && !describes {
			continue
		}

		existing, err := c.offer(ctx, item.SKU)
		if err != nil {
			return connector.Product{}, err
		}
		if !existing.live() {
			return connector.Product{}, &connector.Problem{Message: ended}
		}

		if describes {
			if err := c.revise(ctx, offerPath(existing.ID), func(body values) {
				body["listingDescription"] = cmp.Or(description, "-")
			}); err != nil {
				return connector.Product{}, err
			}
		}

		if at < 0 {
			continue
		}

		if ours, ok := change.Variants[at].Fields[connector.Price]; ok {
			price, err := c.price(ours)
			if err != nil {
				return connector.Product{}, err
			}

			if err := c.update(ctx, item.SKU, values{"sku": item.SKU, "offers": []values{{"offerId": existing.ID, "price": price}}}); err != nil {
				return connector.Product{}, err
			}
		}
	}

	return product, nil
}

// revise changes a part of something that eBay only replaces as a whole.
func (c *client) revise(ctx context.Context, path string, change func(body values)) error {
	body := values{}
	if err := c.do(ctx, call{path: path}, &body); err != nil {
		return err
	}

	for _, readOnly := range []string{"offerId", "status", "listing", "groupIds", "inventoryItemGroupKeys", "locale", "inventoryItemGroupKey"} {
		delete(body, readOnly)
	}

	change(body)

	return c.do(ctx, call{method: http.MethodPut, path: path, body: body}, nil)
}
