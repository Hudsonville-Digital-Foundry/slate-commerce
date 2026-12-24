package commands

import (
	"context"

	"go.laravel.com/console"

	"github.com/hudsonville-digital-foundry/slate-commerce/pause"
)

// Pause is for a copy of a store that wasn't made with ./slate restore, which
// pauses by itself.
type Pause struct{}

func (*Pause) Name() string { return "pause" }
func (*Pause) Description() string {
	return "Stop everything that reaches other services: sync, emails, texts, posts, payments, and background work"
}

func (*Pause) Run(ctx context.Context, c *console.Console) error {
	if err := pause.Start(ctx); err != nil {
		return err
	}

	c.Success("The store is paused. To switch everything on again, run ./slate resume.")

	return nil
}

type Resume struct{}

func (*Resume) Name() string { return "resume" }
func (*Resume) Description() string {
	return "Switch everything on again in a paused store, such as a restored one that replaces the original"
}

func (*Resume) Run(ctx context.Context, c *console.Console) error {
	if err := pause.End(ctx); err != nil {
		return err
	}

	c.Success("Everything is on. Slate is catching up with what was waiting.")

	return nil
}
