package shopify

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

type page struct {
	HasNextPage bool
	EndCursor   string
}

type product struct {
	ID, Title, DescriptionHTML, Vendor, ProductType, Status string
	Tags                                                    []string
	Options                                                 []struct{ Name string }
	Media                                                   struct {
		PageInfo page
		Nodes    []media
	}
	Variants struct {
		PageInfo page
		Nodes    []variant
	}
}

// media is an image, a video, or something that Slate doesn't have, such as a
// 3D model.
type media struct {
	ID, MediaContentType, Status string
	Image                        *struct{ URL string }
	Sources                      []videoSource
	OriginalSource               *videoSource
	OriginURL                    string
}

type videoSource struct {
	URL, MimeType string
	Height        int
}

type variant struct {
	ID, SKU, Price  string
	CompareAtPrice  *string
	Barcode         *string
	SelectedOptions []struct{ Name, Value string }
	// RequiresComponents is true for a bundle.
	RequiresComponents bool
	InventoryItem      struct {
		ID       string
		Tracked  bool
		UnitCost *struct{ Amount string }
	}
}

// A query can only cost so much, so the few products with more variants or
// images than this are completed one by one.
const (
	productFields = `
		id title descriptionHtml vendor productType tags status
		options { name }
		media(first: 8) { pageInfo { hasNextPage endCursor } nodes {` + mediaFields + `} }
		variants(first: 20) { pageInfo { hasNextPage endCursor } nodes {` + variantFields + `} }`
	mediaFields = `
		id mediaContentType status ... on MediaImage { image { url } }
		... on Video { sources { url mimeType height } originalSource { url mimeType height } } ... on ExternalVideo { originUrl }`
	variantFields = `
		id sku price compareAtPrice barcode requiresComponents selectedOptions { name value } inventoryItem { id tracked unitCost { amount } }`
)

func (c *client) Read(ctx context.Context, since time.Time, yield func(connector.Batch) error) error {
	filter := ""
	if !since.IsZero() {
		filter = "updated_at:>='" + since.UTC().Format(time.RFC3339) + "'"
	}

	return c.read(ctx, filter, bookmark{}, yield)
}

// bookmark is the last page that was read. Without a location, that is a page
// of products, and otherwise one of the counts there.
type bookmark struct{ location, cursor string }

func (b bookmark) String() string {
	if b.cursor == "" {
		return ""
	}

	return b.location + " " + b.cursor
}

func (b bookmark) after() *string {
	if b.cursor == "" {
		return nil
	}

	return &b.cursor
}

func (c *client) ReadFrom(ctx context.Context, from string, yield func(connector.Batch) error) error {
	location, cursor, _ := strings.Cut(from, " ")

	return c.read(ctx, "", bookmark{location, cursor}, yield)
}

func (c *client) read(ctx context.Context, filter string, from bookmark, yield func(connector.Batch) error) error {
	if from.location == "" {
		if err := c.readProducts(ctx, filter, from.after(), yield); err != nil {
			return err
		}
	}

	locations, err := c.Locations(ctx)
	if err != nil {
		return err
	}

	// If the location is gone, all counts are read again...
	at := max(0, slices.IndexFunc(locations, func(l connector.Location) bool { return l.ID == from.location }))

	for _, l := range locations[at:] {
		var after *string
		if l.ID == from.location {
			after = from.after()
		}

		if err := c.readLevels(ctx, l.ID, filter, after, yield); err != nil {
			return err
		}
	}

	return nil
}

func (c *client) readProducts(ctx context.Context, filter string, after *string, yield func(connector.Batch) error) error {
	for {
		var found struct {
			Products struct {
				PageInfo page
				Nodes    []product
			}
		}

		err := c.query(ctx, `
			query ($after: String, $filter: String) {
				products(first: 8, after: $after, query: $filter, sortKey: ID) { pageInfo { hasNextPage endCursor } nodes {`+productFields+`} }
			}`, vars{"after": after, "filter": filter}, &found)
		if err != nil {
			return err
		}

		batch := connector.Batch{Bookmark: bookmark{cursor: found.Products.PageInfo.EndCursor}.String()}
		for _, p := range found.Products.Nodes {
			complete, err := c.complete(ctx, p)
			if err != nil {
				return err
			}

			batch.Products = append(batch.Products, c.describe(complete))
		}

		if err := yield(batch); err != nil {
			return err
		}

		if after = &found.Products.PageInfo.EndCursor; !found.Products.PageInfo.HasNextPage {
			return nil
		}
	}
}

type quantities []struct{ Quantity int64 }

func (c *client) readLevels(ctx context.Context, locationID, filter string, after *string, yield func(connector.Batch) error) error {
	for {
		var found struct {
			Location *struct {
				InventoryLevels struct {
					PageInfo page
					Nodes    []struct {
						Item struct {
							Variants struct{ Nodes []struct{ ID string } }
						}
						Quantities quantities
					}
				}
			}
		}

		err := c.query(ctx, `
			query ($id: ID!, $after: String, $filter: String) {
				location(id: $id) {
					inventoryLevels(first: 80, after: $after, query: $filter) {
						pageInfo { hasNextPage endCursor }
						nodes { item { variants(first: 1) { nodes { id } } } quantities(names: ["available"]) { quantity } }
					}
				}
			}`, vars{"id": locationID, "after": after, "filter": filter}, &found)
		if err != nil || found.Location == nil {
			return err
		}

		batch := connector.Batch{Bookmark: bookmark{locationID, found.Location.InventoryLevels.PageInfo.EndCursor}.String()}
		for _, l := range found.Location.InventoryLevels.Nodes {
			for _, v := range l.Item.Variants.Nodes {
				if len(l.Quantities) > 0 {
					batch.Levels = append(batch.Levels, connector.Level{VariantID: v.ID, LocationID: locationID, Quantity: l.Quantities[0].Quantity})
				}
			}
		}

		if err := yield(batch); err != nil {
			return err
		}

		if after = &found.Location.InventoryLevels.PageInfo.EndCursor; !found.Location.InventoryLevels.PageInfo.HasNextPage {
			return nil
		}
	}
}

func (c *client) product(ctx context.Context, id string) (product, error) {
	var found struct{ Product *product }

	if err := c.query(ctx, `query ($id: ID!) { product(id: $id) {`+productFields+`} }`, vars{"id": id}, &found); err != nil {
		return product{}, err
	}

	if found.Product == nil {
		return product{}, &connector.Problem{Message: "Shopify doesn't have this product anymore."}
	}

	return c.complete(ctx, *found.Product)
}

func (c *client) complete(ctx context.Context, p product) (product, error) {
	for p.Variants.PageInfo.HasNextPage {
		var more struct{ Product *product }

		err := c.query(ctx, `
			query ($id: ID!, $after: String) {
				product(id: $id) { variants(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes {`+variantFields+`} } }
			}`, vars{"id": p.ID, "after": p.Variants.PageInfo.EndCursor}, &more)
		if err != nil || more.Product == nil {
			return p, err
		}

		p.Variants.Nodes = append(p.Variants.Nodes, more.Product.Variants.Nodes...)
		p.Variants.PageInfo = more.Product.Variants.PageInfo
	}

	for p.Media.PageInfo.HasNextPage {
		var more struct{ Product *product }

		err := c.query(ctx, `
			query ($id: ID!, $after: String) {
				product(id: $id) { media(first: 100, after: $after) { pageInfo { hasNextPage endCursor } nodes {`+mediaFields+`} } }
			}`, vars{"id": p.ID, "after": p.Media.PageInfo.EndCursor}, &more)
		if err != nil || more.Product == nil {
			return p, err
		}

		p.Media.Nodes = append(p.Media.Nodes, more.Product.Media.Nodes...)
		p.Media.PageInfo = more.Product.Media.PageInfo
	}

	return p, nil
}

func (c *client) describe(p product) connector.Product {
	described := connector.Product{
		ID: p.ID,
		Fields: connector.Fields{
			connector.Title: p.Title, connector.Description: p.DescriptionHTML, connector.Vendor: p.Vendor,
			connector.ProductType: p.ProductType, connector.Tags: connector.TagList(p.Tags), connector.Status: status(p.Status),
		},
	}

	if images, ready := addresses(p.Media.Nodes, true); ready {
		described.Fields[connector.Images] = connector.List(images)
	}
	if videos, ready := addresses(p.Media.Nodes, false); ready {
		described.Fields[connector.Videos] = connector.List(videos)
	}

	plain := len(p.Options) == 1 && p.Options[0].Name == "Title" && len(p.Variants.Nodes) == 1
	if !plain {
		for _, option := range p.Options {
			described.Options = append(described.Options, option.Name)
		}
	}

	for _, v := range p.Variants.Nodes {
		fields := connector.Fields{
			connector.SKU: v.SKU, connector.Barcode: text(v.Barcode), connector.Cost: "",
			connector.Price:          connector.Money(v.Price, c.account.Currency),
			connector.CompareAtPrice: connector.Money(text(v.CompareAtPrice), c.account.Currency),
		}
		if cost := v.InventoryItem.UnitCost; cost != nil {
			fields[connector.Cost] = connector.Money(cost.Amount, c.account.Currency)
		}

		// Shopify works out the stock of its own bundles, and takes no counts for them...
		untracked := !v.InventoryItem.Tracked || v.RequiresComponents
		found := connector.Variant{ID: v.ID, StockID: v.InventoryItem.ID, Fields: fields, Untracked: untracked}
		if !plain {
			for _, option := range v.SelectedOptions {
				found.OptionValues = append(found.OptionValues, option.Value)
			}
		}

		described.Variants = append(described.Variants, found)
	}

	return described
}

// addresses lists a product's images, or else its videos. Shopify copies new
// ones in the background, and their addresses aren't known until then.
func addresses(all []media, images bool) (found []string, ready bool) {
	found = []string{}

	for _, m := range all {
		if images != (m.MediaContentType == "IMAGE") {
			continue
		}
		if m.Status == "PROCESSING" || m.Status == "UPLOADED" {
			return nil, false
		}

		if address := m.address(); address != "" {
			found = append(found, address)
		}
	}

	return found, true
}

func (m media) address() string {
	if m.Image != nil {
		address, _, _ := strings.Cut(m.Image.URL, "?")

		return address
	}

	if m.OriginURL != "" {
		return m.OriginURL
	}

	// The original can be in a format that browsers don't play, and very large...
	best := videoSource{}
	for _, source := range m.Sources {
		if source.MimeType == "video/mp4" && source.Height > best.Height {
			best = source
		}
	}
	if best.URL == "" && m.OriginalSource != nil {
		best = *m.OriginalSource
	}
	address, _, _ := strings.Cut(best.URL, "?")

	return address
}

func text(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

func status(theirs string) string {
	switch theirs {
	case "DRAFT":
		return connector.Draft
	case "ARCHIVED":
		return connector.Archived
	default:
		return connector.Active
	}
}
