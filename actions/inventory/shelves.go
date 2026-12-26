package inventory

import (
	"cmp"
	"context"
	"fmt"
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
	places  []int64
	left    map[Spot]int64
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
	s := &Shelves{tracked: map[int64]bool{}, left: map[Spot]int64{}}

	// What is in a bundle can't be deleted, but a version that doesn't know
	// bundles may still have done it...
	tracked, err := db.Select[int64](ctx, `
		select id from variants v where id = any(?) and track_inventory
			and (deleted_at is null or exists (select 1 from bundle_items b where b.variant_id = v.id))`, variantIDs)
	if err != nil {
		return nil, err
	}

	for _, id := range tracked {
		s.tracked[id] = true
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

// counted leaves out the parts that nobody counts.
func (s *Shelves) counted(parts []Part) []Part {
	return slices.DeleteFunc(slices.Clone(parts), func(p Part) bool { return !s.tracked[p.VariantID] })
}

// at is how many can be made of the parts at one location. A bundle is never put
// together from two.
func (s *Shelves) at(locationID int64, parts []Part) int64 {
	most := int64(-1)
	for _, p := range parts {
		if n := s.left[Spot{p.VariantID, locationID}] / p.Quantity; most < 0 || n < most {
			most = n
		}
	}

	return most
}

// Most is how many can be made of the parts, and whether anybody counts them.
func (s *Shelves) Most(parts []Part) (most int64, tracked bool) {
	parts = s.counted(parts)
	if len(parts) == 0 {
		return 0, false
	}

	for _, id := range s.places {
		most += s.at(id, parts)
	}

	return most, true
}

// Take takes the parts of some units, and reports how many units there weren't.
func (s *Shelves) Take(parts []Part, quantity int64) (taken []Taken, short int64) {
	parts = s.counted(parts)
	if len(parts) == 0 {
		return nil, 0
	}

	for _, id := range s.places {
		units := min(quantity, s.at(id, parts))
		if units <= 0 {
			continue
		}

		for _, p := range parts {
			t := Taken{Spot{p.VariantID, id}, units * p.Quantity}
			s.left[t.Spot] -= t.Quantity
			taken = append(taken, t)
		}
		quantity -= units
	}

	return taken, quantity
}
