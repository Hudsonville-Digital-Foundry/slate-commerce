package models

import (
	"cmp"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

const (
	ProductDraft    = "draft"
	ProductActive   = "active"
	ProductArchived = "archived"

	ConditionNew         = "new"
	ConditionUsed        = "used"
	ConditionRefurbished = "refurbished"

	// ConditionOption is the option that says how good a used thing is.
	ConditionOption = "Condition"
)

// Option is a choice shoppers make, such as Size with the values S, M and L.
type Option struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

type Product struct {
	model.Model

	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Handle      string `json:"handle"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Vendor      string `json:"vendor"`
	ProductType string `json:"product_type"`
	// TaxCode is what the store's tax provider calls this kind of goods, or empty
	// for its usual one.
	TaxCode string `json:"tax_code"`
	// Condition is one of the constants above, or empty while staff leave it to
	// what the variants say.
	Condition      string                     `json:"condition"`
	Tags           db.JSON[[]string]          `json:"tags"`
	Options        db.JSON[[]Option]          `json:"options"`
	Metafields     db.JSON[map[string]string] `json:"metafields"`
	SEOTitle       string                     `json:"seo_title" db:"seo_title"`
	SEODescription string                     `json:"seo_description" db:"seo_description"`
	// SubscriptionOnly says that nobody can buy the product just once.
	SubscriptionOnly bool       `json:"subscription_only"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	DeletedAt        *time.Time `json:"-"`

	Media       []ProductMedium `json:"media,omitzero" model:"has_many"`
	Variants    []Variant       `json:"variants,omitzero" model:"has_many,scope=NotDeleted"`
	Collections []Collection    `json:"collections,omitzero" model:"belongs_to_many"`
	// Plans are the subscriptions that the product comes in.
	Plans []SubscriptionPlan `json:"-" model:"belongs_to_many,scope=NotDeleted"`
	// Stores is empty for a product that only the first store sells.
	Stores []Store `json:"-" model:"belongs_to_many"`
	// StoreIDs says the same in full. Only the admin API fills it in.
	StoreIDs []int64 `json:"store_ids,omitzero" db:"-"`
}

// SoldBy returns the IDs of the stores that sell the product, which has to be
// loaded with them.
func (p Product) SoldBy() []int64 {
	if len(p.Stores) == 0 {
		return []int64{FirstStore}
	}

	ids := make([]int64, len(p.Stores))
	for i, s := range p.Stores {
		ids[i] = s.ID
	}
	slices.Sort(ids)

	return ids
}

// ImageOf returns the image that shows a variant, if it has one of its own.
// The product has to be loaded with its images.
func (p Product) ImageOf(v Variant) *ProductMedium {
	if v.ImageID == nil {
		return nil
	}

	for i := range p.Media {
		if p.Media[i].ID == *v.ImageID {
			return &p.Media[i]
		}
	}

	return nil
}

type ProductMedium struct {
	model.Model

	ID        int64     `json:"id"`
	ProductID int64     `json:"product_id"`
	URL       string    `json:"url"`
	Alt       string    `json:"alt"`
	Position  int       `json:"position"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`

	// StoredImage is empty for an image on another website.
	StoredImageID *int64       `json:"-"`
	StoredImage   *StoredImage `json:"-" model:"belongs_to"`

	// Video is set when this is a video and not an image. StoredImage is then the
	// cover that staff chose for it, if they did.
	VideoID *int64 `json:"-"`
	Video   *Video `json:"-" model:"belongs_to"`
	// Loops says that a video plays by itself, over and over and without sound.
	Loops bool `json:"loops"`

	// catalog.Load fills in these. Thumbnail is a small version for lists.
	Thumbnail  string      `json:"thumbnail_url" db:"-"`
	CoverURL   string      `json:"cover_url" db:"-"`
	VideoState *VideoState `json:"video" db:"-"`
}

// StoredImage is an image file that Slate keeps, with smaller sizes of it.
type StoredImage struct {
	model.Model

	ID   int64
	Path string
	// Disk is where the files are: public for the server, or s3 for a bucket.
	Disk string
	// Width and Height are zero when Slate can't read the image.
	Width  int
	Height int
	Widths db.JSON[[]int]
	// Cleaned is false for an original that may still say where it was taken.
	Cleaned   bool
	CreatedAt time.Time
	UpdatedAt time.Time

	Conversion *Conversion `model:"has_one"`
}

type Variant struct {
	model.Model

	ID             int64  `json:"id"`
	ProductID      int64  `json:"product_id"`
	Title          string `json:"title"`
	SKU            string `json:"sku"`
	Barcode        string `json:"barcode"`
	Price          int64  `json:"price"`
	CompareAtPrice *int64 `json:"compare_at_price"`
	// Cost is what the store pays for one, or nil while nobody has said. It is
	// for staff who may see costs, so it is never part of an answer by itself.
	Cost           *int64            `json:"-"`
	OptionValues   db.JSON[[]string] `json:"option_values"`
	Position       int               `json:"position"`
	ImageID        *int64            `json:"image_id"`
	TrackInventory bool              `json:"track_inventory"`
	// MadeToOrder says that a variant with a count is made for the order once the
	// stock is gone, so it never sells out.
	MadeToOrder      bool  `json:"made_to_order"`
	RequiresShipping bool  `json:"requires_shipping"`
	Taxable          bool  `json:"taxable"`
	WeightGrams      int64 `json:"weight_grams"`
	// OneOfAKind says that there is no other like it, such as a graded card. It
	// leaves the shop when it sells, and comes back when it is returned.
	OneOfAKind bool       `json:"one_of_a_kind"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	DeletedAt  *time.Time `json:"-"`

	Product   *Product         `json:"product,omitzero" model:"belongs_to"`
	Levels    []InventoryLevel `json:"levels,omitzero" model:"has_many,scope=NotDeleted"`
	Downloads []Download       `json:"downloads,omitzero" model:"has_many"`
	// Contents is what is in the variant when it is a bundle.
	Contents []BundleItem `json:"bundle,omitzero" model:"has_many,foreign_key=bundle_id"`
	// Photos show this very copy, unlike the product's images.
	Photos []VariantPhoto `json:"photos,omitzero" model:"has_many"`
}

// VariantPhoto is a photo of a variant that is one of a kind.
type VariantPhoto struct {
	model.Model

	ID            int64     `json:"-"`
	VariantID     int64     `json:"-"`
	StoredImageID int64     `json:"-"`
	Alt           string    `json:"alt"`
	Position      int       `json:"-"`
	CreatedAt     time.Time `json:"-"`
	UpdatedAt     time.Time `json:"-"`

	StoredImage *StoredImage `json:"-" model:"belongs_to"`

	// catalog.Load fills in these.
	URL       string `json:"url" db:"-"`
	Thumbnail string `json:"thumbnail_url" db:"-"`
}

// BundleItem says how many of a variant are in one bundle, which is a variant
// too. A bundle has no stock of its own: selling one takes what is in it.
type BundleItem struct {
	model.Model

	ID        int64     `json:"-"`
	BundleID  int64     `json:"-"`
	VariantID int64     `json:"variant_id"`
	Quantity  int64     `json:"quantity"`
	Position  int       `json:"-"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`

	Variant *Variant `json:"-" model:"belongs_to"`
}

// SortContents puts what is in a bundle in the order that staff chose.
func SortContents(contents []BundleItem) {
	slices.SortFunc(contents, func(a, b BundleItem) int { return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID)) })
}

func (ProductMedium) TableName() string { return "product_media" }
