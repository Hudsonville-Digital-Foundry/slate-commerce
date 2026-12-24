package commands

import (
	"context"
	"flag"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// ImportWooCommerce asks for the key, so that it doesn't stay in the shell's
// history.
type ImportWooCommerce struct {
	only  string
	store int64
}

func (*ImportWooCommerce) Name() string        { return "import:woocommerce" }
func (*ImportWooCommerce) Description() string { return "Import a WooCommerce store" }

func (*ImportWooCommerce) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "site", Description: "The store's address, such as https://example.com", Required: true}}
}

func (i *ImportWooCommerce) Flags(flags *flag.FlagSet) {
	flags.StringVar(&i.only, "only", strings.Join(importer.WooCommerceParts, ","), "what to import, separated by commas")
	flags.Int64Var(&i.store, "store", 1, storeFlag)
}

func (i *ImportWooCommerce) Run(ctx context.Context, c *console.Console) error {
	ctx, err := store.On(ctx, i.store)
	if err != nil {
		return err
	}

	key, err := c.Ask(ctx, "Consumer key", console.Required())
	if err != nil {
		return err
	}

	secret, err := c.Secret(ctx, "Consumer secret", console.Required())
	if err != nil {
		return err
	}

	result, err := importer.RunWooCommerce(ctx, importer.Source{
		Site: c.Args[0], Key: key, Secret: secret, Parts: strings.Split(i.only, ","),
	})
	for _, problem := range result.Problems.V {
		c.Warn(problem)
	}
	if err == nil {
		c.Successf("Created %d, updated %d, skipped %d.", result.Created, result.Updated, result.Skipped)
	}

	return err
}
