// Package catalog saves products and collections.
package catalog

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Product is a product as staff, an import or another system describes it.
// Saving it replaces everything about the product except its stock.
type Product struct {
	ID             int64             `json:"id"`
	Title          string            `json:"title"`
	Handle         string            `json:"handle"`
	Description    string            `json:"description"`
	Status         string            `json:"status"`
	Vendor         string            `json:"vendor"`
	ProductType    string            `json:"product_type"`
	Tags           []string          `json:"tags"`
	Options        []string          `json:"options"`
	Metafields     map[string]string `json:"metafields"`
	SEOTitle       string            `json:"seo_title"`
	SEODescription string            `json:"seo_description"`
	Images         []Image           `json:"images"`
	Variants       []Variant         `json:"variants"`
	// CollectionIDs leaves the product's collections alone when it is nil.
	CollectionIDs []int64 `json:"collection_ids"`
}

type Image struct {
	URL string `json:"url"`
	Alt string `json:"alt"`
	// Thumbnail is only for showing. Saving ignores it.
	Thumbnail string `json:"thumbnail_url"`
}

// KeepImages takes images away from variants when the product doesn't have
// them anymore.
func (p *Product) KeepImages() {
	for i, v := range p.Variants {
		if !p.hasImage(v.ImageURL) {
			p.Variants[i].ImageURL = ""
		}
	}
}

func (p *Product) hasImage(url string) bool {
	return slices.ContainsFunc(p.Images, func(i Image) bool { return i.URL == url })
}

type Variant struct {
	ID               int64    `json:"id"`
	SKU              string   `json:"sku"`
	Barcode          string   `json:"barcode"`
	Price            int64    `json:"price"`
	CompareAtPrice   *int64   `json:"compare_at_price"`
	OptionValues     []string `json:"option_values"`
	TrackInventory   bool     `json:"track_inventory"`
	RequiresShipping bool     `json:"requires_shipping"`
	Taxable          bool     `json:"taxable"`
	WeightGrams      int64    `json:"weight_grams"`
	// ImageURL is the one of the product's images that shows this variant, or empty.
	ImageURL string `json:"image_url"`
	// Downloads leaves the variant's files alone when it is nil.
	Downloads []Download `json:"downloads"`
}

const heaviest = 100_000_000

// Problem is something about a product that whoever wrote it has to correct.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

var unsafeInHandle = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// Handle turns a title into the part of a URL that names a product.
func Handle(title string) string {
	return strings.Trim(unsafeInHandle.ReplaceAllString(strings.ToLower(title), "-"), "-")
}

func check(input *Product) error {
	input.Title = strings.TrimSpace(input.Title)
	input.Handle = Handle(cmp.Or(input.Handle, input.Title))
	input.Status = cmp.Or(input.Status, models.ProductDraft)

	switch {
	case input.Title == "":
		return &Problem{"title", "Give the product a title."}
	case input.Handle == "":
		return &Problem{"handle", "Give the product a handle made of letters and numbers."}
	case !slices.Contains([]string{models.ProductDraft, models.ProductActive, models.ProductArchived}, input.Status):
		return &Problem{"status", "The status must be draft, active or archived."}
	case len(input.Options) > 3:
		return &Problem{"options", "A product can have up to three options."}
	case len(input.Variants) == 0:
		return &Problem{"variants", "Add at least one variant."}
	case len(input.Options) == 0 && len(input.Variants) > 1:
		return &Problem{"options", "Name the option that tells the variants apart."}
	}

	seen := map[string]bool{}
	for i, v := range input.Variants {
		field := "variants." + strconv.Itoa(i)

		if v.Price < 0 || v.CompareAtPrice != nil && *v.CompareAtPrice < 0 {
			return &Problem{field + ".price", "A price can't be negative."}
		}

		if len(v.OptionValues) != len(input.Options) || slices.Contains(v.OptionValues, "") {
			return &Problem{field + ".option_values", "Give every variant a value for each option."}
		}

		if v.WeightGrams < 0 || v.WeightGrams > heaviest {
			return &Problem{field + ".weight_grams", "Enter a weight between 0 and 100,000 kg."}
		}

		if v.ImageURL != "" && !input.hasImage(v.ImageURL) {
			return &Problem{field + ".image_url", "Choose one of the product's images for the variant."}
		}

		title := VariantTitle(v.OptionValues)
		if seen[title] {
			return &Problem{field + ".option_values", fmt.Sprintf("Two variants are called %q.", title)}
		}
		seen[title] = true
	}

	return nil
}

// VariantTitle names a variant by its options, such as "Small / Red".
func VariantTitle(values []string) string {
	return cmp.Or(strings.Join(values, " / "), "Default")
}

func options(input Product) []models.Option {
	options := make([]models.Option, len(input.Options))

	for i, name := range input.Options {
		options[i].Name = name

		for _, v := range input.Variants {
			if !slices.Contains(options[i].Values, v.OptionValues[i]) {
				options[i].Values = append(options[i].Values, v.OptionValues[i])
			}
		}
	}

	return options
}

// shortenAddresses lets a variant's image be found whether or not its address,
// or the image's, has the store's own in front.
func shortenAddresses(s *store.Store, input *Product) {
	input.Images = slices.Clone(input.Images)
	for i, image := range input.Images {
		input.Images[i].URL = s.Relative(image.URL)
	}

	input.Variants = slices.Clone(input.Variants)
	for i, v := range input.Variants {
		input.Variants[i].ImageURL = s.Relative(v.ImageURL)
	}
}

// Save creates a product, or replaces the one with the same ID.
func Save(ctx context.Context, input Product) (models.Product, error) {
	shortenAddresses(store.From(ctx), &input)

	if err := check(&input); err != nil {
		return models.Product{}, err
	}

	product, err := db.TransactionValue(ctx, func(ctx context.Context) (models.Product, error) {
		var product models.Product

		if input.ID != 0 {
			var err error
			if product, err = model.Query[models.Product]().LockForUpdate().Find(ctx, input.ID); err != nil {
				return product, err
			}
		}

		product.Title = input.Title
		product.Handle = input.Handle
		product.Description = input.Description
		product.Status = input.Status
		product.Vendor = input.Vendor
		product.ProductType = input.ProductType
		product.Tags = db.NewJSON(input.Tags)
		product.Options = db.NewJSON(options(input))
		product.Metafields = db.NewJSON(input.Metafields)
		product.SEOTitle = input.SEOTitle
		product.SEODescription = input.SEODescription

		topic := outbox.ProductUpdated
		if product.ID == 0 {
			topic = outbox.ProductCreated
		}

		if err := models.Save(ctx, product.ID, &product); err != nil {
			return product, err
		}

		imageIDs, err := saveImages(ctx, product.ID, input.Images)
		if err != nil {
			return product, err
		}

		if err := saveVariants(ctx, product.ID, input.Variants, imageIDs); err != nil {
			return product, err
		}

		if input.CollectionIDs != nil {
			if _, err := model.Sync(ctx, &product, "collections", input.CollectionIDs); err != nil {
				return product, err
			}
		}

		return product, outbox.Publish(ctx, topic, map[string]any{
			"product_id": product.ID, "handle": product.Handle, "status": product.Status,
		})
	})
	if db.IsUniqueViolation(err) {
		return product, &Problem{"handle", "Another product already has this handle."}
	}

	return product, err
}

// saveImages returns the ID of each image by its address.
func saveImages(ctx context.Context, productID int64, inputs []Image) (map[string]int64, error) {
	if _, err := model.Query[models.ProductImage]().WhereEq("product_id", productID).Delete(ctx); err != nil {
		return nil, err
	}

	ids := map[string]int64{}
	for i, image := range inputs {
		row := models.ProductImage{ProductID: productID, URL: image.URL, Alt: image.Alt, Position: i}

		stored, err := images.Find(ctx, image.URL)
		if err != nil {
			return nil, err
		}
		if stored != nil {
			row.URL, row.StoredImageID = images.URL(*stored), &stored.ID
		}

		if err := model.Create(ctx, &row); err != nil {
			return nil, err
		}

		if _, ok := ids[image.URL]; !ok {
			ids[image.URL] = row.ID
		}
	}

	return ids, nil
}

func saveVariants(ctx context.Context, productID int64, variants []Variant, imageIDs map[string]int64) error {
	existing, err := model.Query[models.Variant]().WhereEq("product_id", productID).Get(ctx)
	if err != nil {
		return err
	}

	kept := []int64{}

	for i, input := range variants {
		variant := models.Variant{ProductID: productID}
		title := VariantTitle(input.OptionValues)

		// A variant without an ID is the one with the same options, if there is one...
		at := slices.IndexFunc(existing, func(v models.Variant) bool {
			return v.ID == input.ID || input.ID == 0 && v.Title == title
		})
		if at >= 0 {
			variant = existing[at]
		} else if input.ID != 0 {
			return &Problem{"variants." + strconv.Itoa(i), "This variant belongs to another product."}
		}

		variant.Title = title
		variant.SKU = strings.TrimSpace(input.SKU)
		variant.Barcode = strings.TrimSpace(input.Barcode)
		variant.Price = input.Price
		variant.CompareAtPrice = input.CompareAtPrice
		variant.OptionValues = db.NewJSON(input.OptionValues)
		variant.Position = i
		variant.TrackInventory = input.TrackInventory
		variant.RequiresShipping = input.RequiresShipping
		variant.Taxable = input.Taxable
		variant.WeightGrams = input.WeightGrams

		variant.ImageID = nil
		if imageID, ok := imageIDs[input.ImageURL]; ok {
			variant.ImageID = &imageID
		}

		if err := models.Save(ctx, variant.ID, &variant); err != nil {
			return err
		}

		if input.Downloads != nil {
			if err := saveDownloads(ctx, variant.ID, input.Downloads, "variants."+strconv.Itoa(i)+".downloads"); err != nil {
				return err
			}
		}

		kept = append(kept, variant.ID)
	}

	removed := []int64{}
	for _, v := range existing {
		if !slices.Contains(kept, v.ID) {
			removed = append(removed, v.ID)
		}
	}

	return removeVariants(ctx, removed)
}

func removeVariants(ctx context.Context, ids []int64) error {
	promised, err := model.Query[models.InventoryLevel]().WhereIn("variant_id", ids).WhereGt("committed", 0).Exists(ctx)
	if err != nil {
		return err
	}

	if promised {
		return &Problem{"variants", "An order is waiting for one of the variants you removed. Fulfill or cancel it first."}
	}

	_, err = model.Query[models.Variant]().WhereIn("id", ids).Delete(ctx)

	return err
}

// Delete removes a product. Orders keep their own copy of what was sold.
func Delete(ctx context.Context, product models.Product) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		ids, err := model.Query[models.Variant]().WhereEq("product_id", product.ID).Pluck[int64](ctx, "id")
		if err != nil {
			return err
		}

		if err := removeVariants(ctx, ids); err != nil {
			return err
		}

		if err := model.Delete(ctx, &product); err != nil {
			return err
		}

		return outbox.Publish(ctx, outbox.ProductDeleted, map[string]any{
			"product_id": product.ID, "handle": product.Handle, "variant_ids": ids,
		})
	})
}

// Load fills in what a page about products shows, in the order staff chose.
func Load(ctx context.Context, products []models.Product, relations ...string) error {
	if err := model.LoadMany(ctx, products, append([]string{"images.stored_image", "variants"}, relations...)...); err != nil {
		return err
	}

	for _, p := range products {
		slices.SortFunc(p.Images, func(a, b models.ProductImage) int { return cmp.Compare(a.Position, b.Position) })
		for i := range p.Images {
			p.Images[i].Thumbnail = images.Thumbnail(ctx, p.Images[i])
		}

		slices.SortFunc(p.Variants, func(a, b models.Variant) int { return cmp.Compare(a.Position, b.Position) })
	}

	return nil
}

// Collection finds a collection by title, creating it when there is none.
func Collection(ctx context.Context, title string) (models.Collection, error) {
	collection, _, err := model.FirstOrCreate[models.Collection](ctx,
		db.Values{"handle": Handle(title)}, db.Values{"title": title, "description": ""})

	return collection, err
}

// Describe is the opposite of Save: it turns a product loaded with its
// images, variants and collections back into a description.
func Describe(p models.Product) Product {
	slices.SortFunc(p.Images, func(a, b models.ProductImage) int { return cmp.Compare(a.Position, b.Position) })
	slices.SortFunc(p.Variants, func(a, b models.Variant) int { return cmp.Compare(a.Position, b.Position) })

	d := Product{
		ID: p.ID, Title: p.Title, Handle: p.Handle, Description: p.Description, Status: p.Status, Vendor: p.Vendor,
		ProductType: p.ProductType, Tags: p.Tags.V, Metafields: p.Metafields.V, SEOTitle: p.SEOTitle,
		SEODescription: p.SEODescription, CollectionIDs: []int64{},
	}

	for _, option := range p.Options.V {
		d.Options = append(d.Options, option.Name)
	}

	for _, image := range p.Images {
		d.Images = append(d.Images, Image{image.URL, image.Alt, image.Thumbnail})
	}

	for _, v := range p.Variants {
		described := Variant{
			ID: v.ID, SKU: v.SKU, Barcode: v.Barcode, Price: v.Price, CompareAtPrice: v.CompareAtPrice,
			OptionValues: v.OptionValues.V, TrackInventory: v.TrackInventory, RequiresShipping: v.RequiresShipping, Taxable: v.Taxable,
			WeightGrams: v.WeightGrams,
		}
		if image := p.ImageOf(v); image != nil {
			described.ImageURL = image.URL
		}
		described.Downloads = describeDownloads(v.Downloads)

		d.Variants = append(d.Variants, described)
	}

	for _, collection := range p.Collections {
		d.CollectionIDs = append(d.CollectionIDs, collection.ID)
	}

	return d
}
