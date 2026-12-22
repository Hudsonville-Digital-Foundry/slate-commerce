// Package woocommerce talks to the REST API of a WooCommerce store. It only
// knows WooCommerce, so that syncing, importing and other code can share it.
package woocommerce

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/webhooks"
)

// Client is a store and a key for it. A key that may only read is enough for
// everything but writing.
type Client struct {
	Site, Key, Secret string
	// Public refuses stores that aren't on the internet or don't use https.
	Public bool
}

// Error is something that a person has to correct, such as the store's address
// or a value that WooCommerce refuses. Any other error may go away by itself.
type Error struct {
	// Status is zero when WooCommerce wasn't asked.
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    struct {
		ResourceID int64 `json:"resource_id"`
	} `json:"data"`
}

func (e *Error) Error() string { return "WooCommerce: " + strings.TrimSpace(e.Message) }

type Product struct {
	ID               int64       `json:"id"`
	Name             string      `json:"name"`
	Type             string      `json:"type"`
	Status           string      `json:"status"`
	Description      string      `json:"description"`
	SKU              string      `json:"sku"`
	GlobalUniqueID   string      `json:"global_unique_id"`
	RegularPrice     string      `json:"regular_price"`
	SalePrice        string      `json:"sale_price"`
	OnSale           bool        `json:"on_sale"`
	ManageStock      Managed     `json:"manage_stock"`
	StockQuantity    *Quantity   `json:"stock_quantity"`
	Images           []Image     `json:"images"`
	Attributes       []Attribute `json:"attributes"`
	Brands           []Term      `json:"brands"`
	Tags             []Term      `json:"tags"`
	Categories       []Term      `json:"categories"`
	VariationIDs     []int64     `json:"variations"`
	ParentID         int64       `json:"parent_id"`
	DateModifiedGMT  string      `json:"date_modified_gmt"`
	ShortDescription string      `json:"short_description"`
}

// Managed says whether a product or variation counts its own stock. For a
// variation that shares its product's count, WooCommerce sends "parent".
type Managed bool

func (m *Managed) UnmarshalJSON(data []byte) error {
	*m = string(data) == "true"

	return nil
}

// Quantity can have decimals when a plugin allows it. Slate counts whole units.
type Quantity int64

func (q *Quantity) UnmarshalJSON(data []byte) error {
	value, err := strconv.ParseFloat(strings.Trim(string(data), `"`), 64)
	*q = Quantity(value)

	return err
}

type Image struct {
	ID  int64  `json:"id,omitempty"`
	Src string `json:"src,omitempty"`
	Alt string `json:"alt,omitempty"`
}

type Term struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Attribute struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Option    string   `json:"option,omitempty"`
	Options   []string `json:"options,omitempty"`
	Variation bool     `json:"variation,omitempty"`
	Visible   bool     `json:"visible,omitempty"`
}

type Order struct {
	ID    int64 `json:"id"`
	Items []struct {
		ProductID   int64 `json:"product_id"`
		VariationID int64 `json:"variation_id"`
	} `json:"line_items"`
}

// Base is where the store's API is.
func (c Client) Base() (string, error) {
	site := strings.TrimRight(c.Site, "/")
	if !strings.Contains(site, "://") {
		site = "https://" + site
	}

	if c.Public {
		if err := webhooks.CheckURL(site); err != nil {
			return "", &Error{Message: "Check the store's address: " + err.Error() + "."}
		}
	}

	return site + "/wp-json/wc/v3", nil
}

// Do sends a request and reads the answer into result.
func (c Client) Do(ctx context.Context, method, path string, query url.Values, body, result any) (http.Header, error) {
	base, err := c.Base()
	if err != nil {
		return nil, err
	}

	// WordPress drops what was posted when it redirects, and the key must not
	// follow to another site...
	request := httpclient.BasicAuth(c.Key, c.Secret).AcceptJSON().
		CheckRedirect(func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse })
	if c.Public {
		request = request.Transport(webhooks.PublicOnly)
	}
	if len(query) > 0 {
		request = request.Query(query)
	}
	if body != nil {
		request = request.JSON(body)
	}

	res, err := request.Send(ctx, method, base+path)
	if err != nil {
		return nil, fmt.Errorf("WooCommerce didn't answer: %w", err)
	}

	switch {
	case res.Status >= 300 && res.Status < 400:
		return nil, &Error{Status: res.Status, Message: "The store redirects to another address. Enter that one instead."}
	case res.Status == http.StatusUnauthorized || res.Status == http.StatusForbidden:
		return nil, errors.New("WooCommerce refused access. Check that the key exists and may read and write")
	case res.Status >= 500 || res.Status == http.StatusTooManyRequests:
		return nil, fmt.Errorf("WooCommerce answered with status %d", res.Status)
	case res.Failed():
		refused := &Error{Status: res.Status}
		_ = json.Unmarshal(res.Body, refused)
		if refused.Message == "" {
			refused.Message = "Status " + strconv.Itoa(res.Status) + ". Check the address, and that the store has permalinks switched on."
		}

		return nil, refused
	}

	if result == nil {
		return res.Header, nil
	}

	if err := json.Unmarshal(res.Body, result); err != nil {
		return nil, errors.New("the answer isn't from WooCommerce. Check the store's address")
	}

	return res.Header, nil
}

// All passes on every page of a list, such as /products, /orders, /customers
// or /coupons.
func All[T any](ctx context.Context, c Client, path string, query url.Values, yield func([]T) error) error {
	if query = maps.Clone(query); query == nil {
		query = url.Values{}
	}
	query.Set("per_page", "100")

	for page := 1; ; page++ {
		query.Set("page", strconv.Itoa(page))

		var found []T
		header, err := c.Do(ctx, http.MethodGet, path, query, nil, &found)
		if err != nil {
			return err
		}

		if err := yield(found); err != nil {
			return err
		}

		total, err := strconv.Atoi(header.Get("X-WP-TotalPages"))
		if err == nil && page >= total || err != nil && len(found) < 100 {
			return nil
		}
	}
}

func (c Client) Product(ctx context.Context, id string) (Product, error) {
	var found Product
	_, err := c.Do(ctx, http.MethodGet, "/products/"+url.PathEscape(id), nil, nil, &found)

	return found, err
}

// Variations returns the variations of a variable product.
func (c Client) Variations(ctx context.Context, productID int64) ([]Product, error) {
	variations := []Product{}

	err := All(ctx, c, fmt.Sprintf("/products/%d/variations", productID), url.Values{"orderby": {"menu_order"}, "order": {"asc"}}, func(found []Product) error {
		variations = append(variations, found...)

		return nil
	})

	return variations, err
}
