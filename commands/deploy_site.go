package commands

import (
	"context"
	"os"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/sites"
)

type DeploySite struct{}

func (*DeploySite) Name() string        { return "site:deploy" }
func (*DeploySite) Description() string { return "Deploy a folder of built files as the store's site" }

func (*DeploySite) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "folder", Description: "The folder that your build makes, such as dist", Required: true}}
}

func (*DeploySite) Run(ctx context.Context, c *console.Console) error {
	folder, err := os.OpenRoot(c.Args[0])
	if err != nil {
		return err
	}
	defer folder.Close()

	release, err := sites.Deploy(ctx, folder.FS(), "command line")
	if err == nil {
		c.Successf("Release %d is live with %d files.", release.ID, release.Files)
	}

	return err
}
