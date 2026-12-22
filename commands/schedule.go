package commands

import (
	"context"

	"go.laravel.com/schedule"
)

// Schedule is empty because Slate's recurring work runs in Ticks.
func Schedule(context.Context, *schedule.Schedule) {}
