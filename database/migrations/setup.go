package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createSetupWaiversTable is for the steps of the setup that Slate shouldn't
// wait for, because someone took care of them.
func createSetupWaiversTable(ctx context.Context) error {
	return schema.Create(ctx, "setup_waivers", func(table *schema.Blueprint) {
		table.ID()
		// These shouldn't keep an empty store from being deleted...
		table.ForeignID("store_id").Constrained().CascadeOnDelete()
		table.String("step")
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.TimestampsTZ()
		table.Unique("store_id", "step")
	})
}
