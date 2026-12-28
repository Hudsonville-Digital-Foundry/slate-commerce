// Package stripe takes payments with Stripe Checkout, on Stripe's own page, and
// works out sales tax with Stripe Tax.
package stripe

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// A variable, so that the store tests can build Slate with a stand-in for Stripe. See
// tests/e2e/run.sh.
var apiURL = "https://api.stripe.com/v1"

const (
	apiVersion       = "2026-12-16.endive"
	webhookTolerance = 5 * time.Minute
)

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          "stripe",
		Name:        "Stripe",
		Description: "Takes card payments on a page that Stripe hosts.",
		Settings: []module.Setting{
			{Key: "secret_key", Label: "Secret key", Kind: module.Secret, Required: true, Help: "From your Stripe dashboard. A key that starts with sk_test_ takes no money. One that starts with sk_live_ does."},
			{Key: "webhook_secret", Label: "Webhook signing secret", Kind: module.Secret, Help: "Needed with a live key. Add a webhook in Stripe for checkout.session events with the endpoint URL below, and paste its signing secret here.", Address: &module.Address{Label: "Endpoint URL", URL: "/api/webhooks/payments/stripe"}},
		},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Payment(Provider{})

	return nil
}

// Check asks Stripe whether it accepts the key, so that a mistake shows up
// here and not at a shopper's checkout.
func (Module) Check(ctx context.Context, settings module.Settings) error {
	key := settings["secret_key"]
	if err := checkKey(ctx, key); err != nil {
		return err
	}

	if live(key) && settings["webhook_secret"] == "" {
		return &module.Problem{Key: "webhook_secret", Message: "A live key needs the webhook's signing secret, so that orders are confirmed when a shopper closes the page."}
	}

	_, err := read[struct{}](client(key).Get(ctx, apiURL+"/checkout/sessions?limit=1"))
	if errors.Is(err, payment.ErrRefused) {
		return &module.Problem{Key: "secret_key", Message: "Stripe didn't accept this key. A restricted key needs write access to Checkout Sessions and Refunds, and for subscriptions also to Customers, Payment Intents, Payment Methods, and Setup Intents."}
	}
	if err != nil {
		return &module.Problem{Key: "secret_key", Message: "Stripe couldn't be reached to check the key. Try again in a minute."}
	}

	return nil
}

func checkKey(ctx context.Context, key string) error {
	if !live(key) && !strings.HasPrefix(key, "sk_test_") && !strings.HasPrefix(key, "rk_test_") {
		return &module.Problem{Key: "secret_key", Message: "Use a secret key, which starts with sk_test_ or sk_live_, or a restricted key."}
	}

	// A copy of a live store on someone's computer must not charge its customers...
	if s := store.First(ctx); live(key) && (!s.Production || !strings.HasPrefix(s.URL, "https://")) {
		return &module.Problem{Key: "secret_key", Message: "A live key only works in production, at an address that starts with https://."}
	}

	return nil
}

func live(key string) bool {
	return strings.HasPrefix(key, "sk_live_") || strings.HasPrefix(key, "rk_live_")
}

type Provider struct{}

func (Provider) Label() string { return "Card" }

func (Provider) TakesNoMoney(ctx context.Context) (bool, error) {
	settings, err := module.Load(ctx, "stripe")

	return !live(settings["secret_key"]), err
}

func (p Provider) Start(ctx context.Context, req payment.Request) (payment.Session, error) {
	form := url.Values{
		"mode":                {"payment"},
		"client_reference_id": {req.Reference},
		"customer_email":      {req.Email},
		"success_url":         {req.ReturnURL},
		"cancel_url":          {req.CancelURL},
		"expires_at":          {strconv.FormatInt(req.ExpiresAt.Unix(), 10)},
		// Cards settle at once, and so does what Link adds. Slower methods would hold stock for days...
		"allowed_payment_method_types[0]": {"card"},
	}

	for i, item := range req.Items {
		prefix := fmt.Sprintf("line_items[%d]", i)
		form.Set(prefix+"[quantity]", "1")
		form.Set(prefix+"[price_data][currency]", strings.ToLower(req.Currency))
		form.Set(prefix+"[price_data][unit_amount]", strconv.FormatInt(item.Amount, 10))
		form.Set(prefix+"[price_data][product_data][name]", item.Name)
	}

	if req.KeepCard {
		form.Set("customer_creation", "always")
		form.Set("payment_intent_data[setup_future_usage]", "off_session")
		// Link also takes banks and Klarna, and renewals only charge cards...
		form.Set("wallet_options[link][display]", "never")
	}

	client, err := connect(ctx)
	if err != nil {
		return payment.Session{}, err
	}

	created, err := read[session](client.Header("Idempotency-Key", req.Key).Form(form).Post(ctx, apiURL+"/checkout/sessions"))
	if err != nil {
		return payment.Session{}, err
	}

	return payment.Session{Ref: created.ID, URL: created.URL}, nil
}

func (p Provider) Lookup(ctx context.Context, ref string) (payment.Payment, error) {
	if charged(ref) {
		client, err := connect(ctx)
		if err != nil {
			return payment.Payment{}, err
		}

		found, err := read[intent](client.Get(ctx, intentURL(ref)))

		return found.payment(), err
	}

	found, err := lookup(ctx, ref)

	return found.payment(), err
}

func (p Provider) Cancel(ctx context.Context, ref string) (payment.Payment, error) {
	current, err := p.Lookup(ctx, ref)
	if err != nil || current.Status != payment.Pending {
		return current, err
	}

	client, err := connect(ctx)
	if err != nil {
		return current, err
	}

	expired, err := read[session](client.Post(ctx, sessionURL(ref)+"/expire"))
	if err != nil {
		// Stripe refuses to expire a session that was paid in the meantime...
		return p.Lookup(ctx, ref)
	}

	return expired.payment(), nil
}

func (p Provider) Refund(ctx context.Context, refund payment.Refund) (string, error) {
	intentID := refund.PaymentRef
	if !charged(refund.PaymentRef) {
		paid, err := lookup(ctx, refund.PaymentRef)
		if err != nil {
			return "", err
		}

		if paid.PaymentIntent == "" {
			return "", fmt.Errorf("%w: this order was paid in Stripe's test mode, so there is no money to return", payment.ErrRefused)
		}

		intentID = paid.PaymentIntent
	}

	client, err := connect(ctx)
	if err != nil {
		return "", err
	}

	created, err := read[struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}](client.Header("Idempotency-Key", refund.Key).Form(url.Values{
		"payment_intent": {intentID},
		"amount":         {strconv.FormatInt(refund.Amount, 10)},
	}).Post(ctx, apiURL+"/refunds"))
	if err != nil {
		return "", err
	}

	if created.Status == "failed" || created.Status == "canceled" {
		return "", fmt.Errorf("%w: the refund %s", payment.ErrRefused, created.Status)
	}

	return created.ID, nil
}

func (p Provider) ParseWebhook(ctx context.Context, header http.Header, body []byte) (string, error) {
	settings, err := module.Load(ctx, "stripe")
	if err != nil {
		return "", err
	}

	if !signed(header.Get("Stripe-Signature"), body, settings["webhook_secret"], date.Now(ctx)) {
		return "", payment.ErrInvalidWebhook
	}

	var event struct {
		Type string `json:"type"`
		Data struct {
			Object struct {
				ID string `json:"id"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return "", payment.ErrInvalidWebhook
	}

	if !strings.HasPrefix(event.Type, "checkout.session.") {
		return "", nil
	}

	return event.Data.Object.ID, nil
}

func signed(signature string, body []byte, secret string, now time.Time) bool {
	if secret == "" {
		return false
	}

	var timestamp string
	var candidates []string

	for part := range strings.SplitSeq(signature, ",") {
		switch name, value, _ := strings.Cut(part, "="); name {
		case "t":
			timestamp = value
		case "v1":
			candidates = append(candidates, value)
		}
	}

	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || now.Sub(time.Unix(seconds, 0)).Abs() > webhookTolerance {
		return false
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)
	want := mac.Sum(nil)

	for _, candidate := range candidates {
		got, err := hex.DecodeString(candidate)
		if err == nil && hmac.Equal(got, want) {
			return true
		}
	}

	return false
}

func connect(ctx context.Context) (*httpclient.Client, error) {
	settings, err := module.Load(ctx, "stripe")
	if err != nil {
		return nil, err
	}

	if err := checkKey(ctx, settings["secret_key"]); err != nil {
		return nil, err
	}

	return client(settings["secret_key"]), nil
}

func client(key string) *httpclient.Client {
	return httpclient.Token(key).Header("Stripe-Version", apiVersion)
}

func sessionURL(ref string) string {
	return apiURL + "/checkout/sessions/" + url.PathEscape(ref)
}

func lookup(ctx context.Context, ref string) (session, error) {
	settings, err := module.Load(ctx, "stripe")
	if err != nil {
		return session{}, err
	}

	// Stripe doesn't show test payments to a live key. An order that was still
	// waiting for one when the store went live can never be paid...
	if live(settings["secret_key"]) && strings.HasPrefix(ref, "cs_test_") {
		return session{ID: ref, Status: "expired"}, nil
	}

	client, err := connect(ctx)
	if err != nil {
		return session{}, err
	}

	return read[session](client.Get(ctx, sessionURL(ref)))
}

type session struct {
	ID            string `json:"id"`
	URL           string `json:"url"`
	Status        string `json:"status"`
	PaymentStatus string `json:"payment_status"`
	AmountTotal   int64  `json:"amount_total"`
	Currency      string `json:"currency"`
	PaymentIntent string `json:"payment_intent"`
}

func (s session) payment() payment.Payment {
	status := payment.Pending

	switch {
	case s.PaymentStatus == "paid":
		status = payment.Paid
	case s.Status == "expired":
		status = payment.Canceled
	}

	return payment.Payment{Status: status, Amount: s.AmountTotal, Currency: strings.ToUpper(s.Currency)}
}

// refusal is an answer from Stripe that asking again won't change.
type refusal struct {
	Code, Message string
	status        int
}

func (r *refusal) Error() string { return payment.ErrRefused.Error() + ": stripe: " + r.Message }
func (r *refusal) Unwrap() error { return payment.ErrRefused }

func read[T any](res *httpclient.Response, err error) (T, error) {
	var answer T

	if err != nil {
		return answer, fmt.Errorf("stripe: %w", err)
	}

	if res.Failed() {
		var failure struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(res.Body, &failure)

		// Stripe asks callers to repeat conflicts, rate limits and its own failures...
		if res.Status == http.StatusConflict || res.Status == http.StatusTooManyRequests || res.Status >= 500 {
			return answer, fmt.Errorf("stripe: status %d: %s", res.Status, failure.Error.Message)
		}

		return answer, &refusal{failure.Error.Code, failure.Error.Message, res.Status}
	}

	if err := json.Unmarshal(res.Body, &answer); err != nil {
		return answer, fmt.Errorf("stripe: %w", err)
	}

	return answer, nil
}
