// Package tcgplayer switches on selling singles on TCGplayer. TCGplayer gives no
// new access to its API, so staff carry files between the two.
package tcgplayer

import (
	"context"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const ID = "tcgplayer"

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          ID,
		Name:        "TCGplayer",
		Description: "Sell your singles on TCGplayer with files. Slate makes the file with your stock and prices, and takes what sold there off your stock. You need Singles, and a Level 4 seller account.",
		Industries:  []module.Industry{module.Games},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Desk(ID)

	return nil
}

func (Module) Check(ctx context.Context, _ module.Settings) error {
	if currency := store.From(ctx).Currency; currency != "USD" {
		return &module.Problem{Key: "enabled", Message: "TCGplayer's prices are in US dollars, and your store uses " + currency + "."}
	}

	return nil
}
