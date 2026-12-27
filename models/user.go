package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

type User struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Email           string     `json:"email"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	Password        string     `json:"-"`
	RememberToken   *string    `json:"-"`
	// Role is owner, manager or fulfillment. RoleID is the role that someone made
	// for them instead, whose Role is always fulfillment. Ask package access what
	// they may do.
	Role   string `json:"role"`
	RoleID *int64 `json:"role_id"`
	// StoreIDs are the only stores they work on, or nil for all of them. Owners
	// always work on all.
	StoreIDs *db.JSON[[]int64] `json:"store_ids"`
	// InvitedAt is set until they accept their invitation and choose a password.
	InvitedAt *time.Time `json:"invited_at"`
	// Alerts are the kinds of emails they want, or nil when they haven't chosen.
	Alerts    *db.JSON[[]string] `json:"-"`
	CreatedAt time.Time          `json:"created_at"`
	UpdatedAt time.Time          `json:"updated_at"`
}

const (
	RoleOwner       = "owner"
	RoleManager     = "manager"
	RoleFulfillment = "fulfillment"
)

var _ auth.Authenticatable = User{}

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

func (u User) AuthPassword() string {
	return u.Password
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

// StaffLink lets someone choose a password: the one they were invited with, or
// a new one for the one they forgot. Only a hash of its secret is kept.
type StaffLink struct {
	model.Model

	ID        int64
	UserID    int64
	Hash      string
	ExpiresAt time.Time
	CreatedAt time.Time
	UpdatedAt time.Time

	User *User `model:"belongs_to"`
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}
