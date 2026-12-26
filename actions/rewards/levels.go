package rewards

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Standing is where a customer is in the levels. Level is nil below the first
// one, and Next on the last one.
type Standing struct {
	Spent int64               `json:"spent"`
	Level *models.RewardLevel `json:"level"`
	Next  *models.RewardLevel `json:"next"`
}

// Levels lists them from low to high.
func Levels(ctx context.Context) ([]models.RewardLevel, error) {
	return model.Query[models.RewardLevel]().WhereEq("store_id", store.From(ctx).ID).OrderBy("spend").OrderBy("id").Get(ctx)
}

// StandingOf returns nil when the store has no levels.
func StandingOf(ctx context.Context, program *models.RewardProgram, customerID int64) (*Standing, error) {
	return standing(ctx, program, customerID, date.Now(ctx))
}

func standing(ctx context.Context, program *models.RewardProgram, customerID int64, before time.Time) (*Standing, error) {
	levels, err := Levels(ctx)
	if err != nil || len(levels) == 0 || program == nil {
		return nil, err
	}

	since := time.Time{}
	if program.LevelMonths > 0 {
		since = before.AddDate(0, -int(program.LevelMonths), 0)
	}

	// Orders from before the program count too, also those that were imported...
	spent, err := db.SelectOne[int64](ctx, `
		select coalesce(sum(round((total - tax_total - shipping_total + case when taxes_included then coalesce((
			select sum(t.amount) from tax_lines t where t.order_id = orders.id and t.order_item_id is null
		), 0) else 0 end)::numeric * (total - refunded_total) / total)), 0)::bigint
		from orders where store_id = ? and customer_id = ? and currency = ? and total <> 0 and status <> 'canceled'
			and payment_status in ('paid', 'partially_refunded') and placed_at < ? and placed_at >= ?
			and (sync_connection_id is null or not ?::jsonb @> to_jsonb(sync_connection_id))`,
		store.From(ctx).ID, customerID, store.From(ctx).Currency, before, since, program.SkippedConnections)
	if err != nil {
		return nil, err
	}

	s := &Standing{Spent: spent}
	for i := range levels {
		if levels[i].Spend > spent {
			s.Next = &levels[i]

			break
		}
		s.Level = &levels[i]
	}

	return s, nil
}

// rateFor is what an order earns by, at the level that its customer had when
// they placed it.
func rateFor(ctx context.Context, program *models.RewardProgram, order models.Order) (int64, error) {
	if order.CustomerID == nil {
		return program.RateMilli, nil
	}

	s, err := standing(ctx, program, *order.CustomerID, order.PlacedAt)
	if err != nil || s == nil || s.Level == nil {
		return program.RateMilli, err
	}

	return program.RateMilli * s.Level.MultiplierMilli / 1000, nil
}
