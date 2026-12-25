package events

import (
	"context"
	"encoding/json"

	laravel "go.laravel.com"

	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
)

// Package makes bookings follow the orders that pay for them.
type Package struct{}

func (Package) Register(app *laravel.Registrar) error {
	laravel.Builder[outbox.Registry](app).Subscribe(outbox.Subscriber{
		Name:   "tickets",
		Topics: []string{outbox.OrderPaid, outbox.OrderRefunded, outbox.OrderCanceled},
		Handle: func(ctx context.Context, event outbox.Event) error {
			var order struct {
				ID int64 `json:"order_id"`
			}
			if err := json.Unmarshal(event.Data, &order); err != nil {
				return err
			}

			return Reconcile(ctx, order.ID)
		},
	})

	return nil
}
