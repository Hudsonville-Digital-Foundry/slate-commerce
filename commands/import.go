package commands

import (
	"context"
	"flag"
	"os"
	"path/filepath"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type Import struct{ store int64 }

func (*Import) Name() string        { return "import:shopify" }
func (*Import) Description() string { return "Import a CSV file exported from Shopify" }

func (*Import) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "kind", Description: "products, collections, inventory, customers, orders, redirects, posts or pages", Required: true},
		{Name: "file", Description: "The CSV file", Required: true},
	}
}

func (i *Import) Flags(flags *flag.FlagSet) { flags.Int64Var(&i.store, "store", 1, storeFlag) }

func (i *Import) Run(ctx context.Context, c *console.Console) error {
	ctx, err := store.On(ctx, i.store)
	if err != nil {
		return err
	}

	file, err := os.Open(c.Args[1])
	if err != nil {
		return err
	}
	defer file.Close()

	result, err := importer.Run(ctx, c.Args[0], filepath.Base(file.Name()), file)
	for _, problem := range result.Problems.V {
		c.Warn(problem)
	}
	if err == nil {
		c.Successf("Created %d, updated %d, skipped %d.", result.Created, result.Updated, result.Skipped)
	}

	return err
}
