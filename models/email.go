package models

import (
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/model"
)

// What an email account is for.
const (
	MainEmail      = "main"
	MarketingEmail = "marketing"
)

// EmailAccount is how email leaves the installation, when staff chose that in
// the admin.
type EmailAccount struct {
	model.Model

	ID        int64
	Purpose   string
	Service   string
	Sender    string
	Settings  crypt.Encrypted[map[string]string]
	CreatedAt time.Time
	UpdatedAt time.Time
}
