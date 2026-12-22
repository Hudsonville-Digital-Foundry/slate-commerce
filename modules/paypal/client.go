package paypal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
)

// tokens keeps the access token between calls, because PayPal limits how
// often one can be asked for.
type tokens struct {
	mu      sync.Mutex
	account account
	value   string
	expires time.Time
}

// account says whose token it is, so that new settings never use an old one.
type account struct {
	host, id, secret string
}

type client struct {
	account account
	tokens  *tokens
}

func newClient(settings module.Settings, tokens *tokens) client {
	host := "https://api-m.sandbox.paypal.com"
	if live(settings) {
		host = "https://api-m.paypal.com"
	}

	return client{account{host, settings["client_id"], settings["client_secret"]}, tokens}
}

func (c client) token(ctx context.Context) (string, error) {
	c.tokens.mu.Lock()
	defer c.tokens.mu.Unlock()

	if c.tokens.account == c.account && date.Now(ctx).Before(c.tokens.expires) {
		return c.tokens.value, nil
	}

	granted, err := answer[struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}](httpclient.BasicAuth(c.account.id, c.account.secret).Form(url.Values{"grant_type": {"client_credentials"}}).
		Post(ctx, c.account.host+"/v1/oauth2/token"))
	if err != nil {
		return "", err
	}

	c.tokens.account, c.tokens.value = c.account, granted.AccessToken
	c.tokens.expires = date.Now(ctx).Add(time.Duration(granted.ExpiresIn)*time.Second - time.Minute)

	return granted.AccessToken, nil
}

func (c client) forget(token string) {
	c.tokens.mu.Lock()
	defer c.tokens.mu.Unlock()

	if c.tokens.value == token {
		c.tokens.expires = time.Time{}
	}
}

type send func(http *httpclient.Client) (*httpclient.Response, error)

func call[T any](ctx context.Context, c client, send send) (T, error) {
	token, err := c.token(ctx)
	if err != nil {
		var none T

		return none, err
	}

	res, err := send(httpclient.BaseURL(c.account.host).Token(token))

	// PayPal can end a token early...
	if err == nil && res.Status == http.StatusUnauthorized {
		c.forget(token)

		if token, err = c.token(ctx); err == nil {
			res, err = send(httpclient.BaseURL(c.account.host).Token(token))
		}
	}

	return answer[T](res, err)
}

func get[T any](ctx context.Context, c client, path string) (T, error) {
	return call[T](ctx, c, func(http *httpclient.Client) (*httpclient.Response, error) { return http.Get(ctx, path) })
}

// post repeats safely when it has a key: PayPal answers the same key with
// what it did the first time.
func post[T any](ctx context.Context, c client, path, key string, body any) (T, error) {
	return call[T](ctx, c, func(http *httpclient.Client) (*httpclient.Response, error) {
		if key != "" {
			http = http.Header("PayPal-Request-Id", key)
		}

		return http.JSON(body).Post(ctx, path)
	})
}

// refusal is an answer that repeating the call won't change.
type refusal struct {
	status  int
	message string
	issues  []issue
}

type issue struct {
	Field       string `json:"field"`
	Issue       string `json:"issue"`
	Description string `json:"description"`
}

func (r *refusal) Error() string { return "paypal: " + r.message }

func (r *refusal) Unwrap() error { return payment.ErrRefused }

// refusedFor reports whether PayPal refused a call for one of these reasons.
func refusedFor(err error, reasons ...string) bool {
	r, ok := errors.AsType[*refusal](err)

	return ok && slices.ContainsFunc(r.issues, func(i issue) bool { return slices.Contains(reasons, i.Issue) })
}

func notFound(err error) bool {
	r, ok := errors.AsType[*refusal](err)

	return ok && r.status == http.StatusNotFound
}

func answer[T any](res *httpclient.Response, err error) (T, error) {
	var result T

	if err != nil {
		return result, fmt.Errorf("paypal: %w", err)
	}

	if res.Failed() {
		var failure struct {
			Message     string  `json:"message"`
			Description string  `json:"error_description"`
			Details     []issue `json:"details"`
		}
		_ = json.Unmarshal(res.Body, &failure)

		reasons := []string{failure.Message + failure.Description}
		for _, detail := range failure.Details {
			reasons = append(reasons, detail.Issue+": "+detail.Description)
		}
		message := strings.Join(reasons, " ")

		// The first call with this key may still be running, or PayPal is too busy to say...
		if res.Status == http.StatusConflict || res.Status == http.StatusTooManyRequests || res.Status >= 500 {
			return result, fmt.Errorf("paypal: status %d: %s", res.Status, message)
		}

		return result, &refusal{res.Status, message, failure.Details}
	}

	if err := json.Unmarshal(res.Body, &result); err != nil {
		return result, fmt.Errorf("paypal: %w", err)
	}

	return result, nil
}

type amount struct {
	Currency string `json:"currency_code"`
	Value    string `json:"value"`
}

func amountOf(value int64, currency string) amount {
	return amount{currency, money.Decimal(value, currency)}
}

type order struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Links  []struct {
		Href string `json:"href"`
		Rel  string `json:"rel"`
	} `json:"links"`
	Units []struct {
		Amount   amount `json:"amount"`
		Payments struct {
			Captures []capture `json:"captures"`
		} `json:"payments"`
	} `json:"purchase_units"`
}

// capture is PayPal's record of taking the money for an order.
type capture struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Amount amount `json:"amount"`
}

func (o order) link(rel string) string {
	for _, link := range o.Links {
		if link.Rel == rel {
			return link.Href
		}
	}

	return ""
}

// captured returns the capture of an order, which has one at most.
func (o order) captured() (capture, bool) {
	for _, unit := range o.Units {
		for _, c := range unit.Payments.Captures {
			return c, true
		}
	}

	return capture{}, false
}

func (o order) payment() (payment.Payment, error) {
	taken, ok := o.captured()

	switch {
	case !ok && o.Status == "VOIDED":
		return payment.Payment{Status: payment.Canceled}, nil
	case !ok && o.Status == "COMPLETED":
		return payment.Payment{}, fmt.Errorf("paypal: order %s is completed, but PayPal didn't say what was paid", o.ID)
	case !ok:
		return payment.Payment{Status: payment.Pending}, nil
	}

	status := payment.Pending

	switch taken.Status {
	case "COMPLETED", "REFUNDED", "PARTIALLY_REFUNDED":
		status = payment.Paid
	case "DECLINED", "FAILED":
		status = payment.Canceled
	}

	value, err := money.Parse(taken.Amount.Value, taken.Amount.Currency)

	return payment.Payment{Status: status, Amount: value, Currency: taken.Amount.Currency}, err
}
