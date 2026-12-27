// Package events switches on the calendar and its tickets.
package events

import "github.com/hudsonville-digital-foundry/slate-commerce/module"

const ID = "events"

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          ID,
		Name:        "Events",
		Description: "Put game nights and workshops on your site's calendar, with free or paid tickets and check-in at the door. While this is off, your site shows no events and nobody can get new tickets.",
		Industries:  []module.Industry{module.Core, module.Games},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Desk(ID)

	return nil
}
