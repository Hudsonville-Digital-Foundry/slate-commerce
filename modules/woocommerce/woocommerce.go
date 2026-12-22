// Package woocommerce connects a WooCommerce store to Slate's sync engine.
package woocommerce

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/woocommerce"
)

// WooCommerce keeps one count for each product, wherever it is.
const onlyLocation = "store"

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          "woocommerce",
		Name:        "WooCommerce",
		Description: "Keeps products and stock in step with a WooCommerce store, and copies its orders.",
		Settings: []module.Setting{
			{Key: "site", Label: "Store address", Required: true, Help: "Such as https://example.com."},
			{Key: "key", Label: "Consumer key", Kind: module.Secret, Required: true, Help: "In WordPress, go to WooCommerce, Settings, Advanced, REST API and add a key with read and write permissions."},
			{Key: "secret", Label: "Consumer secret", Kind: module.Secret, Required: true},
		},
	}
}

func (m Module) Register(app *module.Registrar) error {
	app.Connector(m)

	return nil
}

func (Module) Traits() connector.Traits {
	writes := []connector.Field{
		connector.Title, connector.Description, connector.Vendor, connector.Tags, connector.Images, connector.Status,
		connector.SKU, connector.Barcode, connector.Price, connector.CompareAtPrice, connector.Stock,
	}

	return connector.Traits{
		Reads: append([]connector.Field{connector.ProductType}, writes...), Writes: writes,
		Creates: true, Orders: true, Every: time.Minute, Batch: 10,
	}
}

func (Module) Open(account *connector.Account) connector.Client {
	return &client{account: account, api: woocommerce.Client{
		Site: account.Settings["site"], Key: account.Settings["key"], Secret: account.Settings["secret"], Public: account.Public,
	}}
}

type client struct {
	account *connector.Account
	api     woocommerce.Client
}

func (c *client) Check(ctx context.Context) (connector.Profile, error) {
	var currency struct {
		Value string `json:"value"`
	}

	if _, err := c.api.Do(ctx, http.MethodGet, "/settings/general/woocommerce_currency", nil, nil, &currency); err != nil {
		return connector.Profile{}, err
	}

	base, err := c.api.Base()
	if err != nil {
		return connector.Profile{}, err
	}

	address, err := url.Parse(base)
	if err != nil {
		return connector.Profile{}, err
	}

	return connector.Profile{ID: address.Host + address.Path, Name: address.Host, Currency: currency.Value}, nil
}

func (c *client) Locations(context.Context) ([]connector.Location, error) {
	return []connector.Location{{ID: onlyLocation, Name: "WooCommerce"}}, nil
}

var topics = []string{"product.created", "product.updated", "product.deleted", "order.created", "order.updated"}

const secretKey = "webhook_secret"

// Subscribe also switches webhooks back on, because WooCommerce stops them
// after five failures.
func (c *client) Subscribe(ctx context.Context, address string) error {
	if c.account.Secrets[secretKey] == "" {
		err := c.account.Renew(ctx, func(_ context.Context, secrets map[string]string) error {
			if secrets[secretKey] == "" {
				secrets[secretKey] = rand.Text()
			}

			return nil
		})
		if err != nil {
			return err
		}
	}

	type webhook struct {
		ID          int64  `json:"id,omitempty"`
		Name        string `json:"name,omitempty"`
		Topic       string `json:"topic,omitempty"`
		Status      string `json:"status"`
		DeliveryURL string `json:"delivery_url,omitempty"`
		Secret      string `json:"secret,omitempty"`
	}

	existing := map[string]webhook{}
	err := woocommerce.All(ctx, c.api, "/webhooks", url.Values{}, func(found []webhook) error {
		for _, w := range found {
			if w.DeliveryURL == address {
				existing[w.Topic] = w
			}
		}

		return nil
	})
	if err != nil {
		return err
	}

	for _, topic := range topics {
		w, ok := existing[topic]

		switch {
		case !ok:
			w = webhook{Name: "Slate sync", Topic: topic, Status: "active", DeliveryURL: address, Secret: c.account.Secrets[secretKey]}
			_, err = c.api.Do(ctx, http.MethodPost, "/webhooks", nil, w, nil)
		case w.Status != "active":
			_, err = c.api.Do(ctx, http.MethodPut, "/webhooks/"+strconv.FormatInt(w.ID, 10), nil,
				webhook{Status: "active", Secret: c.account.Secrets[secretKey]}, nil)
		}
		if err != nil {
			return err
		}
	}

	return nil
}

func (c *client) Genuine(header http.Header, body []byte) bool {
	secret := c.account.Secrets[secretKey]
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)

	return secret != "" && hmac.Equal([]byte(base64.StdEncoding.EncodeToString(mac.Sum(nil))), []byte(header.Get("X-WC-Webhook-Signature")))
}

// explain turns a refusal into something for a person to correct.
func explain(err error) error {
	refused, ok := errors.AsType[*woocommerce.Error](err)
	if !ok {
		return err
	}

	if refused.Status == http.StatusNotFound {
		return &connector.Problem{Message: "WooCommerce doesn't have this product anymore."}
	}

	return &connector.Problem{Message: strings.TrimSpace(refused.Message)}
}
