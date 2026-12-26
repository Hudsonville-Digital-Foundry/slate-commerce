package square

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

const apiVersion = "2026-11-18"

type client struct {
	http     *httpclient.Client
	settings module.Settings
}

func newClient(settings module.Settings) client {
	host := "https://connect.squareupsandbox.com"
	if settings["environment"] == "production" {
		host = "https://connect.squareup.com"
	}

	return client{
		http:     httpclient.BaseURL(host).Token(settings["access_token"]).Header("Square-Version", apiVersion),
		settings: settings,
	}
}

func connect(ctx context.Context) (client, error) {
	settings, err := module.Load(ctx, id)

	return newClient(settings), err
}

func get[T any](ctx context.Context, c client, path string) (T, error) {
	return answer[T](c.http.Get(ctx, path))
}

func post[T any](ctx context.Context, c client, path string, body any) (T, error) {
	return answer[T](c.http.JSON(body).Post(ctx, path))
}

func answer[T any](res *httpclient.Response, err error) (T, error) {
	var result T

	if err != nil {
		return result, fmt.Errorf("square: %w", err)
	}

	if res.Failed() {
		var failure struct {
			Errors []struct {
				Code   string `json:"code"`
				Detail string `json:"detail"`
			} `json:"errors"`
		}
		_ = json.Unmarshal(res.Body, &failure)

		if len(failure.Errors) > 0 {
			return result, fmt.Errorf("square: %s: %s", failure.Errors[0].Code, failure.Errors[0].Detail)
		}

		return result, fmt.Errorf("square: %s", http.StatusText(res.Status))
	}

	if err := json.Unmarshal(res.Body, &result); err != nil {
		return result, fmt.Errorf("square: %w", err)
	}

	return result, nil
}

type location struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Currency string `json:"currency"`
}

func (c client) locations(ctx context.Context) ([]location, error) {
	found, err := get[struct {
		Locations []location `json:"locations"`
	}](ctx, c, "/v2/locations")

	var active []location
	for _, l := range found.Locations {
		if l.Status == "ACTIVE" {
			active = append(active, l)
		}
	}

	return active, err
}

type money struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

type item struct {
	ID        string `json:"id"`
	IsDeleted bool   `json:"is_deleted"`
	Data      struct {
		Name        string      `json:"name"`
		Description string      `json:"description_html"`
		IsArchived  bool        `json:"is_archived"`
		Variations  []variation `json:"variations"`
	} `json:"item_data"`
}

type variation struct {
	ID        string `json:"id"`
	IsDeleted bool   `json:"is_deleted"`
	Data      struct {
		Name  string `json:"name"`
		SKU   string `json:"sku"`
		UPC   string `json:"upc"`
		Price *money `json:"price_money"`
	} `json:"item_variation_data"`
}

func (c client) items(ctx context.Context) ([]item, error) {
	var all []item

	for cursor := ""; ; {
		query := url.Values{"types": {"ITEM"}}
		if cursor != "" {
			query.Set("cursor", cursor)
		}

		page, err := get[struct {
			Objects []item `json:"objects"`
			Cursor  string `json:"cursor"`
		}](ctx, c, "/v2/catalog/list?"+query.Encode())
		if err != nil {
			return nil, err
		}

		all = append(all, page.Objects...)

		if cursor = page.Cursor; cursor == "" {
			return all, nil
		}
	}
}

type count struct {
	VariationID string `json:"catalog_object_id"`
	LocationID  string `json:"location_id"`
	State       string `json:"state"`
	Quantity    string `json:"quantity"`
}

func (c client) counts(ctx context.Context, locationIDs []string) ([]count, error) {
	var all []count

	for cursor := ""; ; {
		page, err := post[struct {
			Counts []count `json:"counts"`
			Cursor string  `json:"cursor"`
		}](ctx, c, "/v2/inventory/counts/batch-retrieve", omitEmpty(map[string]any{
			"location_ids": locationIDs, "states": []string{"IN_STOCK"}, "cursor": cursor,
		}))
		if err != nil {
			return nil, err
		}

		all = append(all, page.Counts...)

		if cursor = page.Cursor; cursor == "" {
			return all, nil
		}
	}
}

type change struct {
	Type       string `json:"type"`
	Adjustment *struct {
		ID          string `json:"id"`
		ReferenceID string `json:"reference_id"`
		VariationID string `json:"catalog_object_id"`
		LocationID  string `json:"location_id"`
		FromState   string `json:"from_state"`
		ToState     string `json:"to_state"`
		Quantity    string `json:"quantity"`
	} `json:"adjustment"`
	Count *struct {
		ID          string `json:"id"`
		ReferenceID string `json:"reference_id"`
		VariationID string `json:"catalog_object_id"`
		LocationID  string `json:"location_id"`
		State       string `json:"state"`
		Quantity    string `json:"quantity"`
	} `json:"physical_count"`
}

func (c client) changes(ctx context.Context, locationIDs []string, after time.Time, each func([]change) error) error {
	for cursor := ""; ; {
		page, err := post[struct {
			Changes []change `json:"changes"`
			Cursor  string   `json:"cursor"`
		}](ctx, c, "/v2/inventory/changes/batch-retrieve", omitEmpty(map[string]any{
			"location_ids": locationIDs, "types": []string{"ADJUSTMENT", "PHYSICAL_COUNT"},
			"updated_after": after.UTC().Format(time.RFC3339), "cursor": cursor, "limit": 1000,
		}))
		if err != nil {
			return err
		}

		if err := each(page.Changes); err != nil {
			return err
		}

		if cursor = page.Cursor; cursor == "" {
			return nil
		}
	}
}

func (c client) sendChanges(ctx context.Context, key string, changes []map[string]any) error {
	_, err := post[struct{}](ctx, c, "/v2/inventory/changes/batch-create", map[string]any{
		"idempotency_key": key, "changes": changes, "ignore_unchanged_counts": false,
	})

	return err
}

// sale is an order in Square. A refund is an order of its own there, with
// returns, and an exchange has both returns and items.
type sale struct {
	ID        string     `json:"id"`
	CreatedAt time.Time  `json:"created_at"`
	ClosedAt  *time.Time `json:"closed_at"`
	Total     money      `json:"total_money"`
	Tax       money      `json:"total_tax_money"`
	Discount  money      `json:"total_discount_money"`
	Tip       money      `json:"total_tip_money"`
	Items     []struct {
		UID         string `json:"uid"`
		VariationID string `json:"catalog_object_id"`
		Name        string `json:"name"`
		Variation   string `json:"variation_name"`
		Quantity    string `json:"quantity"`
		Price       money  `json:"base_price_money"`
		Tax         money  `json:"total_tax_money"`
		Discount    money  `json:"total_discount_money"`
		Total       money  `json:"total_money"`
	} `json:"line_items"`
	Returns []saleReturn `json:"returns"`
	Refunds []struct {
		Reason string `json:"reason"`
		Status string `json:"status"`
	} `json:"refunds"`
}

type saleReturn struct {
	// SaleID is empty when the cashier didn't look the sale up.
	SaleID string `json:"source_order_id"`
	Items  []struct {
		SaleItemUID string `json:"source_line_item_uid"`
		Quantity    string `json:"quantity"`
	} `json:"return_line_items"`
	Amounts struct {
		Total money `json:"total_money"`
		Tip   money `json:"tip_money"`
	} `json:"return_amounts"`
}

// at is when a sale was made. Square leaves out when some orders were closed.
func (s sale) at() time.Time {
	if s.ClosedAt != nil {
		return *s.ClosedAt
	}

	return s.CreatedAt
}

// refused reports whether none of the money went back after all.
func (s sale) refused() bool {
	for _, r := range s.Refunds {
		if r.Status != "REJECTED" && r.Status != "FAILED" {
			return false
		}
	}

	return len(s.Refunds) > 0
}

// sales lists what changed, not what was closed, because sales that were taken
// offline arrive late and a refund may have no time of closing.
func (c client) sales(ctx context.Context, locationIDs []string, after time.Time, each func(sale) error) error {
	for cursor := ""; ; {
		page, err := post[struct {
			Orders []sale `json:"orders"`
			Cursor string `json:"cursor"`
		}](ctx, c, "/v2/orders/search", omitEmpty(map[string]any{
			"location_ids": locationIDs, "cursor": cursor, "limit": 500,
			"query": map[string]any{
				"filter": map[string]any{
					"state_filter":     map[string]any{"states": []string{"COMPLETED"}},
					"date_time_filter": map[string]any{"updated_at": map[string]any{"start_at": after.UTC().Format(time.RFC3339)}},
				},
				"sort": map[string]any{"sort_field": "UPDATED_AT", "sort_order": "ASC"},
			},
		}))
		if err != nil {
			return err
		}

		for _, s := range page.Orders {
			if err := each(s); err != nil {
				return err
			}
		}

		if cursor = page.Cursor; cursor == "" {
			return nil
		}
	}
}

func omitEmpty(body map[string]any) map[string]any {
	if body["cursor"] == "" {
		delete(body, "cursor")
	}

	return body
}

// whole reads a quantity. Square also counts in fractions, such as 1.5 yards,
// which Slate doesn't.
func whole(quantity string) (int64, bool) {
	n, err := strconv.ParseFloat(quantity, 64)

	return int64(n), err == nil && n == float64(int64(n))
}
