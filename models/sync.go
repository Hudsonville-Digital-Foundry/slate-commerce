package models

import (
	"strconv"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

// SyncConnection is an account in another system, or Slate's own catalog.
type SyncConnection struct {
	model.Model

	ID int64 `json:"id"`
	// StoreID is the store whose products and orders the account has. It means
	// nothing for Slate's own catalog, which has those of every store.
	StoreID   int64  `json:"store_id" db:",default"`
	Connector string `json:"connector"`
	Name      string `json:"name"`
	// Account tells which account this is, so that a connection can't be
	// pointed at another one by accident.
	Account  string                             `json:"-"`
	Settings crypt.Encrypted[map[string]string] `json:"-"`
	Secrets  crypt.Encrypted[map[string]string] `json:"-"`
	Enabled  bool                               `json:"enabled"`
	// Sends says whether Slate may change anything in the other system.
	Sends bool `json:"sends"`
	// SendsChosen limits sending to the products that staff chose for this
	// connection, to try it with a few first. Sends is off then.
	SendsChosen bool `json:"sends_chosen"`
	// Creates says that every product is added that the other system doesn't
	// have.
	Creates bool `json:"creates"`
	// AddsSince is set when only new products are added: those that turned up
	// after this moment, and that AddsRules find.
	AddsSince   *time.Time                `json:"adds_since"`
	AddsRules   db.JSON[[]CollectionRule] `json:"adds_rules" db:",default"`
	AddsAnyRule bool                      `json:"adds_any_rule"`
	// AddsLive puts added products up for sale right away. Otherwise they start
	// as drafts.
	AddsLive bool `json:"adds_live"`
	// Channels are where a system with several sales channels shows them.
	Channels db.JSON[[]string] `json:"channels" db:",default"`
	// Held stops product changes when there are suspiciously many, until
	// someone approves them.
	Held     bool `json:"held"`
	Approved bool `json:"-"`
	// ReadSince is where the next read starts. FirstReadAt is when everything
	// had been read once.
	ReadSince   *time.Time `json:"-"`
	FirstReadAt *time.Time `json:"first_read_at"`
	FullReadAt  *time.Time `json:"full_read_at"`
	LastReadAt  *time.Time `json:"last_read_at"`
	// FullReadStartedAt is set while a read of everything isn't finished, and
	// FullReadBookmark is where it goes on after an interruption.
	FullReadStartedAt *time.Time `json:"-"`
	FullReadBookmark  string     `json:"-"`
	DueAt             time.Time  `json:"-"`
	// CopiesOrders says whether orders are copied into Slate. OrdersSince is
	// how far that got, and OrdersBehind that there are more to copy.
	CopiesOrders bool       `json:"copies_orders"`
	OrdersSince  *time.Time `json:"-"`
	OrdersBehind bool       `json:"orders_behind"`
	OrdersError  string     `json:"orders_error"`
	Failures     int        `json:"failures"`
	LastError    string     `json:"last_error"`
	// FailingSince is when it stopped working, and FailureToldAt when staff
	// were told.
	FailingSince  *time.Time `json:"-"`
	FailureToldAt *time.Time `json:"-"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"-"`
}

// Writes says whether Slate may change anything in the other system.
func (c SyncConnection) Writes() bool { return c.Sends || c.SendsChosen }

const (
	SyncOff     = "off"
	SyncOneWay  = "one_way"
	SyncTwoWays = "two_ways"
)

// SyncRule says how one field travels. In one-way sync the source is always
// right. In two-way sync every change counts, and the source settles it when
// two systems disagree.
type SyncRule struct {
	model.Model

	ID               int64           `json:"-"`
	Field            connector.Field `json:"field"`
	Mode             string          `json:"mode"`
	SyncConnectionID *int64          `json:"connection_id"`
	CreatedAt        time.Time       `json:"-"`
	UpdatedAt        time.Time       `json:"-"`
}

// How a field travels between Slate and one connection. In is into Slate.
const (
	SyncBoth = "both"
	SyncIn   = "in"
	SyncOut  = "out"
	SyncNone = "none"
)

// SyncDirection is set for a connection that doesn't do what the rule of a
// field says for everyone.
type SyncDirection struct {
	model.Model

	ID               int64
	SyncConnectionID int64
	Field            connector.Field
	Direction        string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// SyncProduct is what the connections should agree on about a product.
type SyncProduct struct {
	model.Model

	ID      int64                     `json:"id"`
	Fields  db.JSON[connector.Fields] `json:"fields"`
	Options db.JSON[[]string]         `json:"options"`
	Paused  bool                      `json:"paused"`
	// Reseed lists fields whose rule changed, and which have to be taken from
	// their source again.
	Reseed    db.JSON[[]connector.Field] `json:"-"`
	CreatedAt time.Time                  `json:"created_at"`
	UpdatedAt time.Time                  `json:"updated_at"`

	Variants []SyncVariant `json:"variants,omitzero" model:"has_many"`
	Records  []SyncRecord  `json:"records,omitzero" model:"has_many"`
}

type SyncVariant struct {
	model.Model

	ID            int64                     `json:"id"`
	SyncProductID int64                     `json:"product_id"`
	Fields        db.JSON[connector.Fields] `json:"fields"`
	OptionValues  db.JSON[[]string]         `json:"option_values"`
	CreatedAt     time.Time                 `json:"-"`
	UpdatedAt     time.Time                 `json:"-"`
}

// SyncRecord is a connection's own copy of a product, or of a variant when
// SyncVariantID is set.
type SyncRecord struct {
	model.Model

	ID               int64  `json:"id"`
	SyncConnectionID int64  `json:"connection_id"`
	SyncProductID    int64  `json:"product_id"`
	SyncVariantID    *int64 `json:"variant_id"`
	// ExternalID is nil while the connection doesn't have the record yet and
	// adding it failed.
	ExternalID *string `json:"external_id"`
	// ParentID is the external ID of a variant's product.
	ParentID string `json:"parent_id"`
	StockID  string `json:"-"`
	Tracked  bool   `json:"tracked"`
	// Seen is what the connection had when it was last read. Agreed is the
	// value in Slate that Seen stands for. They differ when a system keeps a
	// value in its own way, and a change is on its way when Agreed is behind.
	Seen    db.JSON[connector.Fields]  `json:"seen"`
	Agreed  db.JSON[connector.Fields]  `json:"-"`
	Waiting db.JSON[[]connector.Field] `json:"waiting"`
	Missing bool                       `json:"missing"`
	// Note says why the record needs a person although nothing failed.
	Note string `json:"note"`
	// Unclear is the field that several products share, so that a person has to
	// say which of them this one is.
	Unclear   string     `json:"unclear"`
	Error     string     `json:"error"`
	Attempts  int        `json:"attempts"`
	RetryAt   *time.Time `json:"retry_at"`
	CreatedAt time.Time  `json:"-"`
	UpdatedAt time.Time  `json:"-"`
}

// SyncChoice says whether staff want a product in a system, whatever the
// system's rules for new products say.
type SyncChoice struct {
	model.Model

	ID               int64 `json:"-"`
	SyncConnectionID int64 `json:"connection_id"`
	SyncProductID    int64 `json:"product_id"`
	Offered          bool  `json:"offered"`
	// Anyway adds the product although the system has one that looks the same.
	Anyway bool `json:"anyway"`
	// Pending is set until the other system was told.
	Pending   bool      `json:"pending"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// SyncPlace is somewhere stock is kept, whatever each connection calls it.
type SyncPlace struct {
	model.Model

	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Offered says that Slate had its chance to get a location for the place.
	Offered   bool      `json:"-"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// SyncLocation is a connection's location. Without a place, its stock isn't
// synced.
type SyncLocation struct {
	model.Model

	ID               int64     `json:"id"`
	SyncConnectionID int64     `json:"connection_id"`
	ExternalID       string    `json:"external_id"`
	Name             string    `json:"name"`
	SyncPlaceID      *int64    `json:"place_id"`
	CreatedAt        time.Time `json:"-"`
	UpdatedAt        time.Time `json:"-"`
}

// SyncStock is how many units of a variant can be sold at a place.
type SyncStock struct {
	model.Model

	ID            int64     `json:"-"`
	SyncVariantID int64     `json:"variant_id"`
	SyncPlaceID   int64     `json:"place_id"`
	Quantity      int64     `json:"quantity"`
	CreatedAt     time.Time `json:"-"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// SyncLevel is a connection's own count.
type SyncLevel struct {
	model.Model

	ID             int64 `json:"-"`
	SyncRecordID   int64 `json:"record_id"`
	SyncLocationID int64 `json:"location_id"`
	// Quantity is nil when the connection has no count at the location yet.
	Quantity *int64 `json:"quantity"`
	// Sending is a count that was sent without hearing back.
	Sending *int64 `json:"sending"`
	// SentFrom is the count that was replaced at SentAt.
	SentFrom  *int64     `json:"-"`
	SentAt    *time.Time `json:"-"`
	Waiting   bool       `json:"waiting"`
	Error     string     `json:"error"`
	Attempts  int        `json:"-"`
	RetryAt   *time.Time `json:"-"`
	CreatedAt time.Time  `json:"-"`
	UpdatedAt time.Time  `json:"updated_at"`
}

const (
	SyncRunning   = "running"
	SyncSucceeded = "succeeded"
	SyncFailed    = "failed"
)

// SyncJob is one run of a connection. Runs that found nothing to do aren't
// kept.
type SyncJob struct {
	model.Model

	ID               int64      `json:"id"`
	SyncConnectionID int64      `json:"connection_id"`
	Kind             string     `json:"kind"`
	Status           string     `json:"status"`
	Checked          int        `json:"checked"`
	Received         int        `json:"received"`
	Sent             int        `json:"sent"`
	Orders           int        `json:"orders"`
	Failed           int        `json:"failed"`
	Error            string     `json:"error"`
	StartedAt        time.Time  `json:"started_at"`
	FinishedAt       *time.Time `json:"finished_at"`
	CreatedAt        time.Time  `json:"-"`
	UpdatedAt        time.Time  `json:"-"`
}

const (
	SyncReceived = "received"
	SyncSent     = "sent"
	SyncConflict = "conflict"
	SyncRefused  = "refused"
)

// SyncChange is a line in a product's history.
type SyncChange struct {
	model.Model

	ID               int64           `json:"id"`
	SyncJobID        *int64          `json:"job_id"`
	SyncConnectionID int64           `json:"connection_id"`
	SyncProductID    int64           `json:"product_id"`
	SyncVariantID    *int64          `json:"variant_id"`
	SyncPlaceID      *int64          `json:"place_id"`
	Kind             string          `json:"kind"`
	Field            connector.Field `json:"field"`
	Before           string          `json:"before"`
	After            string          `json:"after"`
	Message          string          `json:"message"`
	CreatedAt        time.Time       `json:"created_at"`

	Product *SyncProduct `json:"product,omitzero" model:"belongs_to,foreign_key=sync_product_id"`
}

const (
	// ListingWaiting is a listing that has to be sent, for the first time or
	// because it changed.
	ListingWaiting = "waiting"
	ListingLive    = "live"
	// ListingRefused needs a person. It may still be for sale the way it was
	// before, which it is when ExternalID is set.
	ListingRefused = "refused"
	ListingEnding  = "ending"
	ListingEnded   = "ended"
)

// SyncListing is something that staff put up for sale on a marketplace: a
// product, or only one of its variants.
type SyncListing struct {
	model.Model

	ID               int64                             `json:"id"`
	SyncConnectionID int64                             `json:"connection_id"`
	ProductID        int64                             `json:"product_id"`
	VariantID        *int64                            `json:"variant_id"`
	Details          db.JSON[connector.ListingDetails] `json:"details"`
	Status           string                            `json:"status"`
	ExternalID       string                            `json:"external_id"`
	URL              string                            `json:"url"`
	Error            string                            `json:"error"`
	Attempts         int                               `json:"-"`
	RetryAt          *time.Time                        `json:"-"`
	CreatedAt        time.Time                         `json:"-"`
	UpdatedAt        time.Time                         `json:"updated_at"`
}

// Key is what the listing is called in the other system.
func (l SyncListing) Key() string { return "slate-" + strconv.FormatInt(l.ID, 10) }
