// Package storefront is the public API that storefronts are built on.
package storefront

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/plans"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/pricing"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/reviews"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/videos"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/wholesale"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func ShowStore(r *web.Request) *web.Response {
	s := store.From(r)

	settings, err := marketing.LoadSettings(r)
	if err != nil {
		return web.Fail(err)
	}

	// What people agree to in a signup form, or null when there shouldn't be one...
	var signup *string
	if settings.SignupForm {
		signup = &settings.SignupText
	}

	alerts, err := marketing.Active(r, models.FlowBackInStock)
	if err != nil {
		return web.Fail(err)
	}

	copyAlerts, err := marketing.Active(r, models.FlowNewCopy)
	if err != nil {
		return web.Fail(err)
	}

	terms, open, err := wholesale.Applications(r)
	if err != nil {
		return web.Fail(err)
	}

	// What stands above the application form, or null when there shouldn't be one...
	var introduction *string
	if open {
		introduction = &terms.Introduction
	}

	included, err := store.PricesIncludeTax(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"name": s.Name, "currency": s.Currency, "prices_include_tax": included, "signup_text": signup, "stock_alerts": alerts, "copy_alerts": copyAlerts,
		"wholesale_text": introduction, "account_url": s.AccountURL(),
	})
}

type product struct {
	ID             int64             `json:"id"`
	Handle         string            `json:"handle"`
	Title          string            `json:"title"`
	Description    string            `json:"description_html"`
	Vendor         string            `json:"vendor"`
	ProductType    string            `json:"product_type"`
	Tags           []string          `json:"tags"`
	Options        []models.Option   `json:"options"`
	Metafields     map[string]string `json:"metafields"`
	SEOTitle       string            `json:"seo_title"`
	SEODescription string            `json:"seo_description"`
	UpdatedAt      time.Time         `json:"updated_at"`
	Images         []image           `json:"images"`
	Media          []medium          `json:"media"`
	Variants       []variant         `json:"variants"`
	Currency       string            `json:"currency"`
	PriceMin       int64             `json:"price_min"`
	PriceMax       int64             `json:"price_max"`
	Available      bool              `json:"available"`
	Rating         reviews.Summary   `json:"rating"`
	// Card is null for anything but a single trading card.
	Card *cardFacts `json:"card"`
	// SubscriptionPlans are the ways to get the product again and again, and
	// SubscriptionOnly says that shoppers have to choose one.
	SubscriptionPlans []plan `json:"subscription_plans"`
	SubscriptionOnly  bool   `json:"subscription_only"`
	// Preview says that shoppers can't see the product, only whoever has the link.
	Preview bool `json:"preview,omitzero"`
}

type plan struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	models.Interval
	// Every says the interval in words, such as every 2 weeks.
	Every string `json:"every"`
	// PercentOff is in hundredths of a percent.
	PercentOff int64 `json:"percent_off"`
}

type image struct {
	URL string `json:"url"`
	Alt string `json:"alt"`
	// Width and Height are null when Slate doesn't know them.
	Width   *int            `json:"width"`
	Height  *int            `json:"height"`
	Sources []images.Source `json:"sources"`
}

func describeImage(ctx context.Context, i models.ProductMedium) image {
	described := image{URL: images.Address(ctx, i), Alt: i.Alt, Sources: images.Sources(ctx, i)}

	if stored := i.StoredImage; stored != nil && stored.Width > 0 {
		described.Width, described.Height = &stored.Width, &stored.Height
	}

	return described
}

// medium is one thing in a product's gallery. Exactly one of Video and Embed is
// set for a video, and neither for an image.
type medium struct {
	Alt string `json:"alt"`
	// Image is the image itself, or the cover of a video if it has one.
	Image *image `json:"image"`
	Video *video `json:"video"`
	Embed *embed `json:"embed"`
}

type video struct {
	Sources []videos.Source `json:"sources"`
	Width   int             `json:"width"`
	Height  int             `json:"height"`
	Seconds float64         `json:"seconds"`
	Loops   bool            `json:"loops"`
}

type embed struct {
	Provider string `json:"provider"`
	URL      string `json:"url"`
}

func describeMedium(ctx context.Context, i models.ProductMedium) medium {
	if i.Video == nil {
		return medium{Alt: i.Alt, Image: new(describeImage(ctx, i))}
	}

	described := medium{Alt: i.Alt}
	if cover := images.Cover(i); cover != nil {
		described.Image = new(describeImage(ctx, *cover))
	}

	if i.Video.Provider != "" {
		described.Embed = &embed{i.Video.Provider, videos.Player(*i.Video)}

		return described
	}

	largest := i.Video.Sizes.V[len(i.Video.Sizes.V)-1]
	described.Video = &video{videos.Sources(ctx, *i.Video), largest.Width, largest.Height, i.Video.Seconds, i.Loops}

	return described
}

type variant struct {
	ID             int64    `json:"id"`
	Title          string   `json:"title"`
	SKU            string   `json:"sku"`
	Price          int64    `json:"price"`
	CompareAtPrice *int64   `json:"compare_at_price"`
	OptionValues   []string `json:"option_values"`
	Available      bool     `json:"available"`
	// Availability says whether it can be sent right away: in_stock, made_to_order
	// or sold_out.
	Availability string `json:"availability"`
	// MadeToOrder says that the store makes more once the stock is gone.
	MadeToOrder bool `json:"made_to_order"`
	// UnitsLeft is null unless the store shows it.
	UnitsLeft   *int64 `json:"units_left"`
	WeightGrams int64  `json:"weight_grams"`
	// OneOfAKind says that there is no other like it. It isn't in the answer
	// anymore once it sold.
	OneOfAKind bool `json:"one_of_a_kind"`
	// Photos show this very copy.
	Photos []image `json:"photos"`
	// Image is what shows this variant: its first photo, or one of the product's
	// images.
	Image *image `json:"image"`
	// Card is null for anything but copies of a trading card.
	Card *cardCopies `json:"card"`
	// Bundle is what is in one of these, or empty.
	Bundle []content `json:"bundle"`
}

// content is something in a bundle.
type content struct {
	Title        string `json:"title"`
	VariantTitle string `json:"variant_title"`
	Quantity     int64  `json:"quantity"`
	// Handle is null for what this store doesn't sell by itself.
	Handle *string `json:"handle"`
}

// loadContents finds out what is in the bundles among the variants.
func loadContents(ctx context.Context, variantIDs []int64) (map[int64][]content, error) {
	bundles, err := inventory.Contents(ctx, variantIDs)
	if err != nil || len(bundles) == 0 {
		return nil, err
	}

	var productIDs []int64
	for _, items := range bundles {
		for _, item := range items {
			productIDs = append(productIDs, item.Variant.ProductID)
		}
	}

	onSale, err := models.OnSale(store.From(ctx).ID).WhereIn("id", productIDs).Pluck[int64](ctx, "id")
	if err != nil {
		return nil, err
	}

	contents := map[int64][]content{}
	for id, items := range bundles {
		for _, item := range items {
			c := content{Title: item.Variant.Product.Title, VariantTitle: catalog.TitleIn(*item.Variant), Quantity: item.Quantity}
			if slices.Contains(onSale, item.Variant.ProductID) {
				c.Handle = &item.Variant.Product.Handle
			}
			contents[id] = append(contents[id], c)
		}
	}

	return contents, nil
}

type page[T any] struct {
	Data []T  `json:"data"`
	Meta meta `json:"meta"`
}

type meta struct {
	Page     int `json:"page"`
	LastPage int `json:"last_page"`
	PerPage  int `json:"per_page"`
	Total    int `json:"total"`
}

func metaOf[T any](p *pagination.Paginator[T]) meta {
	return meta{Page: p.CurrentPage(), LastPage: p.LastPage(), PerPage: p.PerPage(), Total: p.Total()}
}

type productQuery struct {
	Search     string `json:"search"`
	Collection string `json:"collection"`
	Tag        string `json:"tag"`
	Sort       string `json:"sort"`
	PerPage    int    `json:"per_page"`
	CardQuery
}

func (q *productQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Search, rule.Max(200)),
		rule.Field(&q.Sort, rule.In(models.Sorts...)),
		rule.Field(&q.PerPage, rule.Between(1, 100)),
		rule.Field(&q.Singles, rule.In("only", "none")),
		rule.Field(&q.Condition, rule.In("nm", "lp", "mp", "hp", "dmg", "graded")),
	)
}

func IndexProducts(r *web.Request) *web.Response {
	q := productQuery{PerPage: 24}
	if err := r.QueryInto(&q); err != nil {
		return web.Fail(err)
	}

	query := models.OnSale(store.From(r).ID).
		WhereContainsIf(q.Search != "", "title", q.Search)

	if q.Collection != "" {
		inside, err := model.Query[models.Collection]().WhereEq("store_id", store.From(r).ID).WhereEq("handle", q.Collection).First(r)
		if err != nil && !db.IsNotFound(err) {
			return web.Fail(err)
		}

		// A collection that isn't there has no rules, and no products...
		if query, err = catalog.In(query, inside); err != nil {
			return web.Fail(err)
		}
		q.Sort = cmp.Or(q.Sort, inside.Sort)
	}

	if q.Tag != "" {
		query = catalog.Tagged(query, q.Tag)
	}

	terms, err := pricing.For(r, nil, nil)
	if err != nil {
		return web.Fail(err)
	}

	found, err := catalog.Order(q.narrow(query), q.Sort, terms.SQL()).Paginate(r, r.Page(q.PerPage))
	if err != nil {
		return web.Fail(err)
	}

	products, err := describeProducts(r, found.Items())
	if err != nil {
		return web.Fail(err)
	}

	return cached(web.JSON(page[product]{products, metaOf(found)}))
}

func ShowProduct(r *web.Request) *web.Response {
	if token := r.URL.Query().Get("preview"); token != "" {
		found, err := catalog.Previewed(r, token)
		if err == nil {
			return showPreview(r, found)
		}
		if !db.IsNotFound(err) {
			return web.Fail(err)
		}
	}

	found, err := findProduct(r)
	if err != nil {
		return web.Fail(err)
	}

	products, err := describeProducts(r, []models.Product{found})
	if err != nil {
		return web.Fail(err)
	}

	return cached(web.JSON(products[0]))
}

// showPreview answers with the product that a token is for, whatever the handle in
// the address is. It may have gone on sale since.
func showPreview(r *web.Request, found models.Product) *web.Response {
	onSale, err := models.OnSale(store.From(r).ID).WhereEq("id", found.ID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}

	products, err := describeProducts(r, []models.Product{found})
	if err != nil {
		return web.Fail(err)
	}
	products[0].Preview = !onSale

	return web.JSON(products[0]).WithHeader("Cache-Control", "private, no-store")
}

func describeProducts(ctx context.Context, products []models.Product) ([]product, error) {
	if err := catalog.Load(ctx, products); err != nil {
		return nil, err
	}

	var ids, productIDs []int64
	for _, p := range products {
		productIDs = append(productIDs, p.ID)
		for _, v := range p.Variants {
			ids = append(ids, v.ID)
		}
	}

	stock, err := inventory.Available(ctx, ids)
	if err != nil {
		return nil, err
	}

	ready, err := inventory.Ready(ctx, ids)
	if err != nil {
		return nil, err
	}

	terms, err := pricing.For(ctx, nil, ids)
	if err != nil {
		return nil, err
	}

	settings, err := store.StorefrontSettings(ctx)
	if err != nil {
		return nil, err
	}

	ratings, err := reviews.Summaries(ctx, productIDs)
	if err != nil {
		return nil, err
	}

	offers, err := plans.For(ctx, productIDs)
	if err != nil {
		return nil, err
	}

	cards, copies, err := loadCards(ctx, productIDs)
	if err != nil {
		return nil, err
	}

	contents, err := loadContents(ctx, ids)
	if err != nil {
		return nil, err
	}

	descriptions := make([]string, len(products))
	for i, p := range products {
		descriptions[i] = p.Description
	}
	pictures, err := images.FindAll(ctx, images.Shown(descriptions...))
	if err != nil {
		return nil, err
	}

	described := make([]product, len(products))
	for i, p := range products {
		described[i] = describeProduct(ctx, p, stock, ready, terms, settings)
		described[i].Description = catalog.WithoutScripts(images.ShowIn(ctx, p.Description, pictures))
		described[i].Rating = ratings[p.ID]
		described[i].Card = cards[p.ID]
		described[i].SubscriptionOnly = offers.Only(p)
		for _, o := range offers[p.ID] {
			described[i].SubscriptionPlans = append(described[i].SubscriptionPlans, plan{o.ID, o.Name, o.Interval(), o.Interval().String(), o.PercentOff})
		}
		for j, v := range described[i].Variants {
			described[i].Variants[j].Card = copies[v.ID]
			described[i].Variants[j].Bundle = append([]content{}, contents[v.ID]...)
		}
	}

	return described, nil
}

func describeProduct(ctx context.Context, p models.Product, stock, ready map[int64]int64, terms pricing.Terms, settings models.StorefrontSettings) product {
	d := product{
		ID: p.ID, Handle: p.Handle, Title: p.Title, Vendor: p.Vendor, ProductType: p.ProductType,
		Tags: p.Tags.V, Options: p.Options.V, Metafields: p.Metafields.V, SEOTitle: p.SEOTitle, SEODescription: p.SEODescription,
		UpdatedAt: p.UpdatedAt,
		Images:    []image{}, Media: []medium{}, Variants: []variant{}, SubscriptionPlans: []plan{}, Currency: store.From(ctx).Currency,
	}

	for _, i := range images.Of(p) {
		d.Images = append(d.Images, describeImage(ctx, i))
	}

	for _, i := range p.Media {
		if i.Video == nil || i.Video.Ready() {
			d.Media = append(d.Media, describeMedium(ctx, i))
		}
	}

	shown := catalog.ForShoppers(p.Variants, stock)
	if len(shown) < len(p.Variants) {
		d.Options = catalog.OptionsOf(p, shown)
	}

	for i, v := range shown {
		left, tracked := stock[v.ID]
		available := !tracked || left > 0

		// The store's own price may be above what the product was marked down from...
		price := terms.Tiers(v)[0].Price
		if v.CompareAtPrice != nil && *v.CompareAtPrice <= price {
			v.CompareAtPrice = nil
		}

		described := variant{
			ID: v.ID, Title: v.Title, SKU: v.SKU, Price: price, CompareAtPrice: v.CompareAtPrice,
			OptionValues: v.OptionValues.V, Available: available, WeightGrams: v.WeightGrams,
			OneOfAKind: v.OneOfAKind, Photos: []image{}, Availability: "in_stock",
		}
		for _, photo := range images.PhotosOf(v) {
			described.Photos = append(described.Photos, describeImage(ctx, photo))
		}

		units, made := ready[v.ID]
		described.MadeToOrder = made

		switch {
		case !available:
			described.Availability = "sold_out"
		case made && units == 0:
			described.Availability = "made_to_order"
		}

		if made && units > 0 {
			described.UnitsLeft = settings.UnitsLeft(units)
		} else if tracked && !(made && available) {
			described.UnitsLeft = settings.UnitsLeft(left)
		}
		if own := images.Showing(p, v); own != nil {
			picture := describeImage(ctx, *own)
			described.Image = &picture
		}

		d.Variants = append(d.Variants, described)

		if i == 0 || price < d.PriceMin {
			d.PriceMin = price
		}
		d.PriceMax = max(d.PriceMax, price)
		d.Available = d.Available || available
	}

	return d
}

type collection struct {
	ID             int64     `json:"id"`
	Handle         string    `json:"handle"`
	Title          string    `json:"title"`
	Description    string    `json:"description_html"`
	Image          *image    `json:"image"`
	ProductsCount  int       `json:"products_count"`
	Sort           string    `json:"sort"`
	SEOTitle       string    `json:"seo_title"`
	SEODescription string    `json:"seo_description"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func describeCollections(ctx context.Context, found []models.Collection) ([]collection, error) {
	counts, err := catalog.Counts(ctx, found, false)
	if err != nil {
		return nil, err
	}

	descriptions := make([]string, len(found))
	for i, c := range found {
		descriptions[i] = c.Description
	}
	pictures, err := images.FindAll(ctx, images.Shown(descriptions...))
	if err != nil {
		return nil, err
	}

	described := make([]collection, len(found))
	for i, c := range found {
		described[i] = collection{
			ID: c.ID, Handle: c.Handle, Title: c.Title, Description: catalog.WithoutScripts(images.ShowIn(ctx, c.Description, pictures)), ProductsCount: counts[c.ID], Sort: c.Sort,
			SEOTitle: c.SEOTitle, SEODescription: c.SEODescription, UpdatedAt: c.UpdatedAt,
		}
		if picture := c.Picture(); picture != nil {
			described[i].Image = new(describeImage(ctx, *picture))
		}
	}

	return described, nil
}

func IndexCollections(r *web.Request) *web.Response {
	found, err := model.Query[models.Collection]().With("stored_image").WhereEq("store_id", store.From(r).ID).
		OrderBy("title").OrderBy("id").Paginate(r, r.Page(100))
	if err != nil {
		return web.Fail(err)
	}

	collections, err := describeCollections(r, found.Items())
	if err != nil {
		return web.Fail(err)
	}

	return cached(web.JSON(page[collection]{collections, metaOf(found)}))
}

func ShowCollection(r *web.Request) *web.Response {
	c, err := model.Query[models.Collection]().With("stored_image").WhereEq("store_id", store.From(r).ID).FromRouteBy(r, "collection", "handle")
	if err != nil {
		return web.Fail(err)
	}

	collections, err := describeCollections(r, []models.Collection{c})
	if err != nil {
		return web.Fail(err)
	}

	return cached(web.JSON(collections[0]))
}

// cached lets a CDN absorb busy moments. Checkout always looks at live stock.
func cached(res *web.Response) *web.Response {
	if res.Status == 0 || res.Status == http.StatusOK {
		return res.WithHeader("Cache-Control", "public, max-age=10, stale-while-revalidate=60")
	}

	return res
}
