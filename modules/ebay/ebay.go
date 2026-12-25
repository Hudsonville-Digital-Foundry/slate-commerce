// Package ebay sells what staff choose to list on eBay, and connects those
// listings to Slate's sync engine.
//
// It uses eBay's Inventory API. Listings that were made on eBay itself, or with
// another tool, are left alone.
package ebay

import (
	"context"
	"math/big"
	"slices"
	"strings"
	"sync"
	"time"

	"go.laravel.com/routing"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

const (
	moduleID   = "ebay"
	production = "production"
	sandbox    = "sandbox"
	// onlyLocation stands for all of an account's stock, because eBay counts an
	// item once.
	onlyLocation = "ebay"
)

type marketplace struct {
	id, name, currency, language, site string
}

var marketplaces = []marketplace{
	{"EBAY_US", "United States", "USD", "en-US", "ebay.com"},
	{"EBAY_CA", "Canada", "CAD", "en-CA", "ebay.ca"},
	{"EBAY_GB", "United Kingdom", "GBP", "en-GB", "ebay.co.uk"},
	{"EBAY_IE", "Ireland", "EUR", "en-IE", "ebay.ie"},
	{"EBAY_AU", "Australia", "AUD", "en-AU", "ebay.com.au"},
	{"EBAY_DE", "Germany", "EUR", "de-DE", "ebay.de"},
	{"EBAY_FR", "France", "EUR", "fr-FR", "ebay.fr"},
	{"EBAY_IT", "Italy", "EUR", "it-IT", "ebay.it"},
	{"EBAY_ES", "Spain", "EUR", "es-ES", "ebay.es"},
}

func marketplaceNames() []string {
	names := make([]string, len(marketplaces))
	for i, m := range marketplaces {
		names[i] = m.name
	}

	return names
}

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          moduleID,
		Name:        "eBay",
		Description: "Lists the products you choose on eBay, keeps their stock and prices in step, and copies the orders.",
		Settings: []module.Setting{
			{Key: "environment", Label: "Environment", Kind: module.Select, Options: []string{production, sandbox}, Default: production, Help: "The sandbox is eBay's test site. It has keys and accounts of its own."},
			{Key: "marketplace", Label: "Which eBay do you sell on?", Kind: module.Select, Options: marketplaceNames(), Default: marketplaces[0].name},
			{Key: "client_id", Label: "App ID (client ID)", Required: true, Help: "From your keyset at developer.ebay.com."},
			{Key: "client_secret", Label: "Cert ID (client secret)", Kind: module.Secret, Required: true},
			{Key: "redirect_name", Label: "RuName", Required: true, Help: "eBay's name for the page it returns to. Give it this store's address followed by /admin/sync/authorized as its accepted URL."},
			{Key: "deletion_token", Label: "Verification token", Required: true, Help: "Make up 32 to 80 letters and digits, and enter the same at eBay for account deletion notices. Their endpoint is this store's address followed by /api/ebay/account-deletions/ and your App ID."},
			{Key: "country", Label: "Country your items ship from", Required: true, Default: "US", Help: "Two letters, such as US."},
			{Key: "postal_code", Label: "Postal code your items ship from", Required: true},
			{Key: "markup", Label: "Add to prices, in percent", Default: "0", Help: "For eBay's fees. With 10, a product of 20.00 costs 22.00 on eBay."},
		},
	}
}

func (m Module) Register(app *module.Registrar) error {
	app.Connector(m)
	app.API(func(route *routing.Router) {
		route.Get(deletionsPath, answerChallenge)
		route.Post(deletionsPath, forgetBuyer)
	})

	return nil
}

func (Module) Traits() connector.Traits {
	return connector.Traits{
		// Everything about a listing starts in Slate, so eBay can't be the source
		// of truth for anything. Its sales still come off the stock...
		Reads:  []connector.Field{},
		Writes: []connector.Field{connector.Description, connector.Images, connector.Price, connector.Stock},
		Orders: true,
		Lists:  true,
		// A sale has to reach the other systems before they sell the same item...
		Every: 30 * time.Second,
		Batch: 10,
	}
}

func (Module) Open(account *connector.Account) connector.Client { return &client{account: account} }

type client struct {
	account *connector.Account
	// signing keeps requests that run side by side from renewing the token twice.
	signing sync.Mutex
}

func (c *client) marketplace() marketplace {
	at := slices.IndexFunc(marketplaces, func(m marketplace) bool { return m.name == c.account.Settings["marketplace"] })

	return marketplaces[max(at, 0)]
}

func (c *client) testing() bool { return c.account.Settings["environment"] == sandbox }

func (c *client) Check(ctx context.Context) (connector.Profile, error) {
	if _, err := c.markup(); err != nil {
		return connector.Profile{}, err
	}

	if token := c.account.Settings["deletion_token"]; !validToken.MatchString(token) {
		return connector.Profile{}, &connector.Problem{Message: "The verification token needs 32 to 80 letters, digits, hyphens or underscores."}
	}

	if len(strings.TrimSpace(c.account.Settings["country"])) != 2 {
		return connector.Profile{}, &connector.Problem{Message: "Enter the country your items ship from as two letters, such as US."}
	}

	var user struct {
		UserID   string `json:"userId"`
		Username string `json:"username"`
	}
	if err := c.do(ctx, call{host: "apiz", path: "/commerce/identity/v1/user/"}, &user); err != nil {
		return connector.Profile{}, explain(err)
	}

	return connector.Profile{ID: user.UserID, Name: user.Username, Currency: c.marketplace().currency}, nil
}

func (c *client) Locations(context.Context) ([]connector.Location, error) {
	return []connector.Location{{ID: onlyLocation, Name: "eBay"}}, nil
}

// markup is what prices are multiplied with.
func (c *client) markup() (*big.Rat, error) {
	text := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(c.account.Settings["markup"]), "%"))
	if text == "" {
		text = "0"
	}

	percent, ok := new(big.Rat).SetString(text)
	if !ok || percent.Cmp(big.NewRat(-90, 1)) < 0 || percent.Cmp(big.NewRat(1000, 1)) > 0 {
		return nil, &connector.Problem{Message: "Enter what to add to prices as a percentage, such as 10."}
	}

	return percent.Add(percent, big.NewRat(100, 1)).Quo(percent, big.NewRat(100, 1)), nil
}

type amount struct {
	Value    string `json:"value"`
	Currency string `json:"currency"`
}

// price is what something costs on eBay.
func (c *client) price(ours string) (amount, error) {
	factor, err := c.markup()
	if err != nil {
		return amount{}, err
	}

	raised := new(big.Rat).Mul(new(big.Rat).SetInt64(connector.ParseAmount(ours)), factor)

	return amount{connector.Decimal(raised.FloatString(0), c.account.Currency), c.account.Currency}, nil
}
