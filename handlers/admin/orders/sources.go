package orders

import (
	"context"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

type source struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// sourcesFor lists where someone's orders can come from: this store, the
// systems that are set up, and those that left orders behind.
func sourcesFor(ctx context.Context) ([]source, error) {
	registry, within := module.From(ctx), access.From(ctx).Within(0)

	connected, err := model.Query[models.SyncConnection]().Where("connector", "<>", syncing.SlateConnector).WhereRaw(within).Pluck[string](ctx, "connector")
	if err != nil {
		return nil, err
	}

	selling, err := registry.OrderSources(ctx)
	if err != nil {
		return nil, err
	}

	known := []source{}
	for _, m := range registry.Modules() {
		known = append(known, source{m.Info().ID, m.Info().Name})
	}
	known = append(known, source{models.SourceImport, "Imported"})

	ids := make([]string, len(known))
	for i, s := range known {
		ids[i] = s.ID
	}

	used, err := db.Select[string](ctx, "select known.id from unnest(?::text[]) as known(id) where exists (select 1 from orders where source = known.id and "+within+")", ids)
	if err != nil {
		return nil, err
	}

	offered := slices.Concat(connected, selling, used)
	known = slices.DeleteFunc(known, func(s source) bool { return !slices.Contains(offered, s.ID) })

	return append([]source{{models.SourceOnline, "Online store"}}, known...), nil
}
