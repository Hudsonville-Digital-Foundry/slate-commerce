package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPrintTables(ctx context.Context) error {
	err := schema.Create(ctx, "print_files", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("variant_id").Constrained().RestrictOnDelete()
		table.BigInteger("file_id")
		table.String("file_name")
		table.BigInteger("plate").Default(0)
		table.String("plate_name").Default("")
		table.String("printer").Default("")
		table.BigInteger("makes").Default(1)
		table.BigInteger("needs").Default(1)
		table.TimestampsTZ()
		table.Unique("variant_id", "file_id", "plate")
		table.Check("print_files_amounts_check", "makes > 0 and needs > 0 and plate >= 0")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "print_jobs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("order_id").Constrained().CascadeOnDelete()
		table.ForeignID("order_item_id").Constrained().CascadeOnDelete()
		table.ForeignID("print_file_id").Nullable().Constrained().NullOnDelete()
		table.String("ref").Unique()
		table.BigInteger("batch_id").Nullable()
		table.String("status").Default("waiting").Index()
		table.Text("problem").Default("")
		table.BigInteger("file_id")
		table.String("file_name")
		table.BigInteger("plate").Default(0)
		table.String("plate_name").Default("")
		table.String("printer").Default("")
		table.BigInteger("prints")
		table.BigInteger("earlier").Default(0)
		table.BigInteger("printing").Default(0)
		table.BigInteger("printed").Default(0)
		table.TimestampsTZ()
		table.Index("order_id")
		table.Unique("order_item_id", "print_file_id")
		table.Index("print_file_id")
		table.Check("print_jobs_amounts_check", "prints > 0 and earlier >= 0 and printing >= 0 and printed >= 0")
	})
}

// addServicesToPrints lets something else than Bambuddy print, too.
func addServicesToPrints(ctx context.Context) error {
	err := schema.Alter(ctx, "print_files", func(table *schema.Blueprint) {
		table.String("service").Default("bambuddy")
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "print_jobs", func(table *schema.Blueprint) {
		table.String("service").Default("bambuddy")
		table.String("remote_order").Default("").Index()
		table.String("remote_item").Default("")
	})
}
