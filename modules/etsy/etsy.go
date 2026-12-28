// Package etsy sells what staff choose to list on Etsy, and connects those
// listings to Slate's sync engine.
//
// It uses Etsy's Open API v3. Listings that were made on Etsy itself are left
// alone, unless staff hand one over to Slate.
package etsy

import (
	"cmp"
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

const (
	moduleID = "etsy"
	// onlyLocation stands for all of a shop's stock, because Etsy counts a
	// listing once.
	onlyLocation = "etsy"
	shopSecret   = "shop_id"
)

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:   moduleID,
		Name: "Etsy",
		// Etsy's terms ask for the last two sentences.
		Description: "Lists the products you choose on Etsy, keeps their stock and prices in step, and copies the orders. The term 'Etsy' is a trademark of Etsy, Inc. This Application uses Etsy's API, but is not endorsed or certified by Etsy.",
		Settings: []module.Setting{
			{Key: "client_id", Label: "Keystring", Required: true, Help: "From your app at etsy.com/developers/your-apps. Add the callback URL below in the app's settings. It has to match exactly.", Address: &module.Address{Label: "Callback URL", URL: "/admin/sync/authorized"}},
			{Key: "client_secret", Label: "Shared secret", Kind: module.Secret, Required: true, Help: "It's next to the keystring."},
			{Key: connector.MarkUpSetting, Label: "Add to prices, in percent", Default: "0", Help: "For Etsy's fees. With 10, a product of 20.00 costs 22.00 on Etsy."},
			{Key: connector.EndIn99Setting, Label: "End prices in .99", Kind: module.Toggle, Default: "false", Help: "Rounds up after the percentage is added, so 22.00 becomes 22.99. Prices that end in .99 already stay as they are."},
		},
	}
}

func (m Module) Register(app *module.Registrar) error {
	app.Connector(m)

	return nil
}

func (Module) Traits() connector.Traits {
	return connector.Traits{
		// Everything about a listing starts in Slate, so Etsy can't be the source
		// of truth for anything. Its sales still come off the stock...
		Reads:  []connector.Field{},
		Writes: []connector.Field{connector.Description, connector.Images, connector.Price, connector.Stock},
		Orders: true,
		Lists:  true, TitleLength: titleLength,
		// Each look takes two of the requests that Etsy allows a shop per day...
		Every: time.Minute,
		Batch: 20,
	}
}

func (Module) Open(account *connector.Account) connector.Client { return &client{account: account} }

type client struct {
	account *connector.Account
	// signing keeps requests that run side by side from renewing the token twice.
	signing sync.Mutex
	shopID  string
}

func (c *client) Check(ctx context.Context) (connector.Profile, error) {
	if _, err := connector.MarkUp("0", c.account.Settings[connector.MarkUpSetting]); err != nil {
		return connector.Profile{}, err
	}

	// The owner may have signed in to another account...
	if err := c.findShop(ctx); err != nil {
		return connector.Profile{}, explain(err)
	}

	var found struct {
		Name     string `json:"shop_name"`
		Currency string `json:"currency_code"`
	}
	if err := c.do(ctx, call{path: "/shops/" + c.shopID}, &found); err != nil {
		return connector.Profile{}, explain(err)
	}

	return connector.Profile{ID: c.shopID, Name: found.Name, Currency: found.Currency}, nil
}

// shop is the path of the owner's shop.
func (c *client) shop(ctx context.Context) (string, error) {
	if c.shopID = cmp.Or(c.shopID, c.account.Secrets[shopSecret]); c.shopID == "" {
		if err := c.findShop(ctx); err != nil {
			return "", err
		}
	}

	return "/shops/" + c.shopID, nil
}

// findShop asks which shop the owner has, and remembers it to save requests.
func (c *client) findShop(ctx context.Context) error {
	var me struct {
		ShopID int64 `json:"shop_id"`
	}
	if err := c.do(ctx, call{path: "/users/me"}, &me); err != nil {
		return err
	}
	if me.ShopID == 0 {
		return &connector.Problem{Message: "This Etsy account has no shop. Sign in with the account that owns the shop."}
	}
	c.shopID = strconv.FormatInt(me.ShopID, 10)

	if c.account.Secrets[shopSecret] == c.shopID {
		return nil
	}

	return c.account.Renew(ctx, func(_ context.Context, secrets map[string]string) error {
		secrets[shopSecret] = c.shopID

		return nil
	})
}

func (c *client) Locations(context.Context) ([]connector.Location, error) {
	return []connector.Location{{ID: onlyLocation, Name: "Etsy"}}, nil
}

// price is what something costs on Etsy, as a decimal.
func (c *client) price(ours string) (string, error) {
	asked, err := connector.AskingPrice(ours, c.account)

	return connector.Decimal(asked, c.account.Currency), err
}
