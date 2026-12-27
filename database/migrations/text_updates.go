package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addTextUpdates is for texts that aren't marketing: about an order or a
// repair, and codes to sign in with.
func addTextUpdates(ctx context.Context) error {
	for _, table := range []string{"orders", "repairs"} {
		err := schema.Alter(ctx, table, func(table *schema.Blueprint) { table.String("text_phone").Default("") })
		if err != nil {
			return err
		}
	}

	err := schema.Alter(ctx, "customers", func(table *schema.Blueprint) { table.String("code_phone").Default("") })
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "text_settings", func(table *schema.Blueprint) {
		table.String("updates_number").Default("")
		table.Boolean("order_updates").Default(false)
		table.Boolean("repair_updates").Default(false)
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "text_messages", func(table *schema.Blueprint) { table.Boolean("updates").Default(false) })
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "text_consents", func(table *schema.Blueprint) { table.String("kind").Default("marketing") })
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "text_stops", func(table *schema.Blueprint) {
		table.ID()
		belongsToStore(table)
		table.String("phone")
		table.TimestampsTZ()
		table.Unique("store_id", "phone")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "text_codes", func(table *schema.Blueprint) {
		table.ID()
		table.String("owner").Unique()
		table.String("phone")
		table.String("hash")
		table.BigInteger("attempts").Default(0)
		table.TimestampTZ("expires_at")
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	// Until a store has a second number, STOP was about everything it sends...
	return run(ctx, `
		insert into text_stops (store_id, phone, created_at, updated_at)
		select store_id, phone, stopped_at, stopped_at from text_subscriptions where not granted and stopped_at is not null`)
}
