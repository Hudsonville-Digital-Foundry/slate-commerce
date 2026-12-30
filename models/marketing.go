package models

import (
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

const (
	FlowAbandonedCart = "abandoned_cart"
	FlowWelcome       = "welcome"
	FlowAfterPurchase = "after_purchase"
	FlowReviewRequest = "review_request"
	FlowWinBack       = "win_back"
	FlowBackInStock   = "back_in_stock"
	FlowBirthday      = "birthday"
	FlowNewCopy       = "new_copy"

	// Who a flow writes to: people who agreed to marketing emails, or everyone
	// who didn't unsubscribe.
	AudienceSubscribers = "subscribers"
	AudienceEveryone    = "everyone"

	MessageWaiting = "waiting"
	// MessageQueued waits too, but for a campaign. Versions from before campaigns
	// would skip it if it had the same status, and they may run at the same time.
	MessageQueued = "queued"
	// MessagePlanned waits too, for a flow other than abandoned carts. It has a
	// status of its own for the same reason.
	MessagePlanned = "planned"
	MessageSent    = "sent"
	// MessageSkipped was no longer wanted when its time came.
	MessageSkipped = "skipped"
	MessageFailed  = "failed"

	SuppressedUnsubscribed = "unsubscribed"
	// SuppressedBounced is an address that can't get emails.
	SuppressedBounced = "bounced"
	// SuppressedComplained is for someone who marked an email as spam.
	SuppressedComplained = "complained"

	CampaignDraft     = "draft"
	CampaignScheduled = "scheduled"
	CampaignSending   = "sending"
	CampaignSent      = "sent"
	CampaignCanceled  = "canceled"

	BlockHeading  = "heading"
	BlockText     = "text"
	BlockImage    = "image"
	BlockButton   = "button"
	BlockProduct  = "product"
	BlockDivider  = "divider"
	BlockSpace    = "space"
	BlockColumns  = "columns"
	BlockDiscount = "discount"

	// ProductsNewest and ProductsPopular let Slate choose the products when it
	// sends an email. Popular leaves out what someone has bought.
	ProductsNewest  = "newest"
	ProductsPopular = "popular"

	// A part of an email has the color of the page unless it has one of these.
	ToneSoft   = "soft"
	ToneButton = "button"
	ToneHeader = "header"
	ToneOwn    = "own"

	SizeSmall  = "small"
	SizeMedium = "medium"
	SizeLarge  = "large"
	// SizeBleed is an image from edge to edge.
	SizeBleed = "bleed"
)

// MarketingSettings has a row for the first store, and for each other one that
// changed them.
type MarketingSettings struct {
	model.Model

	ID      int64 `json:"-"`
	StoreID int64 `json:"-"`
	// PostalAddress is shown in every marketing email, which the law asks for in
	// many countries.
	PostalAddress string `json:"postal_address"`
	ReplyTo       string `json:"reply_to"`
	// Sender is the address that marketing comes from when there is a second
	// mail account for it.
	Sender        string `json:"sender"`
	AskAtCheckout bool   `json:"ask_at_checkout"`
	ConsentText   string `json:"consent_text"`
	// SignupForm lets storefronts sign people up, who agree to SignupText.
	SignupForm bool   `json:"signup_form"`
	SignupText string `json:"signup_text"`
	// ProductPath is where the storefront shows a product, with {handle} in it.
	ProductPath string `json:"product_path"`
	// WebhookSecret proves that news about bounces comes from the mail provider.
	// Only the first store has it, because the provider is the same for all.
	WebhookSecret *crypt.Encrypted[string] `json:"-"`
	CreatedAt     time.Time                `json:"-"`
	UpdatedAt     time.Time                `json:"-"`
}

func (MarketingSettings) TableName() string { return "marketing_settings" }

// MarketingConsent records that someone agreed to marketing emails or stopped
// them, as proof of it. Customer.AcceptsMarketing holds the outcome for the
// first store, and the table marketing_subscriptions for the others.
type MarketingConsent struct {
	model.Model

	ID      int64
	StoreID int64
	Email   string
	Granted bool
	Source  string
	// Wording is what the person agreed to.
	Wording   string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// EmailSuppression is an address that gets no marketing emails, whatever else
// is known about it.
type EmailSuppression struct {
	model.Model

	ID int64
	// StoreID is the store that someone unsubscribed from. It is nil for an
	// address that gets no emails from any store.
	StoreID   *int64
	Email     string
	Reason    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// MarketingFlow sends emails by itself when something happens.
type MarketingFlow struct {
	model.Model

	ID      int64  `json:"id"`
	StoreID int64  `json:"store_id"`
	Kind    string `json:"kind"`
	Active  bool   `json:"active"`
	// ActivatedAt keeps a flow from writing about what happened before it was on.
	ActivatedAt *time.Time `json:"activated_at"`
	Audience    string     `json:"audience"`
	CreatedAt   time.Time  `json:"-"`
	UpdatedAt   time.Time  `json:"-"`

	Steps []MarketingFlowStep `json:"steps,omitzero" model:"has_many"`
}

type MarketingFlowStep struct {
	model.Model

	ID              int64  `json:"id"`
	MarketingFlowID int64  `json:"-"`
	DelayMinutes    int    `json:"delay_minutes"`
	Subject         string `json:"subject"`
	PreviewText     string `json:"preview_text"`
	Heading         string `json:"heading"`
	Body            string `json:"body"`
	Button          string `json:"button"`
	DiscountCode    string `json:"discount_code"`
	// ShowsProducts adds what sells best, apart from what the person has bought.
	ShowsProducts bool      `json:"shows_products"`
	CreatedAt     time.Time `json:"-"`
	UpdatedAt     time.Time `json:"-"`

	MarketingFlow *MarketingFlow `json:"-" model:"belongs_to"`
}

// StockAlert is someone who wants to hear when a variant is back in stock.
type StockAlert struct {
	model.Model

	ID         int64
	StoreID    int64
	Email      string
	VariantID  int64
	NotifiedAt *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time

	Variant *Variant `model:"belongs_to"`
}

// CopyAlert is someone who wants to hear when the store gets a copy of a product
// that is good enough for them.
type CopyAlert struct {
	model.Model

	ID        int64
	StoreID   int64
	Email     string
	ProductID int64
	// Condition is the worst one they want, from package card, or graded. It is
	// empty when any copy will do.
	Condition string
	// Grader is empty for any, and MinimumGrade is ten times the lowest grade they
	// want, or 0. Both only count for graded copies.
	Grader       string
	MinimumGrade int
	NotifiedAt   *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time

	Product *Product `model:"belongs_to"`
}

// MarketingMessage is one email to one person. Its token is in the email's
// links, so it says who clicked or unsubscribed.
type MarketingMessage struct {
	model.Model

	ID                  int64  `json:"id"`
	StoreID             int64  `json:"store_id"`
	Token               string `json:"-"`
	Email               string `json:"email"`
	Subject             string `json:"subject"`
	MarketingFlowID     *int64 `json:"-"`
	MarketingFlowStepID *int64 `json:"-"`
	MarketingCampaignID *int64 `json:"-"`
	CartID              *int64 `json:"-"`
	// AboutID is the consent, order or stock alert that the email is about. The
	// kind of its flow says which.
	AboutID *int64 `json:"-"`
	// OrderID is the order that came of it.
	OrderID        *int64     `json:"order_id"`
	Status         string     `json:"status"`
	Reason         string     `json:"reason"`
	Attempts       int        `json:"-"`
	NextAttemptAt  time.Time  `json:"-"`
	SentAt         *time.Time `json:"sent_at"`
	ClickedAt      *time.Time `json:"clicked_at"`
	UnsubscribedAt *time.Time `json:"unsubscribed_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"-"`

	MarketingFlow     *MarketingFlow     `json:"-" model:"belongs_to"`
	MarketingFlowStep *MarketingFlowStep `json:"-" model:"belongs_to"`
	MarketingCampaign *MarketingCampaign `json:"-" model:"belongs_to"`
	Cart              *Cart              `json:"-" model:"belongs_to"`
}

// MarketingSignup is an address that was typed into a signup form. It counts
// once its owner confirms it, because anyone can type anyone's address.
type MarketingSignup struct {
	model.Model

	ID          int64
	StoreID     int64
	Email       string
	Token       string
	Wording     string
	Requests    int
	RequestedAt time.Time
	ConfirmedAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// MarketingSegment is a group of subscribers. Whoever meets all of its
// conditions at the time is in it.
type MarketingSegment struct {
	model.Model

	ID         int64                `json:"id"`
	StoreID    int64                `json:"store_id"`
	Name       string               `json:"name"`
	Conditions db.JSON[[]Condition] `json:"conditions"`
	CreatedAt  time.Time            `json:"-"`
	UpdatedAt  time.Time            `json:"-"`
}

// Condition is something that is true for a customer, such as that they
// ordered at least 2 times.
type Condition struct {
	Field    string `json:"field"`
	Operator string `json:"operator"`
	Value    string `json:"value"`
}

// MarketingCampaign is an email that goes to many people once.
type MarketingCampaign struct {
	model.Model

	ID                 int64            `json:"id"`
	StoreID            int64            `json:"store_id"`
	Name               string           `json:"name"`
	Subject            string           `json:"subject"`
	PreviewText        string           `json:"preview_text"`
	Blocks             db.JSON[[]Block] `json:"blocks"`
	MarketingSegmentID *int64           `json:"marketing_segment_id"`
	Status             string           `json:"status"`
	// Problem says why Slate didn't send it, or is empty.
	Problem     string     `json:"problem"`
	ScheduledAt *time.Time `json:"scheduled_at"`
	StartedAt   *time.Time `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at"`
	Recipients  int64      `json:"recipients"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`

	MarketingSegment *MarketingSegment `json:"segment,omitempty" model:"belongs_to"`
}

// Block is a part of a campaign's email. Which fields it uses depends on its
// kind. Those that are left out of the JSON came later, so emails from before
// don't have them.
type Block struct {
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	URL       string `json:"url"`
	ImageURL  string `json:"image_url"`
	ProductID int64  `json:"product_id"`

	// ID tells the designer which part is which.
	ID string `json:"id,omitempty"`
	// HTML is a text with bold words, lists, and links. Without it, Text counts.
	HTML string `json:"html,omitempty"`
	// Align is empty for the left, or center or right.
	Align string `json:"align,omitempty"`
	Size  string `json:"size,omitempty"`
	// Outline is for a button that is only a line.
	Outline bool   `json:"outline,omitempty"`
	Tone    string `json:"tone,omitempty"`
	// Color goes with ToneOwn.
	Color string `json:"color,omitempty"`

	// ProductIDs are the products that staff chose, unless Source says how Slate
	// chooses Count of them.
	ProductIDs []int64 `json:"product_ids,omitempty"`
	Source     string  `json:"source,omitempty"`
	Count      int     `json:"count,omitempty"`
	PerRow     int     `json:"per_row,omitempty"`
	// Button is what the button below each product says, if there is one.
	Button string `json:"button,omitempty"`

	Code string `json:"code,omitempty"`

	// Columns are next to each other, and below each other on a phone. Wide says
	// which of the two is wider: left, right, or neither.
	Columns [][]Block `json:"columns,omitempty"`
	Wide    string    `json:"wide,omitempty"`
}

// Products are the products that staff chose.
func (b Block) Products() []int64 {
	if len(b.ProductIDs) == 0 && b.ProductID != 0 {
		return []int64{b.ProductID}
	}

	return b.ProductIDs
}
