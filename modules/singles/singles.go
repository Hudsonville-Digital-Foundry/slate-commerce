// Package singles switches on trading cards that are sold one by one.
package singles

import "github.com/hudsonville-digital-foundry/slate-commerce/module"

const ID = "singles"

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          ID,
		Name:        "Singles",
		Description: "Sell trading cards one by one, by condition and finish, and buy and sell them in lots. Cards that are in your shop already stay for sale while this is off.",
		Industries:  []module.Industry{module.Games},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Desk(ID)

	return nil
}
