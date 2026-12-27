// Package printago sends what an order needs to the print queue of Printago.
package printago

import (
	"context"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/prints"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
)

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          prints.Printago,
		Name:        "Printago",
		Description: "Adds what people order to the print queue of your Printago store, for the many brands of printers it works with. Choose the SKUs under Prints.",
		Industries:  []module.Industry{module.Printing},
		Settings: []module.Setting{
			{Key: "key", Label: "API key", Kind: module.Secret, Required: true, Help: "From Admin, API Keys in Printago. You need a Commercial account there, which starts out free."},
			{Key: "start", Label: "Start prints by themselves", Kind: module.Toggle, Default: "false", Help: "When this is off, orders wait in Printago until you choose Print Order there."},
		},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Desk(prints.Desk)
	app.Subscribe(prints.Handle, outbox.OrderPaid, outbox.OrderOwed, outbox.OrderRefunded, outbox.OrderCanceled)
	// Printago takes 600 requests an hour...
	app.Every(time.Minute, "prints", func(ctx context.Context) error {
		// It stops before another process may start it.
		ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()

		return prints.WorkOnPrintago(ctx)
	})

	return nil
}

// Check asks Printago whether the key may do what Slate needs.
func (Module) Check(ctx context.Context, settings module.Settings) error {
	if err := prints.PrintagoOf(settings).CheckAccess(ctx); err != nil {
		return &module.Problem{Key: "key", Message: prints.Explain(err)}
	}

	return nil
}
