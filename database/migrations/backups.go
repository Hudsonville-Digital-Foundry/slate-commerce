package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createBackupTables is for backups of the whole installation, so all stores
// share them.
func createBackupTables(ctx context.Context) error {
	err := schema.Create(ctx, "backup_settings", func(table *schema.Blueprint) {
		table.ID()
		table.Boolean("enabled").Default(false)
		table.Integer("every_hours").Default(24)
		table.Integer("hour").Default(2)
		table.String("time_zone")
		table.Integer("keep").Default(14)
		table.TimestampTZ("next_at").Nullable()
		table.TimestampTZ("due_at").Nullable()
		table.TimestampTZ("told_at").Nullable()
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "backup_places", func(table *schema.Blueprint) {
		table.ID()
		table.String("folder").Default("")
		table.Integer("keep").Nullable()
		table.Text("settings")
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "backups", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.BigInteger("size")
		table.TimestampTZ("made_at").Index()
		table.Boolean("on_server").Default(true)
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "backup_copies", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("backup_id").Constrained().CascadeOnDelete()
		table.ForeignID("backup_place_id").Index().Constrained().CascadeOnDelete()
		table.String("status")
		table.BigInteger("sent").Default(0)
		table.Text("problem").Default("")
		table.TimestampsTZ()
		table.Unique("backup_id", "backup_place_id")
	})
}

func addBackupEncryption(ctx context.Context) error {
	err := schema.Create(ctx, "backup_keys", func(table *schema.Blueprint) {
		table.ID()
		table.Text("key")
		table.TimestampTZ("saved_at").Nullable()
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	for _, name := range []string{"backup_places", "backup_copies"} {
		err := schema.Alter(ctx, name, func(table *schema.Blueprint) {
			table.Boolean("encrypted").Default(false)
		})
		if err != nil {
			return err
		}
	}

	return nil
}
