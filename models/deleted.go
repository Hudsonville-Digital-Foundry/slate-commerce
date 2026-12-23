package models

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Products, variants and locations stay in the database after they are deleted,
// because orders and the stock ledger refer to them. All variants of a deleted
// product are deleted too.

type Deletable interface {
	Product | Variant | Location
}

// Kept starts a query that leaves out what was deleted.
func Kept[T Deletable]() *model.Builder[T] {
	return model.Query[T]().WhereNull("deleted_at")
}

// Delete marks records as deleted.
func Delete[T Deletable](ctx context.Context, ids ...int64) error {
	_, err := Kept[T]().WhereIn("id", ids).Update(ctx, db.Values{"deleted_at": date.Now(ctx)})

	return err
}

// Relationships leave out what was deleted with these.

func (Product) NotDeleted(q *model.Builder[Product]) *model.Builder[Product] {
	return q.WhereNull("deleted_at")
}

func (Variant) NotDeleted(q *model.Builder[Variant]) *model.Builder[Variant] {
	return q.WhereNull("deleted_at")
}

// NotDeleted leaves out the stock of deleted variants and locations.
func (InventoryLevel) NotDeleted(q *model.Builder[InventoryLevel]) *model.Builder[InventoryLevel] {
	return q.WhereRaw(`variant_id in (select id from variants where deleted_at is null)
		and location_id in (select id from locations where deleted_at is null)`)
}
