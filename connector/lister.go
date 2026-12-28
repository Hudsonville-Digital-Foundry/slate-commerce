package connector

import (
	"context"
	"math/big"
	"slices"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
)

// Lister is a client of a marketplace, such as eBay. Nothing is added to it by
// itself: staff choose what to list, and say what the marketplace wants to know
// about it. The engine keeps the price, description, images and stock of what
// is listed in step from then on, and leaves everything else in the account
// alone. Read must only pass on what List has added.
type Lister interface {
	// Categories suggests where something belongs, best first.
	Categories(ctx context.Context, text string) ([]Category, error)
	// Requirements says what has to be known to list something in a category.
	Requirements(ctx context.Context, categoryID string) (Requirements, error)
	// List puts something up for sale, or brings a listing up to date. It may run
	// again after its answer got lost, and must not list anything twice.
	List(ctx context.Context, listing Listing) (Listed, error)
	// Unlist takes a listing off sale, and returns the last counts of what was
	// in it. It may run again too.
	Unlist(ctx context.Context, key string) ([]Level, error)
}

type Category struct {
	ID string `json:"id"`
	// Name includes the categories above it.
	Name string `json:"name"`
}

type Requirements struct {
	// TitleLength is how many characters fit in a title.
	TitleLength int         `json:"title_length"`
	Conditions  []Condition `json:"conditions"`
	Specifics   []Specific  `json:"specifics"`
	// Terms are choices about the sale itself, such as how to ship.
	Terms []Specific `json:"terms"`
}

// Condition is a state that an item can be in. Some have details of their own,
// such as the grade of a trading card.
type Condition struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Details []Specific `json:"details"`
}

// Specific is something to fill in. Without Options any text will do.
type Specific struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Required bool     `json:"required"`
	Options  []Choice `json:"options"`
	// Free says that other values than the options are fine too.
	Free bool `json:"free"`
	// Several values can be given, with semicolons between them.
	Several bool `json:"several"`
	// Default is the option to start with.
	Default string `json:"default"`
}

type Choice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ListingDetails is what staff fill in. The maps are by the ID of a Specific.
type ListingDetails struct {
	Title            string            `json:"title"`
	CategoryID       string            `json:"category_id"`
	CategoryName     string            `json:"category_name"`
	Condition        string            `json:"condition"`
	ConditionDetails map[string]string `json:"condition_details"`
	ConditionNote    string            `json:"condition_note"`
	Specifics        map[string]string `json:"specifics"`
	Terms            map[string]string `json:"terms"`
}

// Listing is what to put up for sale.
type Listing struct {
	// Key stays the same for as long as the listing exists.
	Key     string
	Details ListingDetails
	// Description and Images have the same form as in Fields.
	Description string
	Images      string
	// Options are only given when several variants share the listing.
	Options  []string
	Variants []ListingVariant
}

type ListingVariant struct {
	SKU     string
	Barcode string
	Price   string
	// Quantity is how many there are. A listing that exists already keeps its
	// own count, because something may have been sold there a moment ago.
	Quantity int64
	// Weight is in grams, or 0 when it isn't known.
	Weight       int64
	OptionValues []string
	// Image is empty when the variant has none of its own.
	Image string
}

// Pictured finds the option that the variants' pictures show, such as the
// color. It is -1 when there is none.
func (l Listing) Pictured() int {
	if !slices.ContainsFunc(l.Variants, func(v ListingVariant) bool { return v.Image != "" }) {
		return -1
	}

	for i := range l.Options {
		shows := map[string]string{}

		if !slices.ContainsFunc(l.Variants, func(v ListingVariant) bool {
			before, seen := shows[v.OptionValues[i]]
			shows[v.OptionValues[i]] = v.Image

			return seen && before != v.Image
		}) {
			return i
		}
	}

	return -1
}

// MarkUp adds a percentage to an amount, for the fees of a marketplace.
func MarkUp(ours, percentage string) (string, error) {
	text := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(percentage), "%"))
	if text == "" {
		text = "0"
	}

	percent, ok := new(big.Rat).SetString(text)
	if !ok || percent.Cmp(big.NewRat(-90, 1)) < 0 || percent.Cmp(big.NewRat(1000, 1)) > 0 {
		return "", &Problem{Message: "Enter what to add to prices as a percentage, such as 10."}
	}

	factor := percent.Add(percent, big.NewRat(100, 1)).Quo(percent, big.NewRat(100, 1))

	return factor.Mul(factor, new(big.Rat).SetInt64(ParseAmount(ours))).FloatString(0), nil
}

// The settings of a marketplace that decide what it asks for a product.
const (
	MarkUpSetting  = "markup"
	EndIn99Setting = "end_in_99"
)

// AskingPrice is what a marketplace asks for something, by its settings.
func AskingPrice(ours string, account *Account) (string, error) {
	raised, err := MarkUp(ours, account.Settings[MarkUpSetting])
	if err != nil || account.Settings[EndIn99Setting] != "true" {
		return raised, err
	}

	return Amount(endIn99(ParseAmount(raised), account.Currency)), nil
}

// SamePrices reports whether two versions of a marketplace's settings lead to
// the same prices.
func SamePrices(a, b map[string]string) bool {
	return a[MarkUpSetting] == b[MarkUpSetting] && (a[EndIn99Setting] == "true") == (b[EndIn99Setting] == "true")
}

// endIn99 rounds up to the next amount that ends in .99. Currencies without
// decimals keep their amounts, and so does what is free.
func endIn99(amount int64, currency string) int64 {
	whole := int64(1)
	for range money.Decimals(currency) {
		whole *= 10
	}

	if whole == 1 || amount <= 0 {
		return amount
	}

	rounded := amount - amount%whole + whole*99/100
	if rounded < amount {
		rounded += whole
	}

	return rounded
}

type Listed struct {
	// ID and URL are where shoppers find it.
	ID  string
	URL string
	// Product is what Read would pass on. Its ID is the listing's key. Levels
	// are its counts, and the last ones of variants that are no longer in it.
	Product Product
	Levels  []Level
}

// CardLister is a Connector of a marketplace that has its own way to describe
// trading cards.
type CardLister interface {
	// DescribeCard fills in what follows from the card, for staff to check. It
	// leaves out what it can't tell, and says nothing about the title.
	DescribeCard(held CardCopy) ListingDetails
}

// CardCopy is a card in one state. What differs between the copies that share a
// listing is empty.
type CardCopy struct {
	Card card.Card
	// Condition is a code from package card, and empty for a graded copy.
	Condition  string
	Finish     string
	Grader     string
	Grade      string
	CertNumber string
}
