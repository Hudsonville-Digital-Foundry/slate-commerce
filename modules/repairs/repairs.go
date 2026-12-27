// Package repairs switches on repairing customers' devices.
package repairs

import (
	"context"
	"encoding/json"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
)

const ID = "repairs"

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          ID,
		Name:        "Repairs",
		Description: "Take in devices, send estimates, and let customers approve and pay online.",
		Industries:  []module.Industry{module.Repairs, module.Games},
		Settings: []module.Setting{
			{Key: "tax_parts", Label: "Charge tax on parts", Kind: module.Toggle, Default: "true", Help: "You can change it for each line."},
			{
				Key: "tax_labor", Label: "Charge tax on labor", Kind: module.Toggle, Default: "false",
				Help: "This depends on your state. Ask your accountant when you aren't sure.",
			},
			{
				Key: "terms", Label: "Terms for customers", Kind: module.Text,
				Help: "Shown with the estimate, such as how long you keep a device that nobody picks up.",
			},
		},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Desk(ID)
	app.Subscribe(reconcile, outbox.OrderPaid, outbox.OrderRefunded, outbox.OrderCanceled)

	return nil
}

func reconcile(ctx context.Context, event outbox.Event) error {
	var order struct {
		ID int64 `json:"order_id"`
	}
	if err := json.Unmarshal(event.Data, &order); err != nil {
		return err
	}

	return repairs.Reconcile(ctx, order.ID)
}
