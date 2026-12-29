package commands

import (
	"context"
	"errors"

	"go.laravel.com/console"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/owners"
)

// SetupLink prints a link instead of letting the first visitor in, because
// anyone can find a new store before its owner does.
type SetupLink struct{}

func (*SetupLink) Name() string { return "setup:link" }
func (*SetupLink) Description() string {
	return "Get the link to make the first account of a new store"
}

func (*SetupLink) Run(ctx context.Context, c *console.Console) error {
	link, err := owners.NewLink(ctx)
	if errors.Is(err, owners.ErrTaken) {
		return console.Usagef("Someone already has an account. To make another owner, run staff:create.")
	}
	if err != nil {
		return err
	}

	c.Line(link)

	return nil
}
