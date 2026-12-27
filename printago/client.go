// Package printago talks to Printago, which runs print farms from the cloud. It
// only knows Printago, so that a module can stay small.
package printago

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/httpclient"
)

const (
	address = "https://api.printago.io"
	// most is how many IDs go into one request, and page how many records come
	// back at most.
	most = 50
	page = 1000
)

type Client struct{ Key string }

// Error is something that a person has to correct, such as an order that is
// gone. Any other error may go away by itself.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return e.Message }

// AccessError means that the key is wrong or may not do this.
type AccessError struct{ Reason string }

func (e *AccessError) Error() string {
	return strings.TrimSpace("Printago didn't accept the API key. " + e.Reason)
}

// UnavailableError means that Printago gave no answer, or not a useful one.
type UnavailableError struct{ Reason error }

func (e *UnavailableError) Error() string { return "printago: " + e.Reason.Error() }
func (e *UnavailableError) Unwrap() error { return e.Reason }

// SKU is something that Printago knows how to print. It is made of one or more
// parts.
type SKU struct {
	Code    string   `json:"sku"`
	Aliases []string `json:"aliases"`
}

// Codes are what orders may call the SKU.
func (s SKU) Codes() []string { return append([]string{s.Code}, s.Aliases...) }

// Item is a line of an order in Printago.
type Item struct {
	ID      string  `json:"id"`
	OrderID string  `json:"orderId"`
	SKU     *string `json:"skuId"` // Nil when Printago doesn't know the code.
	Ref     string  `json:"externalId"`
	Ignored bool    `json:"ignored"`
}

// Order is an order in Printago.
type Order struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Items  []Item `json:"items"`
}

// Closed reports whether Printago prints nothing for the order anymore.
func (o Order) Closed() bool { return o.Status == "closed" }

// Job is one print. Those that share a plate each have their own.
type Job struct {
	ID     string `json:"id"`
	ItemID string `json:"orderItemId"`
	Status string `json:"status"`
}

func (j Job) Completed() bool { return j.Status == "completed" }

// Missed reports whether the print failed or was canceled.
func (j Job) Missed() bool { return j.Status == "failed" || j.Status == "cancelled" }

func (j Job) Printing() bool { return j.Status == "printing" || j.Status == "paused" }

// NewOrder is what to print for an order of the store.
type NewOrder struct {
	Number string
	// Address is where staff find the order.
	Address string
	Lines   []Line
}

type Line struct {
	// Ref is what the line can be found by later.
	Ref      string
	Code     string
	Quantity int64
}

// CheckAccess finds out whether the key may do what Slate needs, without
// changing anything.
func (c Client) CheckAccess(ctx context.Context) error {
	for _, path := range []string{"/v1/skus", "/v1/orders", "/v1/print-jobs"} {
		if _, err := send[[]struct{}](ctx, c, http.MethodGet, path+"?limit=1&fields=id", nil); err != nil {
			return err
		}
	}

	// Printago refuses these because they say nothing about what to change...
	for _, probe := range [][2]string{
		{http.MethodPost, "/v1/orders"}, {http.MethodPatch, "/v1/orders/batch/close"},
		{http.MethodPatch, "/v1/print-jobs/cancel"}, {http.MethodPatch, "/v1/print-jobs/retry"},
	} {
		_, err := send[json.RawMessage](ctx, c, probe[0], probe[1], map[string]any{})
		if _, refused := errors.AsType[*Error](err); err != nil && !refused {
			return err
		}
	}

	return nil
}

// SKUs lists everything that Printago can print.
func (c Client) SKUs(ctx context.Context) ([]SKU, error) {
	var all []SKU
	for {
		found, err := send[[]SKU](ctx, c, http.MethodGet,
			"/v1/skus?fields=id,sku,aliases&sort=id:asc&limit="+strconv.Itoa(page)+"&offset="+strconv.Itoa(len(all)), nil)
		if err != nil {
			return nil, err
		}

		all = append(all, found...)
		if len(found) < page {
			return all, nil
		}
	}
}

// Find looks up the lines of orders by their refs.
func (c Client) Find(ctx context.Context, refs []string) ([]Item, error) {
	return each[Item](ctx, c, "/v1/order-items?externalId.in=", refs)
}

// Orders looks up orders and their lines. Those that are gone are left out.
func (c Client) Orders(ctx context.Context, ids []string) ([]Order, error) {
	return each[Order](ctx, c, "/v1/orders?include=items&id.in=", ids)
}

// Jobs lists the prints of orders, also those that nobody sees in the queue
// anymore.
func (c Client) Jobs(ctx context.Context, orderIDs []string) ([]Job, error) {
	return each[Job](ctx, c, "/v1/print-jobs?fields=id,orderItemId,status&orderId.in=", orderIDs)
}

// Create adds an order. Printago prints nothing of it until someone asks for it.
func (c Client) Create(ctx context.Context, o NewOrder) ([]Item, error) {
	items := make([]map[string]any, len(o.Lines))
	for i, line := range o.Lines {
		items[i] = map[string]any{"sku": line.Code, "quantity": line.Quantity, "externalId": line.Ref}
	}

	created, err := send[struct {
		Items []Item `json:"items"`
	}](ctx, c, http.MethodPost, "/v1/orders", map[string]any{
		"order": map[string]any{"orderNumber": o.Number, "externalUrl": o.Address}, "items": items,
	})

	return created.Items, err
}

// Print adds what an order still needs of some SKUs to the queue. Asking again
// adds nothing twice.
func (c Client) Print(ctx context.Context, orderID string, skus []string) error {
	answer, err := send[struct {
		Errors []string `json:"errors"`
	}](ctx, c, http.MethodPost, "/v1/orders/print", map[string]any{"orderIds": []string{orderID}, "skuIds": skus})
	if err == nil && len(answer.Errors) > 0 {
		return &Error{Message: strings.Join(answer.Errors, " ")}
	}

	return err
}

// Retry puts prints that failed or were canceled back in the queue.
func (c Client) Retry(ctx context.Context, jobIDs []string) error {
	_, err := send[json.RawMessage](ctx, c, http.MethodPatch, "/v1/print-jobs/retry", map[string]any{"printJobIds": jobIDs})

	return err
}

// Cancel takes prints out of the queue. Those that are on a printer go on.
func (c Client) Cancel(ctx context.Context, jobIDs []string) error {
	_, err := send[json.RawMessage](ctx, c, http.MethodPatch, "/v1/print-jobs/cancel",
		map[string]any{"printJobIds": jobIDs, "unlessStarted": jobIDs, "sendStop": false})

	return err
}

// Ignore keeps a line of an order from being printed later.
func (c Client) Ignore(ctx context.Context, itemID string) error {
	_, err := send[json.RawMessage](ctx, c, http.MethodPut, "/v1/orders/items/"+url.PathEscape(itemID), map[string]any{"ignored": true})

	return err
}

// Close says that nobody has to look at the orders anymore.
func (c Client) Close(ctx context.Context, orderIDs []string) error {
	for ids := range slices.Chunk(orderIDs, most) {
		if _, err := send[json.RawMessage](ctx, c, http.MethodPatch, "/v1/orders/batch/close", map[string]any{"orderIds": ids}); err != nil {
			return err
		}
	}

	return nil
}

// each asks for the records that belong to a list of IDs, some at a time.
func each[T any](ctx context.Context, c Client, path string, ids []string) ([]T, error) {
	var all []T
	for some := range slices.Chunk(ids, most) {
		for offset := 0; ; offset += page {
			found, err := send[[]T](ctx, c, http.MethodGet,
				path+url.QueryEscape(strings.Join(some, ","))+"&sort=id:asc&limit="+strconv.Itoa(page)+"&offset="+strconv.Itoa(offset), nil)
			if err != nil {
				return nil, err
			}

			all = append(all, found...)
			if len(found) < page {
				break
			}
		}
	}

	return all, nil
}

func send[T any](ctx context.Context, c Client, method, path string, body any) (answer T, _ error) {
	http := httpclient.Header("Authorization", "ApiKey "+c.Key).AcceptJSON().Timeout(30 * time.Second)
	if body != nil {
		http = http.JSON(body)
	}

	res, err := http.Send(ctx, method, address+path)
	if err != nil {
		return answer, &UnavailableError{err}
	}

	if err := refusal(res); err != nil {
		return answer, err
	}

	if err := json.Unmarshal(res.Body, &answer); err != nil {
		return answer, &UnavailableError{err}
	}

	return answer, nil
}

func refusal(res *httpclient.Response) error {
	var answer struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(res.Body, &answer)

	switch status := res.Status; {
	case status < 300:
		return nil
	case status == http.StatusUnauthorized:
		return &AccessError{}
	case status == http.StatusForbidden:
		return &AccessError{Reason: cmp.Or(answer.Message, "It isn't allowed to do this.")}
	case status < 400 || status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= 500:
		return &UnavailableError{fmt.Errorf("it answered with status %d", status)}
	default:
		return &Error{Status: status, Message: cmp.Or(answer.Message, fmt.Sprintf("Printago refused this with status %d.", status))}
	}
}
