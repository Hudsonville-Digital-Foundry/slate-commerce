// Package syncs manages the connections to other systems, and shows what is
// happening between them.
package syncs

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

// The states of a connection, from the most to the least urgent.
const (
	stateSetup    = "setup"
	stateFailing  = "failing"
	statePaused   = "paused"
	stateReading  = "reading"
	stateHeld     = "held"
	stateWatching = "watching"
	stateLive     = "live"
)

type connectionRow struct {
	models.SyncConnection
	System  string           `json:"system"`
	Traits  connector.Traits `json:"traits"`
	State   string           `json:"state"`
	Waiting syncing.Waiting  `json:"waiting"`
	// Running is the job that is going on right now.
	Running  *models.SyncJob `json:"running"`
	Products int             `json:"products"`
	Refused  int             `json:"refused"`
	Unmapped int             `json:"unmapped"`
	// Orders counts those that were copied from here.
	Orders int `json:"orders"`
}

func state(c models.SyncConnection) string {
	switch {
	case c.Account == "":
		return stateSetup
	case !c.Enabled:
		return statePaused
	case c.Failures > 0:
		return stateFailing
	case c.FirstReadAt == nil:
		return stateReading
	case !c.Writes():
		return stateWatching
	case c.Held:
		return stateHeld
	default:
		return stateLive
	}
}

func describe(ctx context.Context, connections ...models.SyncConnection) ([]connectionRow, error) {
	type total struct{ Products, Refused, Unmapped, Orders int }

	rows := make([]connectionRow, len(connections))
	for i, c := range connections {
		info, found, ok := module.From(ctx).Connector(c.Connector)

		row := connectionRow{SyncConnection: c, State: state(c), System: c.Connector}
		if ok {
			row.System, row.Traits = info.Name, found.Traits()
		}

		var err error
		if row.Waiting, err = syncing.WaitingFor(ctx, c); err != nil {
			return nil, err
		}

		counted, err := db.SelectOne[total](ctx, `select
			(select count(*) from sync_records where sync_connection_id = ? and sync_variant_id is null and external_id is not null and not missing) as products,
			(select count(distinct sync_product_id) from sync_records where sync_connection_id = ? and error <> '')
				+ (select count(*) from sync_levels l join sync_records r on r.id = l.sync_record_id where r.sync_connection_id = ? and l.error <> '') as refused,
			(select count(*) from sync_locations where sync_connection_id = ? and sync_place_id is null) as unmapped,
			(select count(*) from orders where sync_connection_id = ?) as orders`, c.ID, c.ID, c.ID, c.ID, c.ID)
		if err != nil {
			return nil, err
		}
		row.Products, row.Refused, row.Unmapped, row.Orders = counted.Products, counted.Refused, counted.Unmapped, counted.Orders

		running, err := model.Query[models.SyncJob]().WhereEq("sync_connection_id", c.ID).WhereEq("status", models.SyncRunning).First(ctx)
		if err == nil {
			row.Running = &running
		} else if !db.IsNotFound(err) {
			return nil, err
		}

		rows[i] = row
	}

	return rows, nil
}

// attention is something that a person has to look at.
type attention struct {
	ProductID    int64  `json:"product_id"`
	ConnectionID int64  `json:"connection_id"`
	Title        string `json:"title"`
	Message      string `json:"message"`
}

func needsAttention(ctx context.Context) ([]attention, error) {
	return db.Select[attention](ctx, `
		select product_id, connection_id, coalesce(nullif(p.fields->>'title', ''), 'Untitled') as title, message from (
			select sync_product_id as product_id, sync_connection_id as connection_id, error as message, updated_at from sync_records where error <> ''
			union select sync_product_id, sync_connection_id, note, updated_at from sync_records where note <> '' and unclear = '' and not missing
			union select r.sync_product_id, r.sync_connection_id, 'Stock: ' || l.error, l.updated_at
				from sync_levels l join sync_records r on r.id = l.sync_record_id where l.error <> ''
		) found join sync_products p on p.id = found.product_id
		group by 1, 2, 3, 4 order by max(found.updated_at) desc, 1 limit 25`)
}

func Index(r *web.Request) *web.Response {
	connections, err := model.Query[models.SyncConnection]().OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	rows, err := describe(r, connections...)
	if err != nil {
		return web.Fail(err)
	}

	jobs, err := model.Query[models.SyncJob]().OrderByDesc("id").Limit(8).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	issues, err := needsAttention(r)
	if err != nil {
		return web.Fail(err)
	}

	ruled, err := model.Query[models.SyncRule]().WhereNe("mode", models.SyncOff).Count(r)
	if err != nil {
		return web.Fail(err)
	}

	advice, err := syncing.Advise(r, nil)
	if err != nil {
		return web.Fail(err)
	}

	warnings := 0
	for _, a := range advice {
		if a.Warning {
			warnings++
		}
	}

	unclear, err := syncing.CountUnclear(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Sync/Index", inertia.Props{
		"connections": rows, "jobs": jobs, "attention": issues, "rules": ruled, "warnings": warnings, "unclear": unclear,
	})
}
