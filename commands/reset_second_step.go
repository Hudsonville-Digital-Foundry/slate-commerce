package commands

import (
	"context"
	"flag"
	"strings"

	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/secondstep"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// ResetSecondStep is for an owner who lost their phone and their backup codes.
type ResetSecondStep struct{ email string }

func (*ResetSecondStep) Name() string { return "staff:reset-second-step" }
func (*ResetSecondStep) Description() string {
	return "Let someone sign in with only their password, when they lost their phone"
}

func (s *ResetSecondStep) Flags(flags *flag.FlagSet) {
	flags.StringVar(&s.email, "email", "", "Their `email` address")
}

func (s *ResetSecondStep) Run(ctx context.Context, c *console.Console) error {
	var err error

	if s.email == "" {
		if s.email, err = c.Ask(ctx, "Email address"); err != nil {
			return err
		}
	}

	user, err := model.Query[models.User]().WhereEq("email", strings.ToLower(strings.TrimSpace(s.email))).First(ctx)
	if db.IsNotFound(err) {
		return console.Usagef("Nobody on your staff has this email address.")
	}
	if err != nil {
		return err
	}

	if err := secondstep.TurnOff(ctx, user.ID); err != nil {
		return err
	}

	required, err := secondstep.Required(ctx)
	if err != nil {
		return err
	}

	if required {
		c.Successf("%s can sign in with their password, and has to set up a new second step right after.", user.Name)
	} else {
		c.Successf("%s can sign in with only their password. They can set up a new second step under their name in the admin.", user.Name)
	}

	return nil
}
