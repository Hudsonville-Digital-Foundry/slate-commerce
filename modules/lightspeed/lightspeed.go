// Package lightspeed connects Lightspeed Retail R-Series, a point of sale, to
// Slate's sync engine.
package lightspeed

import (
	"context"
	"net/url"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

// The numbers that Lightspeed can hold a SKU in.
const (
	customSKU       = "custom SKU"
	manufacturerSKU = "manufacturer SKU"
	systemID        = "system ID"
)

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          "lightspeed",
		Name:        "Lightspeed R-Series",
		Description: "Keeps products and stock in step with Lightspeed Retail R-Series, and copies its sales.",
		Settings: []module.Setting{
			{Key: "client_id", Label: "Client ID", Required: true, Help: "Register an API client with Lightspeed, and give it the redirect URI below.", Address: &module.Address{Label: "Redirect URI", URL: "/admin/sync/authorized"}},
			{Key: "client_secret", Label: "Client secret", Kind: module.Secret, Required: true},
			{Key: "sku", Label: "Which number is your SKU?", Kind: module.Select, Options: []string{customSKU, manufacturerSKU, systemID}, Default: customSKU, Help: "Products are matched with your other systems by it. The system ID can be read but not changed."},
		},
	}
}

func (m Module) Register(app *module.Registrar) error {
	app.Connector(m)

	return nil
}

func (Module) Traits() connector.Traits {
	return connector.Traits{
		Reads: []connector.Field{
			connector.Title, connector.Vendor, connector.ProductType, connector.Tags, connector.Images,
			connector.SKU, connector.Barcode, connector.Price, connector.Cost, connector.Stock,
		},
		Writes: []connector.Field{
			connector.Title, connector.Vendor, connector.SKU, connector.Barcode, connector.Price, connector.Cost, connector.Stock,
		},
		Creates: true,
		Orders:  true,
		Every:   time.Minute,
		// One write costs as much as Lightspeed gives back in ten seconds...
		Batch: 5,
	}
}

func (Module) Open(account *connector.Account) connector.Client { return &client{account: account} }

type client struct {
	account *connector.Account
	// budget is how much Lightspeed's limit leaves, as of its last answer.
	budget budget
}

func (c *client) Check(ctx context.Context) (connector.Profile, error) {
	account, err := c.find(ctx)

	return connector.Profile{ID: account.ID, Name: account.Name}, err
}

type account struct {
	ID   string `json:"accountID"`
	Name string `json:"name"`
}

func (c *client) find(ctx context.Context) (account, error) {
	var found struct {
		Account list[account]
	}

	if err := c.get(ctx, "/API/V3/Account.json", nil, &found); err != nil {
		return account{}, err
	}

	if len(found.Account) == 0 {
		return account{}, &connector.Problem{Message: "This sign-in has no Lightspeed account."}
	}

	return found.Account[0], nil
}

type shop struct {
	ID       string `json:"shopID"`
	Name     string `json:"name"`
	Archived flag   `json:"archived"`
}

func (c *client) Locations(ctx context.Context) ([]connector.Location, error) {
	locations := []connector.Location{}

	err := pages(ctx, c, "Shop", url.Values{}, func(shops []shop) error {
		for _, s := range shops {
			if !s.Archived {
				locations = append(locations, connector.Location{ID: s.ID, Name: s.Name})
			}
		}

		return nil
	})

	return locations, err
}
