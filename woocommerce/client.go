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
	"time"

	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/webhooks"
)

// Client is a store and a key for it. A key that may only read is enough for
// everything but writing.
type Client struct {
	Site, Key, Secret string
	// Public refuses stores that aren't on the internet or don't use https.
	Public bool
	// Patience is how long to wait before each new attempt at a read that
	// failed for a reason that may go away. Without it, there is one attempt.
	Patience []time.Duration
}

// ErrAccess means that the key is wrong or isn't allowed to do this.
var ErrAccess = errors.New("WooCommerce refused access. Check that the key exists and may read and write")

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
	// Slug names the product in its address, percent-encoded.
	Slug         string `json:"slug"`
	Permalink    string `json:"permalink"`
	Virtual      bool   `json:"virtual"`
	Downloadable bool   `json:"downloadable"`
	Downloads    []File `json:"downloads"`
	// These are -1 for no limit.
	DownloadLimit  int    `json:"download_limit"`
	DownloadExpiry int    `json:"download_expiry"`
	Weight         string `json:"weight"`
	// Image is a variation's own, or its product's when it has none.
	Image             *Image `json:"image"`
	TaxStatus         string `json:"tax_status"`
	TaxClass          string `json:"tax_class"`
	StockStatus       string `json:"stock_status"`
	Backorders        string `json:"backorders"`
	CatalogVisibility string `json:"catalog_visibility"`
	DateOnSaleToGMT   string `json:"date_on_sale_to_gmt"`
	Meta              []Meta `json:"meta_data"`
}

// Meta is a value that WordPress or a plugin added.
type Meta struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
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

// File is something that customers download after they paid.
type File struct {
	Name string `json:"name"`
	URL  string `json:"file"`
}

type Term struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Category struct {
	Term
	Slug        string `json:"slug"`
	Parent      int64  `json:"parent"`
	Description string `json:"description"`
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
	ID              int64       `json:"id"`
	Number          string      `json:"number"`
	Status          string      `json:"status"`
	Currency        string      `json:"currency"`
	DateCreatedGMT  string      `json:"date_created_gmt"`
	DateModifiedGMT string      `json:"date_modified_gmt"`
	DatePaidGMT     string      `json:"date_paid_gmt"`
	DiscountTotal   string      `json:"discount_total"`
	ShippingTotal   string      `json:"shipping_total"`
	TotalTax        string      `json:"total_tax"`
	Total           string      `json:"total"`
	CustomerNote    string      `json:"customer_note"`
	Billing         Address     `json:"billing"`
	Shipping        Address     `json:"shipping"`
	Items           []OrderLine `json:"line_items"`
	Fees            []struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		Total    string `json:"total"`
		TotalTax string `json:"total_tax"`
	} `json:"fee_lines"`
	ShippingLines []struct {
		MethodTitle string `json:"method_title"`
	} `json:"shipping_lines"`
	Coupons []struct {
		Code     string `json:"code"`
		Discount string `json:"discount"`
	} `json:"coupon_lines"`
	// Refunds have negative totals.
	Refunds []struct {
		Total string `json:"total"`
	} `json:"refunds"`
}

// OrderLine is one product in an order. Subtotal is before discounts and
// Total is after them, both for all units and without tax.
type OrderLine struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	ProductID   int64    `json:"product_id"`
	VariationID int64    `json:"variation_id"`
	Quantity    Quantity `json:"quantity"`
	SKU         string   `json:"sku"`
	Subtotal    string   `json:"subtotal"`
	Total       string   `json:"total"`
	TotalTax    string   `json:"total_tax"`
}

type Address struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Company   string `json:"company"`
	Address1  string `json:"address_1"`
	Address2  string `json:"address_2"`
	City      string `json:"city"`
	State     string `json:"state"`
	Postcode  string `json:"postcode"`
	Country   string `json:"country"`
	Phone     string `json:"phone"`
	Email     string `json:"email"`
}

type Customer struct {
	ID        int64   `json:"id"`
	Email     string  `json:"email"`
	FirstName string  `json:"first_name"`
	LastName  string  `json:"last_name"`
	Billing   Address `json:"billing"`
	Shipping  Address `json:"shipping"`
}

// Review is what someone wrote about a product, as HTML.
type Review struct {
	ID             int64  `json:"id"`
	DateCreatedGMT string `json:"date_created_gmt"`
	ProductID      int64  `json:"product_id"`
	ProductName    string `json:"product_name"`
	Reviewer       string `json:"reviewer"`
	Email          string `json:"reviewer_email"`
	Review         string `json:"review"`
	// Rating is zero when WooCommerce lets people leave it out.
	Rating   int  `json:"rating"`
	Verified bool `json:"verified"`
}

type Coupon struct {
	ID                 int64    `json:"id"`
	Code               string   `json:"code"`
	Status             string   `json:"status"`
	Amount             string   `json:"amount"`
	DiscountType       string   `json:"discount_type"`
	DateExpiresGMT     string   `json:"date_expires_gmt"`
	UsageCount         int      `json:"usage_count"`
	UsageLimit         *int     `json:"usage_limit"`
	UsageLimitPerUser  *int     `json:"usage_limit_per_user"`
	LimitUsageToItems  *int     `json:"limit_usage_to_x_items"`
	FreeShipping       bool     `json:"free_shipping"`
	MinimumAmount      string   `json:"minimum_amount"`
	MaximumAmount      string   `json:"maximum_amount"`
	ExcludeSaleItems   bool     `json:"exclude_sale_items"`
	ProductIDs         []int64  `json:"product_ids"`
	ExcludedProductIDs []int64  `json:"excluded_product_ids"`
	Categories         []int64  `json:"product_categories"`
	ExcludedCategories []int64  `json:"excluded_product_categories"`
	Emails             []string `json:"email_restrictions"`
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
	header, err := c.send(ctx, method, path, query, body, result)

	for _, wait := range c.Patience {
		_, final := errors.AsType[*Error](err)
		if err == nil || final || errors.Is(err, ErrAccess) || method != http.MethodGet {
			break
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}

		header, err = c.send(ctx, method, path, query, body, result)
	}

	return header, err
}

func (c Client) send(ctx context.Context, method, path string, query url.Values, body, result any) (http.Header, error) {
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
		return nil, ErrAccess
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
	for page := 1; ; page++ {
		found, last, err := Page[T](ctx, c, path, query, page)
		if err != nil {
			return err
		}

		if err := yield(found); err != nil || last {
			return err
		}
	}
}

// Page returns one page of a list, counted from 1, and whether it is the last.
func Page[T any](ctx context.Context, c Client, path string, query url.Values, page int) (found []T, last bool, err error) {
	if query = maps.Clone(query); query == nil {
		query = url.Values{}
	}
	query.Set("per_page", "100")
	query.Set("page", strconv.Itoa(page))

	header, err := c.Do(ctx, http.MethodGet, path, query, nil, &found)
	if err != nil {
		return nil, false, err
	}

	total, err := strconv.Atoi(header.Get("X-WP-TotalPages"))

	return found, err == nil && page >= total || err != nil && len(found) < 100, nil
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
