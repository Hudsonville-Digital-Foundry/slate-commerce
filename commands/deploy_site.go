package commands

import (
	"context"
	"flag"
	"os"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/sites"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type DeploySite struct{ store int64 }

func (*DeploySite) Name() string        { return "site:deploy" }
func (*DeploySite) Description() string { return "Deploy a folder of built files as the store's site" }

func (*DeploySite) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "folder", Description: "The folder that your build makes, such as dist", Required: true}}
}

func (d *DeploySite) Flags(flags *flag.FlagSet) { flags.Int64Var(&d.store, "store", 1, storeFlag) }

func (d *DeploySite) Run(ctx context.Context, c *console.Console) error {
	ctx, err := store.On(ctx, d.store)
	if err != nil {
		return err
	}

	folder, err := os.OpenRoot(c.Args[0])
	if err != nil {
		return err
	}
	defer folder.Close()

	release, err := sites.Deploy(ctx, folder.FS(), "command line", "")
	if err == nil {
		c.Successf("Release %d is live with %d files.", release.ID, release.Files)
	}

	return err
}
