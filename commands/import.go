package commands

import (
	"context"
	"os"
	"path/filepath"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
)

type Import struct{}

func (*Import) Name() string        { return "import:shopify" }
func (*Import) Description() string { return "Import a CSV file exported from Shopify" }

func (*Import) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "kind", Description: "products, inventory, customers, orders or redirects", Required: true},
		{Name: "file", Description: "The CSV file", Required: true},
	}
}

func (*Import) Run(ctx context.Context, c *console.Console) error {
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
