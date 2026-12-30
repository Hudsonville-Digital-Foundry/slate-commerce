package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// AssistantClient is an app that registered itself, so that staff can connect it.
type AssistantClient struct {
	model.Model

	ID           int64
	ClientID     string
	Name         string
	RedirectURIs db.JSON[[]string]
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// AssistantCode is what an app gets after someone allowed it in. It trades the code
// for a connection, once.
type AssistantCode struct {
	model.Model

	ID          int64
	UserID      int64
	Hash        string
	ClientID    string
	Name        string
	RedirectURI string
	Challenge   string
	Resource    string
	CanChange   bool
	ExpiresAt   time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// AssistantConnection lets an AI assistant work in the store as a member of staff.
type AssistantConnection struct {
	model.Model

	ID     int64  `json:"id"`
	UserID int64  `json:"user_id"`
	Name   string `json:"name"`
	// ClientID is the app that signed in, or empty for a token that someone made to
	// paste somewhere.
	ClientID string `json:"client_id"`
	// Resource is the address that the connection is for. It works nowhere else.
	Resource string `json:"-"`
	// CanChange is false for a connection that only looks things up.
	CanChange bool   `json:"can_change"`
	Hash      string `json:"-"`
	// ExpiresAt is nil for a token that someone made. An app gets a new one with its
	// refresh token, which changes every time too.
	ExpiresAt        *time.Time `json:"-"`
	RefreshHash      *string    `json:"-"`
	LastRefreshHash  *string    `json:"-"`
	RefreshExpiresAt *time.Time `json:"-"`
	RefreshedAt      *time.Time `json:"-"`
	LastUsedAt       *time.Time `json:"last_used_at"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"-"`

	User *User `json:"-" model:"belongs_to"`
}
