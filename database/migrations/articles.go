package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createArticleTables(ctx context.Context) error {
	err := schema.Create(ctx, "articles", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("store_id").Default(1)
		table.String("kind")
		table.String("handle").Nullable()
		// The public only ever gets the published revision. Without one, an
		// article is for staff alone...
		table.BigInteger("current_revision_id").Nullable()
		table.BigInteger("published_revision_id").Nullable()
		table.TimestampTZ("published_at").Nullable()
		// Whether other systems were told that it is public...
		table.Boolean("announced").Default(false)
		table.TimestampsTZ()
		table.Unique("store_id", "kind", "handle")
		table.Index("current_revision_id")
		table.Index("published_revision_id")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "article_revisions", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("article_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
		table.String("title")
		table.Text("body").Default("")
		table.Text("summary").Default("")
		table.String("author").Default("")
		table.JSONB("tags").Default("[]")
		table.Text("image_url").Default("")
		table.Text("image_alt").Default("")
		table.Text("seo_title").Default("")
		table.Text("seo_description").Default("")
		table.TimestampsTZ()
		table.Index("article_id")
		table.Index("user_id")
	})
	if err != nil {
		return err
	}

	return run(ctx,
		"alter table articles add constraint articles_current_revision_id_foreign foreign key (current_revision_id) references article_revisions (id) on delete set null",
		"alter table articles add constraint articles_published_revision_id_foreign foreign key (published_revision_id) references article_revisions (id) on delete set null",
		"create index articles_unannounced_index on articles (published_at) where published_revision_id is not null and not announced",
	)
}

func addStoreToArticles(ctx context.Context) error {
	return run(ctx, "alter table articles add constraint articles_store_id_foreign foreign key (store_id) references stores (id) on delete restrict")
}
