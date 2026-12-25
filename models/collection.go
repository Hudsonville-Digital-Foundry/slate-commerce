package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Collection is a group of products that shoppers can look at together. It has
// the products that staff picked, and those that its rules find.
type Collection struct {
	model.Model

	ID          int64  `json:"id"`
	StoreID     int64  `json:"store_id" db:",default"`
	Title       string `json:"title"`
	Handle      string `json:"handle"`
	Description string `json:"description"`
	// Rules find products again each time someone looks, so they are never behind.
	Rules db.JSON[[]CollectionRule] `json:"rules" db:",default"`
	// AnyRule says that one rule is enough. Otherwise all of them have to hold.
	AnyRule  bool   `json:"any_rule"`
	Sort     string `json:"sort" db:",default"`
	ImageURL string `json:"image_url"`
	ImageAlt string `json:"image_alt"`
	// StoredImage is empty for an image on another website.
	StoredImageID  *int64       `json:"-"`
	StoredImage    *StoredImage `json:"-" model:"belongs_to"`
	SEOTitle       string       `json:"seo_title" db:"seo_title"`
	SEODescription string       `json:"seo_description" db:"seo_description"`
	CreatedAt      time.Time    `json:"created_at"`
	UpdatedAt      time.Time    `json:"updated_at"`

	Products []Product `json:"products,omitzero" model:"belongs_to_many,scope=NotDeleted"`
}

// Picture is the collection's image, which has to be loaded with it, or nil.
func (c Collection) Picture() *ProductMedium {
	if c.ImageURL == "" {
		return nil
	}

	return &ProductMedium{URL: c.ImageURL, Alt: c.ImageAlt, StoredImageID: c.StoredImageID, StoredImage: c.StoredImage}
}

// The orders that products can be in.
const (
	SortNewest    = "newest"
	SortOldest    = "oldest"
	SortTitle     = "title"
	SortTitleDown = "-title"
	SortPrice     = "price"
	SortPriceDown = "-price"
)

var Sorts = []string{SortNewest, SortOldest, SortTitle, SortTitleDown, SortPrice, SortPriceDown}

// CollectionRule is something that has to be true of a product. With several
// values, one of them is enough to be, contain, start or end with. The opposites
// have to hold for all of them. Prices are in the currency's smallest unit, and
// weights in grams.
type CollectionRule struct {
	Field    string   `json:"field"`
	Operator string   `json:"operator"`
	Values   []string `json:"values"`
}

// What a rule can look at. Those of a variant are true of a product when one of
// its variants fits.
const (
	RuleTag            = "tag"
	RuleTitle          = "title"
	RuleProductType    = "product_type"
	RuleVendor         = "vendor"
	RuleVariantTitle   = "variant_title"
	RulePrice          = "price"
	RuleCompareAtPrice = "compare_at_price"
	RuleWeight         = "weight"
	RuleStock          = "stock"
)

const (
	RuleIs          = "is"
	RuleIsNot       = "is_not"
	RuleContains    = "contains"
	RuleContainsNot = "contains_not"
	RuleStartsWith  = "starts_with"
	RuleEndsWith    = "ends_with"
	RuleMoreThan    = "more_than"
	RuleLessThan    = "less_than"
	// RuleIsSet and RuleIsNotSet say whether something is marked down.
	RuleIsSet    = "is_set"
	RuleIsNotSet = "is_not_set"
)
