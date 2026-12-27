// Package consignment switches on selling things for their owners.
package consignment

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/consignment"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
)

const ID = "consignment"

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          ID,
		Name:        "Consignment",
		Description: "Sell things for customers, and pay them their part once something is sold.",
		Industries:  []module.Industry{module.Games, module.Secondhand},
		Settings: []module.Setting{
			{
				Key: "owner_percent", Label: "The owner's part, in percent", Kind: module.Text, Required: true, Default: "60",
				Help: "What the owner gets of the price before tax. A new agreement starts with this, and you can change it for each item.",
			},
			{
				Key: "sale_days", Label: "Days on sale", Kind: module.Text, Required: true, Default: "90",
				Help: "After this many days you extend the agreement, or give back what wasn't sold.",
			},
			{
				Key: "waiting_days", Label: "Days before you pay the owner", Kind: module.Text, Required: true, Default: "14",
				Help: "Counted from the sale, so that a buyer can still return the item. You can change it for each agreement.",
			},
		},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Desk(ID)
	app.Subscribe(reconcile, outbox.OrderPaid, outbox.OrderRefunded, outbox.OrderCanceled)
	app.Every(5*time.Minute, "sales", consignment.CatchUp)

	return nil
}

func (Module) Check(_ context.Context, settings module.Settings) error {
	for key, least := range map[string]int64{"sale_days": 1, "waiting_days": 0} {
		if days, err := strconv.ParseInt(settings[key], 10, 64); err != nil || days < least || days > 365 {
			return &module.Problem{Key: key, Message: "Enter a whole number of days, up to 365."}
		}
	}

	return settings.CheckPercentages("owner_percent")
}

func reconcile(ctx context.Context, event outbox.Event) error {
	var order struct {
		ID int64 `json:"order_id"`
	}
	if err := json.Unmarshal(event.Data, &order); err != nil {
		return err
	}

	return consignment.Reconcile(ctx, order.ID)
}
