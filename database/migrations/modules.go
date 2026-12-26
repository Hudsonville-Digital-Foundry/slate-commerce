package migrations

import (
	"context"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

// switchOnModulesInUse keeps singles, events and wholesale in the menu of stores
// that use them already, from when they had no switch.
func switchOnModulesInUse(ctx context.Context) error {
	uses := []struct{ module, query string }{
		{"singles", "exists(select from cards) or exists(select from lots)"},
		{"events", "exists(select from events) or exists(select from wallet_accounts)"},
		{"wholesale", `exists(select from companies) or exists(select from price_lists) or exists(select from company_applications)
			or exists(select from wholesale_settings where takes_applications)`},
	}

	for _, use := range uses {
		used, err := db.SelectOne[struct{ Used bool }](ctx, "select "+use.query+" as used")
		if err != nil {
			return err
		}
		if !used.Used {
			continue
		}

		_, err = db.Exec(ctx, `insert into module_installs (module, enabled, settings, created_at, updated_at) values (?, true, ?, now(), now())`,
			use.module, crypt.NewEncrypted(map[string]string{}))
		if err != nil {
			return err
		}
	}

	return nil
}
