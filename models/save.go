package models

import (
	"context"

	"go.laravel.com/model"
)

// Save updates the record with the given ID, or creates it when the ID is
// zero. Forms use it when adding and editing work the same way.
func Save[T any](ctx context.Context, id int64, m *T) error {
	if id == 0 {
		return model.Create(ctx, m)
	}

	return model.Save(ctx, m)
}
