// Package stripe takes payments with Stripe Checkout, on Stripe's own page.
package stripe

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
)

const (
	apiURL           = "https://api.stripe.com/v1"
	apiVersion       = "2026-12-16.endive"
	webhookTolerance = 5 * time.Minute
)

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          "stripe",
		Name:        "Stripe",
		Description: "Takes card payments on a page that Stripe hosts. Test mode only for now.",
		Settings: []module.Setting{
			{Key: "secret_key", Label: "Secret key", Kind: module.Secret, Required: true, Help: "A test key from your Stripe dashboard. It starts with sk_test_."},
			{Key: "webhook_secret", Label: "Webhook signing secret", Kind: module.Secret, Help: "Add a webhook in Stripe for checkout.session events, pointing at /api/webhooks/payments/stripe, and paste its signing secret here."},
		},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Payment(Provider{})

	return nil
}

func (Module) Check(_ context.Context, settings module.Settings) error {
	return checkKey(settings["secret_key"])
}

func checkKey(key string) error {
	if !strings.HasPrefix(key, "sk_test_") && !strings.HasPrefix(key, "rk_test_") {
		return &module.Problem{Key: "secret_key", Message: "Use a test key. Slate isn't ready for live payments."}
	}

	return nil
}

type Provider struct{}

func (Provider) Label() string { return "Card" }

func (p Provider) Start(ctx context.Context, req payment.Request) (payment.Session, error) {
	form := url.Values{
		"mode":                {"payment"},
		"client_reference_id": {req.Reference},
		"customer_email":      {req.Email},
		"success_url":         {req.ReturnURL},
		"cancel_url":          {req.CancelURL},
		"expires_at":          {strconv.FormatInt(req.ExpiresAt.Unix(), 10)},
		// Cards settle at once. Slower methods would hold stock for days...
		"allowed_payment_method_types[0]": {"card"},
	}

	for i, item := range req.Items {
		prefix := fmt.Sprintf("line_items[%d]", i)
		form.Set(prefix+"[quantity]", "1")
		form.Set(prefix+"[price_data][currency]", strings.ToLower(req.Currency))
		form.Set(prefix+"[price_data][unit_amount]", strconv.FormatInt(item.Amount, 10))
		form.Set(prefix+"[price_data][product_data][name]", item.Name)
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
	paid, err := lookup(ctx, refund.PaymentRef)
	if err != nil {
		return "", err
	}

	client, err := connect(ctx)
	if err != nil {
		return "", err
	}

	created, err := read[struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}](client.Header("Idempotency-Key", refund.Key).Form(url.Values{
		"payment_intent": {paid.PaymentIntent},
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

	if err := checkKey(settings["secret_key"]); err != nil {
		return nil, err
	}

	return httpclient.Token(settings["secret_key"]).Header("Stripe-Version", apiVersion), nil
}

func sessionURL(ref string) string {
	return apiURL + "/checkout/sessions/" + url.PathEscape(ref)
}

func lookup(ctx context.Context, ref string) (session, error) {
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

func read[T any](res *httpclient.Response, err error) (T, error) {
	var answer T

	if err != nil {
		return answer, fmt.Errorf("stripe: %w", err)
	}

	if res.Failed() {
		var failure struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(res.Body, &failure)

		// Stripe asks callers to repeat conflicts, rate limits and its own failures...
		if res.Status == http.StatusConflict || res.Status == http.StatusTooManyRequests || res.Status >= 500 {
			return answer, fmt.Errorf("stripe: status %d: %s", res.Status, failure.Error.Message)
		}

		return answer, fmt.Errorf("%w: stripe: %s", payment.ErrRefused, failure.Error.Message)
	}

	if err := json.Unmarshal(res.Body, &answer); err != nil {
		return answer, fmt.Errorf("stripe: %w", err)
	}

	return answer, nil
}
