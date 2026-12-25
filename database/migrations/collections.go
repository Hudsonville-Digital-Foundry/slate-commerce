package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addRulesToCollections(ctx context.Context) error {
	err := schema.Alter(ctx, "collections", func(table *schema.Blueprint) {
		// What a product has to be like to belong here. Without rules, a
		// collection only has the products that staff picked...
		table.JSONB("rules").Default("[]")
		table.Boolean("any_rule").Default(false)
		table.String("sort").Default("newest")
		table.Text("image_url").Default("")
		table.Text("image_alt").Default("")
		table.ForeignID("stored_image_id").Nullable().Constrained().NullOnDelete()
		table.String("seo_title").Default("")
		table.Text("seo_description").Default("")
		table.Index("stored_image_id")
	})
	if err != nil {
		return err
	}

	// "Video Games", "video games" and "video-games" are one tag to shoppers, as
	// they are in Shopify. The functions only use what PostgreSQL itself has, so
	// that a backup with the index in it can be restored...
	return run(ctx,
		`create function slate_tag_key(tag text) returns text language sql immutable parallel safe as $$
			select coalesce(nullif(trim(both '-' from regexp_replace(lower(tag), '[^[:alnum:]]+', '-', 'g')), ''), lower(tag))
		$$`,
		`create function slate_tag_keys(tags jsonb) returns text[] language sql immutable parallel safe as $$
			select array(
				select coalesce(nullif(trim(both '-' from regexp_replace(lower(tag), '[^[:alnum:]]+', '-', 'g')), ''), lower(tag))
				from jsonb_array_elements_text(case jsonb_typeof(tags) when 'array' then tags else '[]'::jsonb end) as tag
			)
		$$`,
		"create index products_tag_keys_index on products using gin (slate_tag_keys(tags))",
	)
}
