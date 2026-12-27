// Package tradeins switches on buying things from customers.
package tradeins

import (
	"context"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

const ID = "trade_ins"

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          ID,
		Name:        "Trade-ins",
		Description: "Buy things from customers for cash or store credit, and put them into stock.",
		Industries:  []module.Industry{module.Games, module.Secondhand, module.Repairs},
		Settings: []module.Setting{
			{
				Key: "credit_percent", Label: "Store credit, in percent", Kind: module.Text, Required: true, Default: "50",
				Help: "What you pay in store credit, as a part of the price you sell for. You can set other percentages for a product type under Trade-ins.",
			},
			{
				Key: "cash_percent", Label: "Cash, in percent", Kind: module.Text, Required: true, Default: "40",
				Help: "What you pay in cash or by check, as a part of the price you sell for.",
			},
		},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Desk(ID)

	return nil
}

func (Module) Check(_ context.Context, settings module.Settings) error {
	return settings.CheckPercentages("credit_percent", "cash_percent")
}
