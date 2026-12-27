// Package rewards switches on points for customers.
package rewards

import "github.com/hudsonville-digital-foundry/slate-commerce/module"

const ID = "rewards"

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          ID,
		Name:        "Rewards",
		Description: "Give customers points for what they buy, online and in person, and rewards for their points. Set it up under Rewards.",
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Desk(ID)

	return nil
}
