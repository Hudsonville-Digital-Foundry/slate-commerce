package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createReportEmailsTable(ctx context.Context) error {
	return schema.Create(ctx, "report_emails", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("report_id").Nullable().Constrained().CascadeOnDelete()
		table.ForeignID("dashboard_id").Nullable().Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("store_id").Nullable().Constrained().CascadeOnDelete()
		table.JSONB("staff_ids").Default("[]")
		table.JSONB("addresses").Default("[]")
		table.String("period").Default("")
		table.String("every")
		table.Integer("day").Default(1)
		table.Integer("hour")
		table.String("time_zone")
		table.TimestampTZ("next_at").Nullable()
		table.TimestampTZ("last_sent_at").Nullable()
		table.String("stopped").Default("")
		table.TimestampsTZ()
		table.Index("report_id")
		table.Index("dashboard_id")
		table.Index("user_id")
		table.Index("next_at")
	})
}
