package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCardTables(ctx context.Context) error {
	err := schema.Create(ctx, "cards", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("product_id").Unique().Constrained().RestrictOnDelete()
		table.String("game")
		table.String("game_name")
		table.String("set_code").Default("")
		table.String("set_name").Default("")
		table.String("number").Default("")
		table.String("name")
		table.String("rarity").Default("")
		table.String("language").Default("en")
		table.String("source")
		table.String("source_id")
		table.Text("match_key").Default("")
		table.String("tcgplayer_id").Default("")
		table.String("scryfall_id").Default("")
		table.String("justtcg_id").Default("")
		table.TimestampTZ("price_checked_at").Nullable()
		table.TimestampsTZ()
		table.Unique("source", "source_id", "language")
		table.Index("match_key")
		table.Index("game", "set_name")
		table.Index("price_checked_at")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "card_variants", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("card_id").Constrained().RestrictOnDelete()
		table.ForeignID("variant_id").Unique().Constrained().RestrictOnDelete()
		table.String("condition").Default("")
		table.String("finish")
		table.String("grader").Default("")
		table.String("grade").Default("")
		table.String("cert_number").Default("")
		table.String("tcgplayer_sku").Default("")
		table.BigInteger("market_price").Nullable()
		table.TimestampTZ("market_priced_at").Nullable()
		table.Boolean("follows_market").Default(false)
		table.BigInteger("applied_price").Nullable()
		table.BigInteger("proposed_price").Nullable()
		table.Boolean("stale").Default(false)
		table.TimestampsTZ()
		table.Index("card_id")
		table.Check("card_variants_condition_check", "condition in ('', 'nm', 'lp', 'mp', 'hp', 'dmg') and (condition = '') = (grader <> '')")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "card_pricing", func(table *schema.Blueprint) {
		table.ID()
		table.Integer("percent").Default(100)
		table.BigInteger("minimum_price").Default(25)
		table.String("rounding").Default("exact")
		table.Integer("cash_percent").Default(50)
		table.Integer("credit_percent").Default(65)
		table.JSONB("offer_rules").Default("[]")
		table.Integer("lightly_played_percent").Default(85)
		table.Integer("moderately_played_percent").Default(70)
		table.Integer("heavily_played_percent").Default(50)
		table.Integer("damaged_percent").Default(35)
		table.Integer("hold_percent").Default(50)
		table.Text("problem").Default("")
		table.TimestampTZ("paused_until").Nullable()
		table.TimestampsTZ()
	})
	if err != nil {
		return err
	}

	return run(ctx,
		"create index card_variants_stale_index on card_variants (id) where stale",
		"insert into card_pricing (created_at, updated_at) values (now(), now())",
	)
}
