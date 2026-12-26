// Package connector is the contract between Slate's sync engine and the
// systems it keeps in step, such as Shopify or a point of sale. A connector
// only reads and writes. The engine decides what goes where.
package connector

import (
	"context"
	"errors"
	"math/big"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/money"
)

// Connector opens connections to one kind of system.
type Connector interface {
	Traits() Traits
	Open(account *Account) Client
}

// Traits say what a system can do, so that the engine and the admin don't
// offer what it can't.
type Traits struct {
	// Reads and Writes list the fields that the system has, including Stock.
	Reads  []Field `json:"reads"`
	Writes []Field `json:"writes"`
	// Creates says whether products can be added.
	Creates bool `json:"creates"`
	// Lists says that this is a marketplace, where only what staff choose is for
	// sale. Its client is a Lister.
	Lists bool `json:"lists"`
	// Conditions says that a marketplace wants to know what state an item is in.
	Conditions bool `json:"-"`
	// TitleLength is how many characters fit in a title on a marketplace.
	TitleLength int `json:"-"`
	// Single connectors can only be connected once.
	Single bool `json:"single"`
	// Every is how often to look for changes.
	Every time.Duration `json:"-"`
	// Orders says whether orders can be copied into Slate.
	Orders bool `json:"orders"`
	// Batch is how many counts to send at once. Slow systems need a small one,
	// so that sending doesn't keep them from being read.
	Batch int `json:"-"`
}

func (t Traits) CanRead(f Field) bool  { return slices.Contains(t.Reads, f) }
func (t Traits) CanWrite(f Field) bool { return slices.Contains(t.Writes, f) }

// Client talks to one account. The engine never uses a client from two places
// at once.
type Client interface {
	// Check finds out whether the settings work.
	Check(ctx context.Context) (Profile, error)
	Locations(ctx context.Context) ([]Location, error)
	// Read passes on everything that changed since a moment, or everything
	// there is when since is zero. Passing on more than that does no harm.
	Read(ctx context.Context, since time.Time, yield func(Batch) error) error
	// Save writes the given fields and nothing else, and returns the product
	// as the system has it afterwards. A field that can't be known yet, such
	// as the address of an image that is still being copied, is left out.
	Save(ctx context.Context, change ProductChange) (Product, error)
	// SetStock writes counts and answers for each change, in the same order. An
	// error means that nobody knows which counts were written.
	SetStock(ctx context.Context, changes []StockChange) ([]StockResult, error)
}

// Resumer is a client that can go on with a read of everything after it was
// interrupted.
type Resumer interface {
	// ReadFrom passes on everything that comes after a bookmark, or everything
	// there is when the bookmark is empty. Nothing may be skipped, even if
	// products were added or removed since the bookmark was made. Slate may use
	// Read and SetStock inside yield, so ask for the next batch only after it.
	ReadFrom(ctx context.Context, bookmark string, yield func(Batch) error) error
}

// Authorizer is a client whose owner has to sign in to the other system.
type Authorizer interface {
	AuthorizeURL(redirect, state string) string
	// Authorize trades the code that the other system sent back for tokens.
	Authorize(ctx context.Context, code, redirect string) error
}

// Publisher is a client of a system that shows products in several sales
// channels, and where each product has to be put in them.
type Publisher interface {
	Channels(ctx context.Context) ([]Channel, error)
}

type Channel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// SignInVerifier is the name of a secret that the engine makes up for each
// sign-in. Systems that use PKCE get its hash first, and the secret itself
// together with the code. It is gone after the sign-in.
const SignInVerifier = "sign_in_verifier"

// Notifier is a client that can be told about changes, instead of only
// looking for them.
type Notifier interface {
	// Subscribe asks for notifications at an address. It runs more than once.
	Subscribe(ctx context.Context, address string) error
	// Genuine reports whether a notification came from the other system.
	Genuine(header http.Header, body []byte) bool
}

// OrderReader is a client whose orders can be copied into Slate.
type OrderReader interface {
	// ReadOrders passes on the orders that changed since a moment, or all of
	// them when since is zero. The ones that changed first come first, so that
	// the engine can stop halfway and go on from there later.
	ReadOrders(ctx context.Context, since time.Time, yield func([]Order) error) error
}

// Order is a sale in another system. Amounts are in the smallest unit of the
// order's own currency. Those of a return are negative.
type Order struct {
	ID string
	// Number is what the other system calls the order, such as #1001.
	Number string
	// URL is where staff can open the order in the other system.
	URL string
	// Place says where in the other system it was sold, such as a shop.
	Place string
	// Attempt says that this never became an order, such as when a payment
	// failed. It only matters if the order was copied before.
	Attempt bool

	Updated  time.Time
	Placed   time.Time
	Paid     bool
	PaidAt   *time.Time
	Canceled *time.Time

	Currency string
	Discount int64
	Shipping int64
	Tax      int64
	Total    int64
	Refunded int64

	// Buyer is what the other system calls the buyer. It is left out when empty,
	// so that orders which were copied before it existed count as unchanged.
	Buyer   string `json:",omitempty"`
	Email   string
	Address Address
	// Billing is empty when it is the same, or when the system doesn't say.
	Billing        Address
	ShippingMethod string
	Discounts      []Discount
	Note           string
	Items          []OrderItem

	// ImportedAs is the ID that an importer gives this order, and Created the
	// time that it takes for the order's.
	ImportedAs string
	Created    time.Time
}

type Address struct {
	FirstName, LastName, Company, Address1, Address2, City, Region, PostalCode, Country, Phone string
}

// Discount is something that took money off an order. Give it a code, a title,
// or both.
type Discount struct {
	Code, Title string
	// Amount is 0 when the system doesn't say what this one took off.
	Amount int64
}

type OrderItem struct {
	// ID is what the other system calls the line. Without one, lines are told
	// apart by their position.
	ID string
	// VariantID is empty for something that isn't a product.
	VariantID    string
	Title        string
	VariantTitle string
	SKU          string
	// Price is for one unit. Discount, Tax and Total are for all of them.
	Price     int64
	Quantity  int64
	Discount  int64
	Tax       int64
	Total     int64
	Shippable bool
	// Fulfilled and Removed are the units that were handed over, and those that
	// were taken off the order before that.
	Fulfilled int64
	Removed   int64
}

// CollectionReader is a client whose collections can be copied into Slate.
type CollectionReader interface {
	ReadCollections(ctx context.Context, yield func(Collection) error) error
}

// Collection is a group of products in another system, in Slate's words.
type Collection struct {
	Handle, Title, Description string
	SEOTitle, SEODescription   string
	ImageURL, ImageAlt         string
	// Sort is empty when Slate has no such order.
	Sort string
	// Rules find the products, and AnyRule says that one of them is enough.
	// Refused says why Slate can't have the rules. They are empty then.
	Rules   []CollectionRule
	AnyRule bool
	Refused string
	// Picks are the products that someone put in the collection by hand.
	Picks []Pick
}

// CollectionRule has the fields, operators, and values of models.CollectionRule.
type CollectionRule struct {
	Field, Operator string
	Values          []string
}

// Pick names a product by its ID in the other system, its handle, or both.
type Pick struct{ ID, Handle string }

// Problem is something that a person has to correct. The engine lists it and
// goes on with the next product.
type Problem struct {
	Message string
}

func (p *Problem) Error() string { return p.Message }

// ErrSignIn means that the owner has to sign in to the other system again.
var ErrSignIn = errors.New("sign in again to reconnect")

type Profile struct {
	// ID tells accounts apart. It stays the same when an account is renamed.
	ID   string
	Name string
	// Currency is empty when the system doesn't say.
	Currency string
}

type Location struct {
	ID   string
	Name string
}

// Field is a part of a product that can have its own source of truth.
type Field string

const (
	Title       Field = "title"
	Description Field = "description"
	Vendor      Field = "vendor"
	ProductType Field = "product_type"
	Tags        Field = "tags"
	Images      Field = "images"
	Videos      Field = "videos"
	Status      Field = "status"

	SKU            Field = "sku"
	Barcode        Field = "barcode"
	Price          Field = "price"
	CompareAtPrice Field = "compare_at_price"
	Cost           Field = "cost"

	Stock Field = "stock"
)

// ProductFields and VariantFields list the fields that Fields can hold. Stock
// travels separately, because it is counted and not described.
var (
	ProductFields = []Field{Title, Description, Vendor, ProductType, Tags, Images, Videos, Status}
	VariantFields = []Field{SKU, Barcode, Price, CompareAtPrice, Cost}
)

// The values of Status.
const (
	Active   = "active"
	Draft    = "draft"
	Archived = "archived"
)

// Fields holds values as text, so that any two can be compared. Prices are in
// the currency's smallest unit. Tags, images and videos are lists, see List. A field
// that is missing isn't known. One that is empty is known to be empty.
type Fields map[Field]string

// List joins values that contain no line breaks, such as tags or addresses.
func List(values []string) string { return strings.Join(values, "\n") }

// TagList is List for tags, which have no order.
func TagList(tags []string) string {
	cleaned := make([]string, 0, len(tags))
	for _, tag := range tags {
		if tag = strings.Join(strings.Fields(tag), " "); tag != "" {
			cleaned = append(cleaned, tag)
		}
	}

	slices.Sort(cleaned)

	return List(slices.Compact(cleaned))
}

// Split is the opposite of List.
func Split(list string) []string {
	if list == "" {
		return []string{}
	}

	return strings.Split(list, "\n")
}

// Money reads a decimal amount, such as "12.50". Systems that calculate costs
// keep more decimals than a currency has, so it rounds.
func Money(text, currency string) string {
	amount, ok := new(big.Rat).SetString(text)
	if !ok {
		return ""
	}

	value, err := money.Parse(amount.FloatString(money.Decimals(currency)), currency)
	if err != nil {
		return ""
	}

	return Amount(value)
}

// Decimal is the opposite of Money.
func Decimal(amount, currency string) string { return money.Decimal(ParseAmount(amount), currency) }

// Wait pauses unless the work is canceled first.
func Wait(ctx context.Context, pause time.Duration) error {
	timer := time.NewTimer(pause)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func Amount(amount int64) string { return strconv.FormatInt(amount, 10) }

// ParseAmount reads what Amount wrote. Anything else is zero.
func ParseAmount(text string) int64 {
	amount, _ := strconv.ParseInt(text, 10, 64)

	return amount
}

type Product struct {
	// ID never changes and is never used for another product.
	ID     string
	Fields Fields
	// Options name what tells the variants apart, such as Size and Color.
	Options  []string
	Variants []Variant
	// Partial says that the product may have variants that aren't listed.
	Partial bool
	// Ended says that a marketplace doesn't offer this anymore, and that Read
	// passes it on for the last time.
	Ended bool
	// Shortcoming says what Save couldn't do about a product that it did add, so
	// that a person can.
	Shortcoming string
}

type Variant struct {
	ID string
	// StockID is what the system calls the variant when it counts stock, if
	// that is something else.
	StockID      string
	Fields       Fields
	OptionValues []string
	// Untracked variants have no stock counts.
	Untracked bool
}

// Level is how many units of a variant can be sold at a location.
type Level struct {
	VariantID  string
	LocationID string
	Quantity   int64
}

// Batch is a part of what Read found. A variant's product comes in the same
// batch as its levels, or in an earlier one.
type Batch struct {
	Products []Product
	Levels   []Level
	// Bookmark is where a Resumer can go on after this batch. It is empty when
	// that isn't possible here.
	Bookmark string
}

// ProductChange is what to write. Without an ID, the product is new and every
// known field is given.
type ProductChange struct {
	ID       string
	Fields   Fields
	Options  []string
	Variants []VariantChange
	// StoreIDs are the stores of the connections that have a new product. They
	// are for Slate's own catalog. Other systems can ignore them.
	StoreIDs []int64
	// Channels are the sales channels to put the product in, by ID. Only a
	// Publisher gets any.
	Channels []string
}

// VariantChange without an ID adds a variant to the product.
type VariantChange struct {
	ID           string
	Fields       Fields
	OptionValues []string
}

// StockChange replaces a count that the engine knows. Another system may have
// sold something in the meantime, so From has to be compared right before
// writing.
type StockChange struct {
	ProductID  string
	VariantID  string
	StockID    string
	LocationID string
	// From is nil when the variant has no count at the location yet.
	From *int64
	To   int64
}

type StockResult struct {
	// Quantity is the count that the system has now. When it isn't To, the
	// count had changed and nothing was written.
	Quantity int64
	// Err says that this change was refused, and that nothing was written.
	Err error
}

// Account is the settings and secrets of a connection.
type Account struct {
	ID       int64
	Settings map[string]string
	// Currency is the one that prices are in.
	Currency string
	// Public says to only talk to addresses on the internet, and not to ones in
	// Slate's own network.
	Public bool
	// Secrets holds what the client keeps for itself, such as tokens.
	Secrets map[string]string
	// Store saves changed secrets. It passes the ones that are stored at that
	// moment, because another process may have renewed a token already.
	Store func(ctx context.Context, renew func(ctx context.Context, secrets map[string]string) error) error
}

// Renew changes the account's secrets while no other process can.
func (a *Account) Renew(ctx context.Context, renew func(ctx context.Context, secrets map[string]string) error) error {
	return a.Store(ctx, func(ctx context.Context, secrets map[string]string) error {
		if err := renew(ctx, secrets); err != nil {
			return err
		}

		a.Secrets = secrets

		return nil
	})
}
