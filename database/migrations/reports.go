package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createReportTables(ctx context.Context) error {
	err := schema.Create(ctx, "reports", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("name")
		table.Text("description").Default("")
		table.Boolean("shared").Default(false)
		table.String("chart").Default("table")
		table.JSONB("question")
		table.String("time_zone").Default("UTC")
		table.TimestampsTZ()
		table.Index("user_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "dashboards", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("name")
		table.Boolean("shared").Default(false)
		table.TimestampsTZ()
		table.Index("user_id")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "dashboard_tiles", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("dashboard_id").Constrained().CascadeOnDelete()
		table.ForeignID("report_id").Constrained().CascadeOnDelete()
		table.Integer("position").Default(0)
		table.Integer("width").Default(2)
		table.TimestampsTZ()
		table.Index("dashboard_id")
		table.Index("report_id")
		table.Check("dashboard_tiles_width_check", "width between 1 and 4")
	})
}
