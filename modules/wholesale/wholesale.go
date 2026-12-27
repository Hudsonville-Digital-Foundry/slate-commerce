// Package wholesale switches on business accounts and their prices.
package wholesale

import "github.com/hudsonville-digital-foundry/slate-commerce/module"

const ID = "wholesale"

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          ID,
		Name:        "Wholesale",
		Description: "Give businesses their own prices, case quantities, and time to pay. While this is off, they pay what everyone else pays, and nobody can apply for an account.",
		Industries:  []module.Industry{module.Wholesale},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Desk(ID)

	return nil
}
