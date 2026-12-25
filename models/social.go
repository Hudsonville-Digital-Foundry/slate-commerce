package models

import (
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

const (
	PostDraft     = "draft"
	PostScheduled = "scheduled"
	// PostPosted is on every account that it was meant for.
	PostPosted = "posted"
	// PostFailed is missing on at least one account.
	PostFailed = "failed"

	DeliveryDraft   = "draft"
	DeliveryWaiting = "waiting"
	DeliveryPosted  = "posted"
	DeliveryFailed  = "failed"
)

// SocialAccount is an account on a social network that Slate posts to.
type SocialAccount struct {
	model.Model

	ID      int64  `json:"id"`
	StoreID int64  `json:"store_id"`
	Network string `json:"network"`
	Name    string `json:"name"`
	// Account is what the network calls it. It is empty until the owner has
	// signed in.
	Account  string                             `json:"-"`
	Settings crypt.Encrypted[map[string]string] `json:"-"`
	Secrets  crypt.Encrypted[map[string]string] `json:"-"`
	// Problem says why Slate can't post to it, or is empty.
	Problem string `json:"problem"`
	// CheckAt is when to see again whether the account still works, which also
	// keeps its sign-in from expiring.
	CheckAt   *time.Time `json:"-"`
	CreatedAt time.Time  `json:"-"`
	UpdatedAt time.Time  `json:"-"`
}

// SocialPost is something to say on one or more accounts.
type SocialPost struct {
	model.Model

	ID      int64  `json:"id"`
	StoreID int64  `json:"store_id"`
	Text    string `json:"text"`
	Link    string `json:"link"`
	// LinkTitle is what the link leads to, such as the name of a product.
	LinkTitle string                 `json:"link_title"`
	Images    db.JSON[[]SocialImage] `json:"images"`
	Status    string                 `json:"status"`
	// ScheduledAt is only a plan while the post is a draft.
	ScheduledAt *time.Time `json:"scheduled_at"`
	CreatedAt   time.Time  `json:"-"`
	UpdatedAt   time.Time  `json:"-"`

	Deliveries []SocialDelivery `json:"deliveries,omitzero" model:"has_many"`
}

type SocialImage struct {
	URL string `json:"url"`
	Alt string `json:"alt"`
}

// SocialDelivery is a post on one account.
type SocialDelivery struct {
	model.Model

	ID              int64  `json:"id"`
	SocialPostID    int64  `json:"-"`
	SocialAccountID *int64 `json:"social_account_id"`
	// Network and AccountName stay when the account is removed.
	Network     string `json:"network"`
	AccountName string `json:"account_name"`
	// Text takes the place of the post's text on this account, unless it is
	// empty.
	Text   string `json:"text"`
	Status string `json:"status"`
	// Progress is what the network's module needs to go on where it stopped.
	Progress db.JSON[map[string]string] `json:"-"`
	Attempts int                        `json:"-"`
	// DueAt is when it had to go out, which is later after another try.
	DueAt         *time.Time `json:"-"`
	NextAttemptAt *time.Time `json:"-"`
	Reason        string     `json:"reason"`
	URL           string     `json:"url"`
	PostedAt      *time.Time `json:"posted_at"`
	CreatedAt     time.Time  `json:"-"`
	UpdatedAt     time.Time  `json:"-"`

	SocialPost    *SocialPost    `json:"-" model:"belongs_to"`
	SocialAccount *SocialAccount `json:"-" model:"belongs_to"`
}
