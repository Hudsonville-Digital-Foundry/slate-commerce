package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addNoteToSiteReleases(ctx context.Context) error {
	return schema.Alter(ctx, "site_releases", func(table *schema.Blueprint) {
		table.String("note").Default("")
	})
}
