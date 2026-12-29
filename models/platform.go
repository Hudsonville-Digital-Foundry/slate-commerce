package models

import (
	"encoding/json"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// OutboxEvent is saved in the same transaction as the change it describes,
// so no change goes unannounced and no announcement is made up.
type OutboxEvent struct {
	model.Model

	ID        int64
	Topic     string
	Payload   db.JSON[json.RawMessage]
	CreatedAt time.Time
}

type OutboxDelivery struct {
	model.Model

	ID            int64     `json:"id"`
	OutboxEventID int64     `json:"event_id"`
	Subscriber    string    `json:"subscriber"`
	Status        string    `json:"status"`
	Attempts      int       `json:"attempts"`
	NextAttemptAt time.Time `json:"next_attempt_at"`
	LastError     string    `json:"last_error"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`

	OutboxEvent *OutboxEvent `json:"-" model:"belongs_to"`
}

type APIKey struct {
	model.Model

	ID         int64             `json:"id"`
	Name       string            `json:"name"`
	Prefix     string            `json:"prefix"`
	Hash       string            `json:"-"`
	Scopes     db.JSON[[]string] `json:"scopes"`
	LastUsedAt *time.Time        `json:"last_used_at"`
	CreatedAt  time.Time         `json:"created_at"`
	UpdatedAt  time.Time         `json:"-"`
}

type WebhookEndpoint struct {
	model.Model

	ID        int64                   `json:"id"`
	URL       string                  `json:"url"`
	Secret    crypt.Encrypted[string] `json:"-"`
	Topics    db.JSON[[]string]       `json:"topics"`
	Active    bool                    `json:"active"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"-"`
}

// ModuleInstall is a module's switch, its settings, and what it needs to
// remember between runs.
type ModuleInstall struct {
	model.Model

	ID        int64
	Module    string
	Enabled   bool
	Settings  crypt.Encrypted[map[string]string]
	State     db.JSON[map[string]string]
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ExternalLink ties a record in Slate to its counterpart in another system.
type ExternalLink struct {
	model.Model

	ID         int64
	Module     string
	Kind       string
	ExternalID string
	LocalID    int64
	// Mark is where the module got to with this record, such as the last stock
	// movement it knows about.
	Mark      int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// SyncIssue is a difference that a module found and can't settle by itself.
type SyncIssue struct {
	model.Model

	ID        int64     `json:"id"`
	Module    string    `json:"module"`
	Key       string    `json:"key"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type SiteRelease struct {
	model.Model

	ID        int64  `json:"id"`
	StoreID   int64  `json:"store_id" db:",default"`
	Directory string `json:"-"`
	Source    string `json:"source"`
	// Note says what is in the release, such as the commit it was built from.
	Note  string `json:"note" db:",default"`
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
	// Active says that the release is the first store's site, and Live that it
	// is another store's.
	Active    bool      `json:"active"`
	Live      bool      `json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"-"`
}

const (
	ImportWaiting  = "waiting"
	ImportRunning  = "running"
	ImportFinished = "finished"
	ImportFailed   = "failed"
)

// Import is a file from Shopify, or everything that was asked for from a
// WooCommerce store. Filename is the store's address then.
type Import struct {
	model.Model

	ID       int64             `json:"id"`
	StoreID  int64             `json:"store_id" db:",default"`
	Kind     string            `json:"kind"`
	Filename string            `json:"filename"`
	Created  int               `json:"created"`
	Updated  int               `json:"updated"`
	Skipped  int               `json:"skipped"`
	Problems db.JSON[[]string] `json:"problems"`
	Status   string            `json:"status"`
	// Step says what is being imported now, and Error why it stopped.
	Step  string            `json:"step"`
	Error string            `json:"error"`
	Parts db.JSON[[]string] `json:"parts"`
	// Credentials are forgotten as soon as the import ends.
	Credentials *crypt.Encrypted[map[string]string] `json:"-"`
	Attempts    int                                 `json:"-"`
	// SeenAt is when the server that runs the import was last heard of.
	SeenAt    *time.Time `json:"-"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"-"`
}
