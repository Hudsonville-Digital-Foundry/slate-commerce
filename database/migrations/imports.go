package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addProgressToImportsTable(ctx context.Context) error {
	return schema.Alter(ctx, "imports", func(table *schema.Blueprint) {
		table.String("status").Default("finished")
		table.String("step").Default("")
		table.Text("error").Default("")
		table.JSONB("parts").Default("[]")
		table.Text("credentials").Nullable()
		table.Integer("attempts").Default(0)
		table.Timestamp("seen_at").Nullable()
		table.Check("imports_status_check", "status in ('waiting', 'running', 'finished', 'failed')")
	})
}
