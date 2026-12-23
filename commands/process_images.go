package commands

import (
	"context"

	"go.laravel.com/console"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/videos"
)

// ProcessImages catches up on images from before Slate resized them, or from
// before the store had a bucket.
type ProcessImages struct{}

func (*ProcessImages) Name() string { return "images:process" }
func (*ProcessImages) Description() string {
	return "Make smaller sizes of product images, remove camera data such as location, and move them and your videos to your bucket if you have one"
}

func (*ProcessImages) Run(ctx context.Context, c *console.Console) error {
	if err := images.Check(ctx); err != nil {
		return err
	}

	failed := 0

	done, err := images.Process(ctx, func(done int, address string, failure error) error {
		if failure != nil {
			failed++
			c.Warnf("%s: %v", address, failure)
		} else if done%50 == 0 {
			c.Infof("%d images done.", done)
		}

		return nil
	})
	if err != nil {
		return err
	}

	c.Successf("Processed %d images. %d could not be processed.", done, failed)

	unmoved := 0

	moved, err := videos.Move(ctx, func(_ int, address string, failure error) error {
		if failure != nil {
			unmoved++
			c.Warnf("%s: %v", address, failure)
		}

		return nil
	})
	if err != nil {
		return err
	}

	if moved+unmoved > 0 {
		c.Successf("Moved %d videos. %d could not be moved.", moved, unmoved)
	}

	return nil
}
