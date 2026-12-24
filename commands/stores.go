package commands

import (
	"context"
	"fmt"

	"go.laravel.com/console"

	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// ListStores also tells deploy/slate that this version knows several stores.
type ListStores struct{}

func (*ListStores) Name() string        { return "stores:list" }
func (*ListStores) Description() string { return "List the stores of this installation" }

func (*ListStores) Run(ctx context.Context, c *console.Console) error {
	stores, err := store.All(ctx)
	for _, s := range stores {
		c.Line(fmt.Sprintf("%d  %s  %s", s.ID, s.Name, s.URL))
	}

	return err
}

// storeFlag is an option that says which store a command is for.
const storeFlag = "which store it is for, by its number in stores:list"
