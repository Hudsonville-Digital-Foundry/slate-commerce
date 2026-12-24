package syncing

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// UpdateLocations asks a connection for its locations. New ones are matched
// with places where there is no doubt. As long as no other system has any, each
// of them is a place of its own.
func UpdateLocations(ctx context.Context, connectionID int64, client connector.Client) error {
	found, err := client.Locations(ctx)
	if err != nil {
		return err
	}

	return changing(ctx, nil, func(ctx context.Context, e *engine) error {
		existing, err := model.Query[models.SyncLocation]().WhereEq("sync_connection_id", connectionID).Get(ctx)
		if err != nil {
			return err
		}

		places, err := model.Query[models.SyncPlace]().OrderBy("id").Get(ctx)
		if err != nil {
			return err
		}

		first := len(places) == 0
		if e.traits[connectionID].Lists {
			// A marketplace sells from places that the other systems have, so it
			// waits for theirs...
			if first {
				return nil
			}
		} else if !first && e.connections[connectionID].Connector != SlateConnector {
			marketplaces := []int64{}
			for id, traits := range e.traits {
				if traits.Lists {
					marketplaces = append(marketplaces, id)
				}
			}

			others, err := db.SelectOne[int](ctx, `
				select count(*) from sync_locations l join sync_connections c on c.id = l.sync_connection_id
				where l.sync_place_id is not null and c.connector <> ? and c.id <> ? and c.id <> all(?)`,
				SlateConnector, connectionID, marketplaces)
			if err != nil {
				return err
			}
			first = others == 0
		}

		taken := map[int64]bool{}
		for _, l := range existing {
			taken[value64(l.SyncPlaceID)] = true
		}

		for _, l := range found {
			at := slices.IndexFunc(existing, func(e models.SyncLocation) bool { return e.ExternalID == l.ID })
			if at >= 0 {
				if err := model.Update(ctx, &existing[at], db.Values{"name": l.Name}); err != nil {
					return err
				}

				continue
			}

			location := models.SyncLocation{SyncConnectionID: connectionID, ExternalID: l.ID, Name: l.Name}

			for _, place := range places {
				only := len(places) == 1 && len(found) == 1
				if !taken[place.ID] && (only || sameName(place.Name, l.Name)) {
					location.SyncPlaceID = &place.ID
					taken[place.ID] = true

					break
				}
			}

			if location.SyncPlaceID == nil && first {
				place := models.SyncPlace{Name: l.Name}
				if err := model.Create(ctx, &place); err != nil {
					return err
				}

				location.SyncPlaceID = &place.ID
			}

			if err := model.Create(ctx, &location); err != nil {
				return err
			}
		}

		return e.offerPlaces(ctx)
	})
}

func sameName(a, b string) bool { return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) }

// unusedLocation is what the only location of a new store is called.
const unusedLocation = "Main location"

// offerPlaces gives Slate a location for each new place, if it may add
// products too. A place is only offered once, so that staff can decide
// otherwise.
func (e *engine) offerPlaces(ctx context.Context) error {
	var slate models.SyncConnection
	for _, c := range e.connections {
		if c.Connector == SlateConnector {
			slate = c
		}
	}

	if !slate.Enabled || !slate.Sends || !slate.Creates {
		return nil
	}

	places, err := model.Query[models.SyncPlace]().WhereEq("offered", false).
		WhereRaw("not exists (select 1 from sync_locations l where l.sync_place_id = sync_places.id and l.sync_connection_id = ?)", slate.ID).
		OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	if _, err := model.Query[models.SyncPlace]().WhereEq("offered", false).Update(ctx, db.Values{"offered": true}); err != nil {
		return err
	}

	// Slate's own stock may be the same units that the other system counts, so
	// adding them up would double it...
	stocked, err := db.SelectOne[bool](ctx, `
		select exists (select 1 from inventory_levels l join variants v on v.id = l.variant_id where l.on_hand <> 0 and v.deleted_at is null)`)
	if err != nil || stocked || len(places) == 0 {
		return err
	}

	locations, err := models.Kept[models.Location]().OrderBy("position").OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	for _, place := range places {
		at := slices.IndexFunc(locations, func(l models.Location) bool { return sameName(l.Name, place.Name) })

		switch {
		case at >= 0:
		case len(locations) == 1 && locations[0].Name == unusedLocation:
			at = 0
			if err := model.Update(ctx, &locations[0], db.Values{"name": place.Name}); err != nil {
				return err
			}
		default:
			at = len(locations)
			locations = append(locations, models.Location{Name: place.Name, SellsOnline: true, Position: at})
			if err := model.Create(ctx, &locations[at]); err != nil {
				return err
			}
		}

		externalID := strconv.FormatInt(locations[at].ID, 10)
		if _, err := model.Query[models.SyncLocation]().WhereEq("sync_connection_id", slate.ID).WhereEq("external_id", externalID).Delete(ctx); err != nil {
			return err
		}

		location := models.SyncLocation{SyncConnectionID: slate.ID, ExternalID: externalID, Name: place.Name, SyncPlaceID: &place.ID}
		if err := model.Create(ctx, &location); err != nil {
			return err
		}
	}

	if err := dropUnusedPlaces(ctx); err != nil {
		return err
	}

	return e.settleStock(ctx, nil)
}

func dropUnusedPlaces(ctx context.Context) error {
	_, err := db.Exec(ctx, "delete from sync_places p where not exists (select 1 from sync_locations o where o.sync_place_id = p.id)")

	return err
}
