// Package shopify connects a Shopify store to Slate's sync engine.
package shopify

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          "shopify",
		Name:        "Shopify",
		Description: "Keeps products and stock in step with a Shopify store, and copies its orders.",
		Settings: []module.Setting{
			{Key: "shop", Label: "Shop address", Required: true, Help: "The one that ends in .myshopify.com, such as my-store.myshopify.com."},
			{Key: "client_id", Label: "Client ID", Help: "Create an app in Shopify's Dev Dashboard, in the same organization as the store. Give it the scopes read_products, write_products, read_inventory, write_inventory, read_locations, read_publications, write_publications, read_orders, and read_all_orders, install it, and copy the client ID and secret from its settings."},
			{Key: "client_secret", Label: "Client secret", Kind: module.Secret},
			{Key: "access_token", Label: "Access token", Kind: module.Secret, Help: "Only for a custom app that was made in the store's own admin before 2026. It has a token that starts with shpat_ instead of a client ID. Enter its API secret key as the client secret."},
		},
	}
}

func (m Module) Register(app *module.Registrar) error {
	app.Connector(m)

	return nil
}

func (Module) Traits() connector.Traits {
	fields := slices.Concat(connector.ProductFields, connector.VariantFields, []connector.Field{connector.Stock})

	// Shopify only takes videos that are uploaded to it, not their addresses...
	writes := slices.DeleteFunc(slices.Clone(fields), func(f connector.Field) bool { return f == connector.Videos })

	return connector.Traits{Reads: fields, Writes: writes, Creates: true, Orders: true, Every: time.Minute}
}

func (Module) Open(account *connector.Account) connector.Client { return &client{account: account} }

type client struct {
	account *connector.Account
}

func (c *client) Check(ctx context.Context) (connector.Profile, error) {
	var found struct {
		Shop struct {
			ID, Name, CurrencyCode string
		}
	}

	err := c.query(ctx, `{ shop { id name currencyCode } }`, nil, &found)

	return connector.Profile{ID: found.Shop.ID, Name: found.Shop.Name, Currency: found.Shop.CurrencyCode}, err
}

func (c *client) Locations(ctx context.Context) ([]connector.Location, error) {
	var found struct {
		Locations struct {
			Nodes []struct {
				ID, Name string
			}
		}
	}

	if err := c.query(ctx, `{ locations(first: 100) { nodes { id name } } }`, nil, &found); err != nil {
		return nil, err
	}

	locations := make([]connector.Location, len(found.Locations.Nodes))
	for i, l := range found.Locations.Nodes {
		locations[i] = connector.Location{ID: l.ID, Name: l.Name}
	}

	return locations, nil
}

// Channels lists where products can be for sale. An app needs two more scopes
// for that than for the rest.
func (c *client) Channels(ctx context.Context) ([]connector.Channel, error) {
	var found struct {
		Publications struct {
			Nodes []struct {
				ID       string
				Channels struct{ Nodes []struct{ Name string } }
			}
		}
	}

	err := c.query(ctx, `{ publications(first: 50, catalogType: APP) { nodes { id channels(first: 1) { nodes { name } } } } }`, nil, &found)
	if err != nil {
		return nil, fmt.Errorf("Slate can't see your sales channels. Give the app the scopes read_publications and write_publications. %w", err)
	}

	channels := []connector.Channel{}
	for _, p := range found.Publications.Nodes {
		if len(p.Channels.Nodes) > 0 {
			channels = append(channels, connector.Channel{ID: p.ID, Name: p.Channels.Nodes[0].Name})
		}
	}

	return channels, nil
}

// The ones about orders come last, because an app may lack access to them.
var topics = []string{"PRODUCTS_CREATE", "PRODUCTS_UPDATE", "PRODUCTS_DELETE", "INVENTORY_LEVELS_UPDATE", "ORDERS_CREATE", "ORDERS_UPDATED"}

func (c *client) Subscribe(ctx context.Context, address string) error {
	if c.account.Settings["client_secret"] == "" {
		return errors.New("notifications need the client secret, to check that they come from Shopify")
	}

	var found struct {
		WebhookSubscriptions struct {
			Nodes []struct {
				Topic, URI string
			}
		}
	}

	if err := c.query(ctx, `{ webhookSubscriptions(first: 100) { nodes { topic uri } } }`, nil, &found); err != nil {
		return err
	}

	for _, topic := range topics {
		subscribed := false
		for _, s := range found.WebhookSubscriptions.Nodes {
			subscribed = subscribed || s.Topic == topic && s.URI == address
		}

		if subscribed {
			continue
		}

		var created struct{ WebhookSubscriptionCreate payload }

		err := c.query(ctx, `
			mutation ($topic: WebhookSubscriptionTopic!, $uri: String!) {
				webhookSubscriptionCreate(topic: $topic, webhookSubscription: { uri: $uri, format: JSON }) { userErrors { field message } }
			}`, vars{"topic": topic, "uri": address}, &created)
		if err := errors.Join(err, created.WebhookSubscriptionCreate.problem()); err != nil {
			return err
		}
	}

	return nil
}

func (c *client) Genuine(header http.Header, body []byte) bool {
	secret := c.account.Settings["client_secret"]
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)

	return secret != "" && hmac.Equal([]byte(base64.StdEncoding.EncodeToString(mac.Sum(nil))), []byte(header.Get("X-Shopify-Hmac-Sha256")))
}
