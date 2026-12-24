package models

import (
	"time"

	"go.laravel.com/model"
)

const (
	FlowAbandonedCart = "abandoned_cart"

	// Who a flow writes to: people who agreed to marketing emails, or everyone
	// who didn't unsubscribe.
	AudienceSubscribers = "subscribers"
	AudienceEveryone    = "everyone"

	MessageWaiting = "waiting"
	MessageSent    = "sent"
	// MessageSkipped was no longer wanted when its time came.
	MessageSkipped = "skipped"
	MessageFailed  = "failed"

	SuppressedUnsubscribed = "unsubscribed"
)

// MarketingSettings is one row, made by the migration.
type MarketingSettings struct {
	model.Model

	ID int64 `json:"-"`
	// PostalAddress is shown in every marketing email, which the law asks for in
	// many countries.
	PostalAddress string    `json:"postal_address"`
	ReplyTo       string    `json:"reply_to"`
	AskAtCheckout bool      `json:"ask_at_checkout"`
	ConsentText   string    `json:"consent_text"`
	CreatedAt     time.Time `json:"-"`
	UpdatedAt     time.Time `json:"-"`
}

func (MarketingSettings) TableName() string { return "marketing_settings" }

// MarketingConsent records that someone agreed to marketing emails or stopped
// them, as proof of it. Customer.AcceptsMarketing holds the outcome.
type MarketingConsent struct {
	model.Model

	ID      int64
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

	ID        int64
	Email     string
	Reason    string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// MarketingFlow sends emails by itself when something happens.
type MarketingFlow struct {
	model.Model

	ID     int64  `json:"id"`
	Kind   string `json:"kind"`
	Active bool   `json:"active"`
	// ActivatedAt keeps a flow from writing about what happened before it was on.
	ActivatedAt *time.Time `json:"activated_at"`
	Audience    string     `json:"audience"`
	CreatedAt   time.Time  `json:"-"`
	UpdatedAt   time.Time  `json:"-"`

	Steps []MarketingFlowStep `json:"steps,omitzero" model:"has_many"`
}

type MarketingFlowStep struct {
	model.Model

	ID              int64     `json:"id"`
	MarketingFlowID int64     `json:"-"`
	DelayMinutes    int       `json:"delay_minutes"`
	Subject         string    `json:"subject"`
	PreviewText     string    `json:"preview_text"`
	Heading         string    `json:"heading"`
	Body            string    `json:"body"`
	Button          string    `json:"button"`
	DiscountCode    string    `json:"discount_code"`
	CreatedAt       time.Time `json:"-"`
	UpdatedAt       time.Time `json:"-"`
}

// MarketingMessage is one email to one person. Its token is in the email's
// links, so it says who clicked or unsubscribed.
type MarketingMessage struct {
	model.Model

	ID                  int64      `json:"id"`
	Token               string     `json:"-"`
	Email               string     `json:"email"`
	Subject             string     `json:"subject"`
	MarketingFlowID     *int64     `json:"-"`
	MarketingFlowStepID *int64     `json:"-"`
	CartID              *int64     `json:"-"`
	OrderID             *int64     `json:"order_id"`
	Status              string     `json:"status"`
	Reason              string     `json:"reason"`
	Attempts            int        `json:"-"`
	NextAttemptAt       time.Time  `json:"-"`
	SentAt              *time.Time `json:"sent_at"`
	ClickedAt           *time.Time `json:"clicked_at"`
	UnsubscribedAt      *time.Time `json:"unsubscribed_at"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"-"`

	MarketingFlow     *MarketingFlow     `json:"-" model:"belongs_to"`
	MarketingFlowStep *MarketingFlowStep `json:"-" model:"belongs_to"`
	Cart              *Cart              `json:"-" model:"belongs_to"`
}
