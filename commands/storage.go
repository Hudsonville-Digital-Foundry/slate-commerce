package commands

import (
	"context"

	"go.laravel.com/console"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
)

// ShowStorage also tells deploy/slate that this version reads the settings that
// owners save in the admin.
type ShowStorage struct{}

func (*ShowStorage) Name() string        { return "storage:show" }
func (*ShowStorage) Description() string { return "Show where images and videos are kept" }

func (*ShowStorage) Run(ctx context.Context, c *console.Console) error {
	settings, err := images.Load(ctx)
	if err != nil {
		return err
	}

	files, err := images.Count(ctx)
	if err != nil {
		return err
	}

	place := "on this server"
	if settings.UsesBucket {
		place = "in the bucket " + settings.Bucket.Name
	}
	source := "in the admin"
	if settings.InEnv {
		source = "in .env"
	}

	c.Line("New images and videos go " + place + ", as set " + source + ".")
	if settings.EnvHasAnother(ctx) {
		// deploy/slate looks for this line...
		c.Line("The settings in .env are for another bucket.")
	}
	c.Linef("On this server: %d. In a bucket: %d.", files.Server, files.Bucket)

	return nil
}
