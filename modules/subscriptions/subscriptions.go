// Package subscriptions switches on products that customers get again and again.
package subscriptions

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/plans"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/subscriptions"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
)

const ID = plans.Module

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          ID,
		Name:        "Subscriptions",
		Description: "Sell products that customers get every week, every month, or as often as you like, and charge their card each time.",
		Settings: []module.Setting{
			{
				Key: "notice_days", Label: "Days to email customers ahead", Kind: module.Select, Options: []string{"1", "2", "3", "5", "7", "14"}, Default: "3",
				Help: "They hear what's coming, what it costs, and how to change it. For yearly plans it's at least 20 days. " +
					"Plans that repeat within two weeks don't get this email.",
			},
		},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Desk(ID)
	app.Subscribe(start, outbox.OrderPaid)
	app.Every(5*time.Minute, "renew", renew)
	app.Every(time.Hour, "announce", announce)

	return nil
}

func start(ctx context.Context, event outbox.Event) error {
	var order struct {
		ID int64 `json:"order_id"`
	}
	if err := json.Unmarshal(event.Data, &order); err != nil {
		return err
	}

	return subscriptions.Start(ctx, order.ID)
}

func renew(ctx context.Context) error {
	// A new card may be what an order waits for...
	return errors.Join(subscriptions.CatchCards(ctx), subscriptions.RenewDue(ctx))
}

func announce(ctx context.Context) error {
	settings, err := module.Load(ctx, ID)
	if err != nil {
		return err
	}

	days, err := strconv.Atoi(settings["notice_days"])
	if err != nil {
		return err
	}

	return subscriptions.AnnounceUpcoming(ctx, days)
}
