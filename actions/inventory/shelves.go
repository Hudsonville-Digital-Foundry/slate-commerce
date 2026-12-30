package inventory

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Part is what one unit of something takes from the shelves. Most things take
// one of themselves, and a bundle takes what is in it.
type Part struct {
	VariantID int64
	Quantity  int64
}

// First puts what takes the most from the shelves first. A bundle needs
// everything at one location, so it chooses before the rest.
func First(a, b []Part) int { return cmp.Compare(units(b), units(a)) }

func units(parts []Part) (units int64) {
	for _, p := range parts {
		units += p.Quantity
	}

	return units
}

// Contents returns what is in the bundles among the variants, by bundle.
func Contents(ctx context.Context, variantIDs []int64) (map[int64][]models.BundleItem, error) {
	items, err := model.Query[models.BundleItem]().WhereIn("bundle_id", variantIDs).With("variant.product").
		OrderBy("position").OrderBy("id").Get(ctx)

	contents := map[int64][]models.BundleItem{}
	for _, item := range items {
		contents[item.BundleID] = append(contents[item.BundleID], item)
	}

	return contents, err
}

// Bundled returns which of the variants are bundles. Their stock can't be
// changed, because it is the stock of what is in them.
func Bundled(ctx context.Context, variantIDs ...int64) ([]int64, error) {
	return db.Select[int64](ctx, "select distinct bundle_id from bundle_items where bundle_id = any(?) order by bundle_id", variantIDs)
}

// Unpack turns a movement of a bundle, which another system reports, into
// movements of what is in it. That system doesn't know that they moved, so they
// don't come from there. Any other movement stays as it is.
func Unpack(m Movement, contents []models.BundleItem) []Movement {
	if len(contents) == 0 {
		return []Movement{m}
	}

	movements := make([]Movement, len(contents))
	for i, c := range contents {
		movements[i] = m
		movements[i].VariantID, movements[i].OnHand, movements[i].Committed = c.VariantID, m.OnHand*c.Quantity, m.Committed*c.Quantity
		movements[i].Source, movements[i].Key = SourceSlate, fmt.Sprintf("%s:%d", m.Key, c.VariantID)
	}

	return movements
}

func IsBundle(ctx context.Context, variantID int64) (bool, error) {
	bundled, err := Bundled(ctx, variantID)

	return len(bundled) > 0, err
}

// Shelves is what can be sold online, by location. Taking something leaves less
// for the next.
type Shelves struct {
	tracked map[int64]bool
	// made has those of the tracked variants that are made once they run out.
	made   map[int64]bool
	places []int64
	left   map[Spot]int64
}

// Spot is a variant at a location.
type Spot struct{ VariantID, LocationID int64 }

// Taken is units of a variant from one location.
type Taken struct {
	Spot
	Quantity int64
}

// Look finds the stock of variants, and of what is in the bundles among them.
func Look(ctx context.Context, variantIDs []int64) (*Shelves, error) {
	return look(ctx, variantIDs, "")
}

func look(ctx context.Context, variantIDs []int64, locking string) (*Shelves, error) {
	s := &Shelves{tracked: map[int64]bool{}, made: map[int64]bool{}, left: map[Spot]int64{}}

	// What is in a bundle can't be deleted, but a version that doesn't know
	// bundles may still have done it...
	type counted struct {
		ID          int64
		MadeToOrder bool
	}

	found, err := db.Select[counted](ctx, `
		select id, made_to_order from variants v where id = any(?) and track_inventory
			and (deleted_at is null or exists (select 1 from bundle_items b where b.variant_id = v.id))`, variantIDs)
	if err != nil {
		return nil, err
	}

	tracked := make([]int64, len(found))
	for i, v := range found {
		tracked[i], s.tracked[v.ID], s.made[v.ID] = v.ID, true, v.MadeToOrder
	}

	if s.places, err = models.Kept[models.Location]().WhereEq("sells_online", true).OrderBy("position").OrderBy("id").Pluck[int64](ctx, "id"); err != nil {
		return nil, err
	}

	levels, err := db.Select[models.InventoryLevel](ctx, `
		select * from inventory_levels where variant_id = any(?) and location_id = any(?) order by variant_id, location_id`+locking, tracked, s.places)
	if err != nil {
		return nil, err
	}

	for _, l := range levels {
		s.left[Spot{l.VariantID, l.LocationID}] = max(l.Available(), 0)
	}

	return s, nil
}

// Put adds units that are held for whoever is asking.
func (s *Shelves) Put(at Spot, quantity int64) {
	if s.tracked[at.VariantID] && slices.Contains(s.places, at.LocationID) {
		s.left[at] += quantity
	}
}

// MadeToOrder reports whether any of the parts is made once it runs out.
func (s *Shelves) MadeToOrder(parts []Part) bool {
	return slices.ContainsFunc(parts, func(p Part) bool { return s.made[p.VariantID] })
}

// split leaves out the parts that nobody counts. Those that can be made don't
// limit how many can be sold.
func (s *Shelves) split(parts []Part) (limited, made []Part) {
	for _, p := range parts {
		switch {
		case s.made[p.VariantID]:
			made = append(made, p)
		case s.tracked[p.VariantID]:
			limited = append(limited, p)
		}
	}

	return limited, made
}

// at is how many can be put together from the parts at one location, up to some
// units. A bundle is never put together from two.
func (s *Shelves) at(locationID int64, parts []Part, most int64) int64 {
	for _, p := range parts {
		most = min(most, s.left[Spot{p.VariantID, locationID}]/p.Quantity)
	}

	return most
}

// Most is how many can be sold of the parts, and whether there is a limit.
func (s *Shelves) Most(parts []Part) (most int64, limited bool) {
	counted, _ := s.split(parts)
	if len(counted) == 0 {
		return 0, false
	}

	for _, id := range s.places {
		most += s.at(id, counted, math.MaxInt64)
	}

	return most, true
}

// Take takes the parts of some units. It reports for how many units something
// has to be made, and how many units there weren't.
func (s *Shelves) Take(parts []Part, quantity int64) (taken []Taken, made, short int64) {
	limited, makeable := s.split(parts)
	counted := slices.Concat(limited, makeable)
	if len(counted) == 0 {
		return nil, 0, 0
	}

	takes := map[int64]int64{}
	take := func(at Spot, quantity int64) {
		if quantity <= 0 {
			return
		}

		s.left[at] -= quantity
		takes[at.VariantID] += quantity
		if i := slices.IndexFunc(taken, func(t Taken) bool { return t.Spot == at }); i >= 0 {
			taken[i].Quantity += quantity
		} else {
			taken = append(taken, Taken{at, quantity})
		}
	}

	// What is complete at one location goes first...
	left := quantity
	for _, id := range s.places {
		units := s.at(id, counted, left)
		for _, p := range counted {
			take(Spot{p.VariantID, id}, units*p.Quantity)
		}
		left -= units
	}

	// Then whatever there is, and the rest is made. Without a part that limits
	// it, that can come from anywhere.
	for _, id := range s.places {
		units := left
		if len(limited) > 0 {
			units = s.at(id, limited, left)
			left -= units
			// No location has a complete one anymore, so each of these waits.
			made += units
		}

		for _, p := range limited {
			take(Spot{p.VariantID, id}, units*p.Quantity)
		}
		for _, p := range makeable {
			needed := units * p.Quantity
			if len(limited) == 0 {
				needed = quantity*p.Quantity - takes[p.VariantID]
			}
			at := Spot{p.VariantID, id}
			take(at, min(needed, s.left[at]))
		}
	}

	if len(limited) > 0 {
		return taken, made, left
	}
	for _, p := range makeable {
		missing := quantity*p.Quantity - takes[p.VariantID]
		made = max(made, (missing+p.Quantity-1)/p.Quantity)
	}

	return taken, made, 0
}
