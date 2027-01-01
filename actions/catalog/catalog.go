// Package catalog saves products and collections.
package catalog

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/videos"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Product is a product as staff, an import or another system describes it.
// Saving it replaces everything about the product except its stock.
type Product struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Handle      string `json:"handle"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Vendor      string `json:"vendor"`
	ProductType string `json:"product_type"`
	// TaxCode is one of the tax provider's codes, or empty for its usual one. Nil
	// leaves the product's code alone.
	TaxCode *string `json:"tax_code"`
	// Condition is new, used, or refurbished, for other places that list the
	// product. Empty works it out from the option called Condition. Nil leaves it
	// alone.
	Condition      *string           `json:"condition"`
	Tags           []string          `json:"tags"`
	Options        []string          `json:"options"`
	Metafields     map[string]string `json:"metafields"`
	SEOTitle       string            `json:"seo_title"`
	SEODescription string            `json:"seo_description"`
	Media          []Medium          `json:"media"`
	Variants       []Variant         `json:"variants"`
	// CollectionIDs leaves the product's collections alone when it is nil.
	CollectionIDs []int64 `json:"collection_ids"`
	// StoreIDs are the stores that sell the product. Nil leaves them alone, and
	// puts a new product in the store that the work is for.
	StoreIDs []int64 `json:"store_ids"`
	// PlanIDs are the ways to subscribe to the product. Nil leaves them and
	// SubscriptionOnly alone.
	PlanIDs []int64 `json:"plan_ids"`
	// SubscriptionOnly keeps shoppers from buying it just once.
	SubscriptionOnly bool `json:"subscription_only"`
}

// Medium is a picture or a video. The address says which: a file such as
// tour.mp4, or a page on YouTube or Vimeo, is a video.
type Medium struct {
	URL string `json:"url"`
	Alt string `json:"alt"`
	// Loops makes a video play by itself, over and over and without sound.
	Loops bool `json:"loops"`
	// CoverURL is an image to show until a video plays. Without one, Slate takes
	// a picture from the video.
	CoverURL string `json:"cover_url"`
	// Thumbnail and Video are only for showing. Saving ignores them.
	Thumbnail string             `json:"thumbnail_url"`
	Video     *models.VideoState `json:"video"`
}

func (i Medium) isVideo() bool { return videos.Is(i.URL) }

// Pictures are the product's images without its videos.
func (p *Product) Pictures() []Medium {
	return slices.DeleteFunc(slices.Clone(p.Media), Medium.isVideo)
}

// Videos are the videos among the product's images.
func (p *Product) Videos() []Medium {
	return slices.DeleteFunc(slices.Clone(p.Media), func(i Medium) bool { return !i.isVideo() })
}

// SetPictures replaces the images and keeps the videos. Variants lose images
// that the product doesn't have anymore.
func (p *Product) SetPictures(pictures []Medium) {
	p.Media = mix(p.Media, pictures, func(i Medium) bool { return !i.isVideo() })
	p.KeepImages()
}

// SetVideos replaces the videos and keeps the images.
func (p *Product) SetVideos(videos []Medium) { p.Media = mix(p.Media, videos, Medium.isVideo) }

// mix puts the new images where the old ones of their kind were, and the ones
// that are left at the end.
func mix(old, replacements []Medium, replaced func(Medium) bool) []Medium {
	mixed := []Medium{}

	for _, image := range old {
		if !replaced(image) {
			mixed = append(mixed, image)
		} else if len(replacements) > 0 {
			mixed, replacements = append(mixed, replacements[0]), replacements[1:]
		}
	}

	return append(mixed, replacements...)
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
	return slices.ContainsFunc(p.Media, func(i Medium) bool { return i.URL == url && !i.isVideo() })
}

type Variant struct {
	ID             int64    `json:"id"`
	SKU            string   `json:"sku"`
	Barcode        string   `json:"barcode"`
	Price          int64    `json:"price"`
	CompareAtPrice *int64   `json:"compare_at_price"`
	Cost           Cost     `json:"cost,omitzero"`
	OptionValues   []string `json:"option_values"`
	TrackInventory bool     `json:"track_inventory"`
	// MadeToOrder is for a variant with a count that is made once the stock is
	// gone. Nil leaves it the way it is.
	MadeToOrder      *bool `json:"made_to_order"`
	RequiresShipping bool  `json:"requires_shipping"`
	Taxable          bool  `json:"taxable"`
	WeightGrams      int64 `json:"weight_grams"`
	// OneOfAKind leaves it the way it is when it is nil.
	OneOfAKind *bool `json:"one_of_a_kind"`
	// Photos show this very copy. Nil leaves them alone.
	Photos []Photo `json:"photos"`
	// ImageURL is the one of the product's images that shows this variant, or empty.
	ImageURL string `json:"image_url"`
	// Downloads leaves the variant's files alone when it is nil.
	Downloads []Download `json:"downloads"`
	// Bundle is what one of this variant is made of. Slate then works out the
	// stock, the weight and whether it ships. Nil leaves it alone, and an empty
	// list makes it a usual variant.
	Bundle []BundleItem `json:"bundle"`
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
	case input.Condition != nil && !slices.Contains([]string{"", models.ConditionNew, models.ConditionUsed, models.ConditionRefurbished}, *input.Condition):
		return &Problem{"condition", "The condition must be new, used, or refurbished, or empty."}
	case len(input.Options) > 3:
		return &Problem{"options", "A product can have up to three options."}
	case len(input.Variants) == 0:
		return &Problem{"variants", "Add at least one variant."}
	case input.StoreIDs != nil && len(input.StoreIDs) == 0:
		return &Problem{"store_ids", "Choose at least one store. To hide a product everywhere, make it a draft."}
	case len(input.Options) == 0 && len(input.Variants) > 1:
		return &Problem{"options", "Name the option that tells the variants apart."}
	}

	seen := map[string]bool{}
	for i, v := range input.Variants {
		field := "variants." + strconv.Itoa(i)

		if v.Price < 0 || v.CompareAtPrice != nil && *v.CompareAtPrice < 0 {
			return &Problem{field + ".price", "A price can't be negative."}
		}

		if v.Cost.Amount != nil && *v.Cost.Amount < 0 {
			return &Problem{field + ".cost", "A cost can't be negative."}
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
func shortenAddresses(ctx context.Context, input *Product) {
	input.Description = images.ShortIn(ctx, input.Description)

	input.Media = slices.Clone(input.Media)
	for i, image := range input.Media {
		input.Media[i].URL, input.Media[i].CoverURL = store.Relative(ctx, image.URL), store.Relative(ctx, image.CoverURL)
	}

	input.Variants = slices.Clone(input.Variants)
	for i, v := range input.Variants {
		input.Variants[i].ImageURL = store.Relative(ctx, v.ImageURL)
	}
}

// Save creates a product, or replaces the one with the same ID.
func Save(ctx context.Context, input Product) (models.Product, error) {
	shortenAddresses(ctx, &input)

	if err := check(&input); err != nil {
		return models.Product{}, err
	}

	product, err := db.TransactionValue(ctx, func(ctx context.Context) (models.Product, error) {
		var product models.Product

		if err := lockBundles(ctx, input); err != nil {
			return product, err
		}

		if input.ID != 0 {
			var err error
			if product, err = models.Kept[models.Product]().LockForUpdate().Find(ctx, input.ID); err != nil {
				return product, err
			}
		}

		product.Title = input.Title
		product.Handle = input.Handle
		product.Description = input.Description
		product.Status = input.Status
		product.Vendor = input.Vendor
		product.ProductType = input.ProductType
		if input.TaxCode != nil {
			product.TaxCode = strings.TrimSpace(*input.TaxCode)
		}
		if input.Condition != nil {
			product.Condition = *input.Condition
		}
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

		imageIDs, err := saveImages(ctx, product.ID, input.Media)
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

		if input.ID == 0 && input.StoreIDs == nil {
			input.StoreIDs = []int64{store.From(ctx).ID}
		}
		if input.StoreIDs != nil {
			if err := saveStores(ctx, &product, input.StoreIDs); err != nil {
				return product, err
			}
		}

		if input.PlanIDs != nil {
			if err := savePlans(ctx, &product, input); err != nil {
				return product, err
			}
		}

		return product, outbox.Publish(ctx, topic, about(product))
	})
	if db.IsUniqueViolation(err) {
		return product, &Problem{"handle", "Another product already has this handle."}
	}

	return product, err
}

// about is what the events about a product say.
func about(product models.Product) map[string]any {
	return map[string]any{"product_id": product.ID, "handle": product.Handle, "status": product.Status}
}

func saveStores(ctx context.Context, product *models.Product, ids []int64) error {
	known, err := model.Query[models.Store]().WhereIn("id", ids).Pluck[int64](ctx, "id")
	if err != nil {
		return err
	}

	if slices.ContainsFunc(ids, func(id int64) bool { return !slices.Contains(known, id) }) {
		return &Problem{"store_ids", "There is no such store."}
	}

	if slices.Equal(known, []int64{models.FirstStore}) {
		known = nil
	}

	_, err = model.Sync(ctx, product, "stores", known)

	return err
}

// saveImages returns the ID of each image by its address.
func saveImages(ctx context.Context, productID int64, inputs []Medium) (map[string]int64, error) {
	if err := markVideos(ctx, productID); err != nil {
		return nil, err
	}

	if _, err := model.Query[models.ProductMedium]().WhereEq("product_id", productID).Delete(ctx); err != nil {
		return nil, err
	}

	ids := map[string]int64{}
	for i, image := range inputs {
		row := models.ProductMedium{ProductID: productID, URL: image.URL, Alt: image.Alt, Position: i}

		if image.isVideo() {
			if err := saveVideo(ctx, &row, image, "media."+strconv.Itoa(i)); err != nil {
				return nil, err
			}

			continue
		}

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

func saveVideo(ctx context.Context, row *models.ProductMedium, input Medium, field string) error {
	video, err := videos.Find(ctx, input.URL)
	if refused, ok := errors.AsType[*videos.Problem](err); ok {
		return &Problem{field, refused.Message}
	}
	if err != nil {
		return err
	}

	row.URL, row.VideoID, row.Loops = videos.URL(*video), &video.ID, input.Loops && video.Provider == ""

	if input.CoverURL != "" {
		cover, err := images.Find(ctx, input.CoverURL)
		if err != nil {
			return err
		}
		if cover == nil {
			return &Problem{field, "Upload the cover of the video again. Slate doesn't have it."}
		}
		row.StoredImageID = &cover.ID
	}

	return model.Create(ctx, row)
}

// markVideos notes that a product had its videos until now.
func markVideos(ctx context.Context, productID int64) error {
	_, err := db.Exec(ctx, "update videos set used_at = ? where id in (select video_id from product_media where product_id = ?)",
		date.Now(ctx), productID)

	return err
}

func saveVariants(ctx context.Context, productID int64, variants []Variant, imageIDs map[string]int64) error {
	existing, err := models.Kept[models.Variant]().WhereEq("product_id", productID).Get(ctx)
	if err != nil {
		return err
	}

	saved, kept, recounted := make([]models.Variant, len(variants)), []int64{}, []int64{}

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
		if input.Cost.Set {
			variant.Cost = input.Cost.Amount
		}
		variant.OptionValues = db.NewJSON(input.OptionValues)
		variant.Position = i
		tracked, made := variant.TrackInventory, variant.MadeToOrder
		variant.TrackInventory = input.TrackInventory
		if input.MadeToOrder != nil {
			variant.MadeToOrder = *input.MadeToOrder
		}
		variant.RequiresShipping = input.RequiresShipping
		variant.Taxable = input.Taxable
		variant.WeightGrams = input.WeightGrams
		if input.OneOfAKind != nil {
			variant.OneOfAKind = *input.OneOfAKind
		}
		variant.MadeToOrder = variant.MadeToOrder && variant.TrackInventory && !variant.OneOfAKind
		if tracked != variant.TrackInventory || made != variant.MadeToOrder {
			recounted = append(recounted, variant.ID)
		}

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

		if input.Photos != nil {
			if err := savePhotos(ctx, variant.ID, input.Photos, "variants."+strconv.Itoa(i)+".photos"); err != nil {
				return err
			}
		}

		saved[i], kept = variant, append(kept, variant.ID)
	}

	// Bundles that are used up in another way have to be counted again...
	if _, err := db.Exec(ctx, `
		update bundle_items set updated_at = now() where bundle_id in (select bundle_id from bundle_items where variant_id = any(?))`, recounted); err != nil {
		return err
	}

	removed := []int64{}
	for _, v := range existing {
		if !slices.Contains(kept, v.ID) {
			removed = append(removed, v.ID)
		}
	}

	// A variant can have others of the same product in it, such as a pack of six,
	// so all of them have to be there first...
	for i, input := range variants {
		if input.Bundle != nil {
			if err := saveContents(ctx, saved[i], input.Bundle, "variants."+strconv.Itoa(i)+".bundle"); err != nil {
				return err
			}
		}
	}

	if err := removeVariants(ctx, removed); err != nil {
		return err
	}

	return settleBundles(ctx, productID, kept)
}

func removeVariants(ctx context.Context, ids []int64) error {
	promised, err := model.Query[models.InventoryLevel]().WhereIn("variant_id", ids).WhereGt("committed", 0).Exists(ctx)
	if err != nil {
		return err
	}

	if promised {
		return &Problem{"variants", "An order or a lot has one of the variants you removed. Fulfill or cancel the order first, or take it out of the lot."}
	}

	if _, err := model.Query[models.BundleItem]().WhereIn("bundle_id", ids).Delete(ctx); err != nil {
		return err
	}

	if name, err := partOf(ctx, ids); err != nil || name != "" {
		if err == nil {
			err = &Problem{"variants", "The bundle " + name + " has this in it. Take it out of the bundle first."}
		}

		return err
	}

	if _, err := model.Query[models.CartItem]().WhereIn("variant_id", ids).Delete(ctx); err != nil {
		return err
	}

	if _, err := model.Query[models.Download]().WhereIn("variant_id", ids).Update(ctx, db.Values{"variant_id": nil}); err != nil {
		return err
	}

	return models.Delete[models.Variant](ctx, ids...)
}

// Delete takes a product out of the store. Only what refers to it, such as
// orders and the history of its stock, still shows it.
func Delete(ctx context.Context, product models.Product) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := lockBundles(ctx, Product{ID: product.ID}); err != nil {
			return err
		}

		ids, err := models.Kept[models.Variant]().WhereEq("product_id", product.ID).Pluck[int64](ctx, "id")
		if err != nil {
			return err
		}

		if err := removeVariants(ctx, ids); err != nil {
			return err
		}

		// Nobody can see its media anymore, so those files can go...
		if err := markVideos(ctx, product.ID); err != nil {
			return err
		}

		if _, err := model.Query[models.ProductMedium]().WhereEq("product_id", product.ID).Delete(ctx); err != nil {
			return err
		}

		if err := models.Delete[models.Product](ctx, product.ID); err != nil {
			return err
		}

		return outbox.Publish(ctx, outbox.ProductDeleted, map[string]any{
			"product_id": product.ID, "handle": product.Handle, "variant_ids": ids,
		})
	})
}

// Load fills in what a page about products shows, in the order staff chose.
func Load(ctx context.Context, products []models.Product, relations ...string) error {
	if err := model.LoadMany(ctx, products, append([]string{"media.stored_image", "media.video.poster", "media.video.conversion", "variants.photos.stored_image"}, relations...)...); err != nil {
		return err
	}

	for _, p := range products {
		slices.SortFunc(p.Media, func(a, b models.ProductMedium) int { return cmp.Compare(a.Position, b.Position) })
		for i := range p.Media {
			show(ctx, &p.Media[i])
		}

		slices.SortFunc(p.Variants, func(a, b models.Variant) int { return cmp.Compare(a.Position, b.Position) })
		for i := range p.Variants {
			showPhotos(ctx, p.Variants[i].Photos)
		}
	}

	return nil
}

func show(ctx context.Context, image *models.ProductMedium) {
	if image.Video == nil {
		image.Thumbnail = images.Thumbnail(ctx, *image)

		return
	}

	image.VideoState = videos.Describe(*image.Video)
	image.CoverURL = coverURL(*image)

	if cover := images.Cover(*image); cover != nil {
		image.Thumbnail = images.Thumbnail(ctx, *cover)
	}
}

// coverURL names the cover that staff chose for a video.
func coverURL(image models.ProductMedium) string {
	if image.VideoID == nil || image.StoredImage == nil {
		return ""
	}

	return images.URL(*image.StoredImage)
}

// DescribeVideo is what the product form shows and saves for a video. It has
// to be loaded with its poster and conversion.
func DescribeVideo(ctx context.Context, video models.Video) Medium {
	image := models.ProductMedium{URL: videos.URL(video), VideoID: &video.ID, Video: &video}
	show(ctx, &image)

	return describeImage(image)
}

func describeImage(image models.ProductMedium) Medium {
	return Medium{
		URL: image.URL, Alt: image.Alt, Loops: image.Loops, CoverURL: coverURL(image), Thumbnail: image.Thumbnail, Video: image.VideoState,
	}
}

func savePlans(ctx context.Context, product *models.Product, input Product) error {
	if input.SubscriptionOnly && len(input.PlanIDs) == 0 {
		return &Problem{"plan_ids", "Choose at least one plan, or let shoppers buy it once too."}
	}

	known, err := model.Query[models.SubscriptionPlan]().WhereNull("deleted_at").WhereIn("id", input.PlanIDs).Pluck[int64](ctx, "id")
	if err != nil {
		return err
	}

	if _, err := model.Sync(ctx, product, "plans", known); err != nil {
		return err
	}

	return model.Update(ctx, product, db.Values{"subscription_only": input.SubscriptionOnly})
}

// Describe is the opposite of Save: it turns a product loaded with its
// media.stored_image, variants and collections back into a description.
func Describe(p models.Product) Product {
	slices.SortFunc(p.Media, func(a, b models.ProductMedium) int { return cmp.Compare(a.Position, b.Position) })
	slices.SortFunc(p.Variants, func(a, b models.Variant) int { return cmp.Compare(a.Position, b.Position) })

	d := Product{
		ID: p.ID, Title: p.Title, Handle: p.Handle, Description: p.Description, Status: p.Status, Vendor: p.Vendor,
		ProductType: p.ProductType, TaxCode: &p.TaxCode, Condition: &p.Condition, Tags: p.Tags.V, Metafields: p.Metafields.V, SEOTitle: p.SEOTitle,
		SEODescription: p.SEODescription, CollectionIDs: []int64{}, SubscriptionOnly: p.SubscriptionOnly,
	}

	for _, option := range p.Options.V {
		d.Options = append(d.Options, option.Name)
	}

	for _, image := range p.Media {
		d.Media = append(d.Media, describeImage(image))
	}

	for _, v := range p.Variants {
		described := Variant{
			ID: v.ID, SKU: v.SKU, Barcode: v.Barcode, Price: v.Price, CompareAtPrice: v.CompareAtPrice, Cost: Cost{true, v.Cost},
			OptionValues: v.OptionValues.V, TrackInventory: v.TrackInventory, RequiresShipping: v.RequiresShipping, Taxable: v.Taxable,
			WeightGrams: v.WeightGrams, OneOfAKind: &v.OneOfAKind, MadeToOrder: &v.MadeToOrder, Photos: describePhotos(v.Photos),
		}
		if image := p.ImageOf(v); image != nil {
			described.ImageURL = image.URL
		}
		described.Downloads, described.Bundle = describeDownloads(v.Downloads), describeContents(v.Contents)

		d.Variants = append(d.Variants, described)
	}

	for _, collection := range p.Collections {
		d.CollectionIDs = append(d.CollectionIDs, collection.ID)
	}

	return d
}
