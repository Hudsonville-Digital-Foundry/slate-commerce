package commands

import (
	"context"
	"flag"
	"strings"

	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type CreateStaff struct {
	name, email, role string
}

func (*CreateStaff) Name() string        { return "staff:create" }
func (*CreateStaff) Description() string { return "Create someone who can sign in to the admin" }

func (s *CreateStaff) Flags(flags *flag.FlagSet) {
	flags.StringVar(&s.name, "name", "", "Their `name`")
	flags.StringVar(&s.email, "email", "", "Their `email` address")
	flags.StringVar(&s.role, "role", models.RoleOwner, "Their `role`: owner, manager or fulfillment")
}

func (s *CreateStaff) Run(ctx context.Context, c *console.Console) error {
	var err error

	if s.name == "" {
		if s.name, err = c.Ask(ctx, "Name"); err != nil {
			return err
		}
	}

	if s.email == "" {
		if s.email, err = c.Ask(ctx, "Email address"); err != nil {
			return err
		}
	}

	// The password is only ever asked for, so that it stays out of shell history...
	password, err := c.Secret(ctx, "Password (at least 12 characters)")
	if err != nil {
		return err
	}

	switch {
	case s.name == "" || !strings.Contains(s.email, "@"):
		return console.Usagef("Give a name and an email address.")
	case len(password) < 12:
		return console.Usagef("The password must have at least 12 characters.")
	}

	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return err
	}

	err = model.Create(ctx, &models.User{Name: s.name, Email: strings.ToLower(s.email), Role: s.role, Password: hashed})
	if db.IsUniqueViolation(err) {
		return console.Usagef("Someone already uses this email address.")
	}
	if err == nil {
		c.Successf("%s can sign in at /admin.", s.name)
	}

	return err
}
