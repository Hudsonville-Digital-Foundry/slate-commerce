// Package paypal takes payments on PayPal's own page.
package paypal

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	id = "paypal"

	orderApproved   = "CHECKOUT.ORDER.APPROVED"
	captureComplete = "PAYMENT.CAPTURE.COMPLETED"
)

// currencies are the ones PayPal takes. It also takes forints and Taiwan
// dollars, but only whole ones, while Slate's prices have cents.
var currencies = []string{
	"AUD", "BRL", "CAD", "CHF", "CNY", "CZK", "DKK", "EUR", "GBP", "HKD", "ILS", "JPY",
	"MXN", "MYR", "NOK", "NZD", "PHP", "PLN", "RUB", "SEK", "SGD", "THB", "USD",
}

type Module struct{ tokens *tokens }

func New() Module { return Module{&tokens{}} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          id,
		Name:        "PayPal",
		Description: "Takes payments from PayPal accounts, on a page that PayPal hosts.",
		Settings: []module.Setting{
			{Key: "environment", Label: "Environment", Kind: module.Select, Options: []string{"sandbox", "live"}, Default: "sandbox", Help: "The sandbox takes no money. Each environment has its own client ID, secret and webhook."},
			{Key: "client_id", Label: "Client ID", Kind: module.Text, Required: true, Help: "From your app in the PayPal Developer Dashboard."},
			{Key: "client_secret", Label: "Secret", Kind: module.Secret, Required: true, Help: "Next to the client ID."},
			{Key: "webhook_id", Label: "Webhook ID", Kind: module.Text, Help: "Needed in the live environment. Add a webhook to the app for \"Checkout order approved\" and the \"Payment capture\" events with the webhook URL below, and paste its ID here.", Address: &module.Address{Label: "Webhook URL", URL: "/api/webhooks/payments/paypal"}},
		},
	}
}

func (m Module) Register(app *module.Registrar) error {
	app.Payment(Provider(m))

	return nil
}

// Check asks PayPal whether it knows the app and the webhook, so that a
// mistake shows up here and not at a shopper's checkout.
func (m Module) Check(ctx context.Context, settings module.Settings) error {
	if currency := store.From(ctx).Currency; !slices.Contains(currencies, currency) {
		return &module.Problem{Key: "enabled", Message: "PayPal can't take payments in " + currency + " for Slate."}
	}

	if err := checkLive(ctx, settings); err != nil {
		return err
	}

	if live(settings) && settings["webhook_id"] == "" {
		return &module.Problem{Key: "webhook_id", Message: "Live payments need a webhook, so that shoppers who close the page are still charged."}
	}

	c := newClient(settings, m.tokens)

	if _, err := c.token(ctx); errors.Is(err, payment.ErrRefused) {
		return &module.Problem{Key: "client_secret", Message: "PayPal didn't accept this client ID and secret. Check that they belong to the " + settings["environment"] + " environment."}
	} else if err != nil {
		return unreachable("client_secret")
	}

	if settings["webhook_id"] == "" {
		return nil
	}

	return checkWebhook(ctx, c, settings["webhook_id"])
}

type eventType struct {
	Name string `json:"name"`
}

func checkWebhook(ctx context.Context, c client, webhookID string) error {
	webhook, err := get[struct {
		Events []eventType `json:"event_types"`
	}](ctx, c, "/v1/notifications/webhooks/"+url.PathEscape(webhookID))
	if errors.Is(err, payment.ErrRefused) {
		return &module.Problem{Key: "webhook_id", Message: "PayPal doesn't know this webhook. Copy the webhook's ID from the same app as the client ID."}
	}
	if err != nil {
		return unreachable("webhook_id")
	}

	for _, needed := range []string{orderApproved, captureComplete} {
		if !slices.ContainsFunc(webhook.Events, func(e eventType) bool { return e.Name == needed || e.Name == "*" }) {
			return &module.Problem{Key: "webhook_id", Message: "This webhook doesn't send " + needed + ". Add that event to it in PayPal."}
		}
	}

	return nil
}

func unreachable(key string) error {
	return &module.Problem{Key: key, Message: "PayPal couldn't be reached to check the settings. Try again in a minute."}
}

func live(settings module.Settings) bool { return settings["environment"] == "live" }

func checkLive(ctx context.Context, settings module.Settings) error {
	// A copy of a live store on someone's computer must not charge its customers...
	if s := store.First(ctx); live(settings) && (!s.Production || !strings.HasPrefix(s.URL, "https://")) {
		return &module.Problem{Key: "environment", Message: "Live payments only work in production, at an address that starts with https://."}
	}

	return nil
}

// Provider sends shoppers to PayPal to approve a payment. PayPal takes the
// money only when Slate then captures it, which Lookup does.
type Provider struct{ tokens *tokens }

func (Provider) Label() string { return "PayPal" }

func (Provider) TakesNoMoney(ctx context.Context) (bool, error) {
	settings, err := module.Load(ctx, id)

	return !live(settings), err
}

func (p Provider) connect(ctx context.Context) (client, error) {
	settings, err := module.Load(ctx, id)
	if err != nil {
		return client{}, err
	}

	return newClient(settings, p.tokens), checkLive(ctx, settings)
}

func (p Provider) Start(ctx context.Context, req payment.Request) (payment.Session, error) {
	c, err := p.connect(ctx)
	if err != nil {
		return payment.Session{}, err
	}

	created, err := post[order](ctx, c, "/v2/checkout/orders", req.Key, newOrder(ctx, req))

	// PayPal is stricter about addresses than Slate. The address only helps in
	// a dispute, so it isn't worth losing the sale...
	if refusal, ok := errors.AsType[*refusal](err); ok && req.ShipTo != nil && refusal.aboutAddress() {
		req.ShipTo = nil
		created, err = post[order](ctx, c, "/v2/checkout/orders", req.Key+"-no-address", newOrder(ctx, req))
	}
	if err != nil {
		return payment.Session{}, err
	}

	page := cmp.Or(created.link("payer-action"), created.link("approve"))
	if page == "" {
		return payment.Session{}, fmt.Errorf("paypal: order %s has no page to pay on", created.ID)
	}

	return payment.Session{Ref: created.ID, URL: page}, nil
}

func (r *refusal) aboutAddress() bool {
	return slices.ContainsFunc(r.issues, func(i issue) bool {
		return strings.Contains(i.Field, "/shipping") || strings.Contains(i.Issue, "SHIPPING_ADDRESS")
	})
}

func newOrder(ctx context.Context, req payment.Request) map[string]any {
	total := amountOf(req.Amount, req.Currency)

	items := make([]map[string]any, len(req.Items))
	for i, item := range req.Items {
		items[i] = map[string]any{"name": shorten(item.Name), "quantity": "1", "unit_amount": amountOf(item.Amount, req.Currency)}
	}

	unit := map[string]any{
		"custom_id":   req.Reference,
		"description": "Order " + req.Reference,
		"items":       items,
		"amount": map[string]any{
			"currency_code": total.Currency, "value": total.Value, "breakdown": map[string]any{"item_total": total},
		},
	}

	shipping := "NO_SHIPPING"
	if req.ShipTo != nil {
		shipping = "SET_PROVIDED_ADDRESS"
		unit["shipping"] = shipTo(*req.ShipTo)
	}

	return map[string]any{
		"intent":         "CAPTURE",
		"purchase_units": []any{unit},
		"payment_source": map[string]any{"paypal": map[string]any{
			"email_address": req.Email,
			"experience_context": map[string]any{
				"brand_name":          shorten(store.From(ctx).Name),
				"shipping_preference": shipping,
				"user_action":         "PAY_NOW",
				"return_url":          req.ReturnURL,
				"cancel_url":          req.CancelURL,
				// Bank transfers that take days would hold stock for as long...
				"payment_method_preference": "IMMEDIATE_PAYMENT_REQUIRED",
			},
		}},
	}
}

func shipTo(a models.Address) map[string]any {
	address := map[string]string{
		"address_line_1": a.Address1, "address_line_2": a.Address2, "admin_area_2": a.City,
		"admin_area_1": a.Region, "postal_code": a.PostalCode, "country_code": a.Country,
	}
	for part, value := range address {
		if value == "" {
			delete(address, part)
		}
	}

	return map[string]any{"name": map[string]string{"full_name": a.FirstName + " " + a.LastName}, "address": address}
}

// shorten fits a name in the 127 characters that PayPal allows.
func shorten(name string) string {
	if letters := []rune(name); len(letters) > 127 {
		return string(letters[:126]) + "…"
	}

	return name
}

// Lookup also takes the money once the shopper has approved the payment.
func (p Provider) Lookup(ctx context.Context, ref string) (found payment.Payment, err error) {
	c, err := p.connect(ctx)
	if err != nil {
		return found, err
	}

	err = exclusively(ctx, ref, func(ctx context.Context) error {
		stopped, err := cache.Has(ctx, stoppedKey(ref))
		if err != nil {
			return err
		}

		if stopped {
			found.Status = payment.Canceled

			return nil
		}

		current, err := get[order](ctx, c, orderPath(ref))
		if err == nil && current.Status == "APPROVED" {
			current, err = take(ctx, c, current)
		}

		found, err = result(current, err)

		return err
	})

	return found, err
}

// take captures an approved order. PayPal captures an order only once, so
// repeating this is safe.
func take(ctx context.Context, c client, approved order) (order, error) {
	taken, err := post[order](ctx, c, orderPath(approved.ID)+"/capture", "", struct{}{})

	switch {
	case refusedFor(err, "ORDER_ALREADY_CAPTURED"):
		return get[order](ctx, c, orderPath(approved.ID))
	case refusedFor(err, "INSTRUMENT_DECLINED", "PAYER_ACTION_REQUIRED", "ORDER_NOT_APPROVED"):
		// The shopper can go back to PayPal and pay in another way...
		return approved, nil
	}

	return taken, err
}

func result(current order, err error) (payment.Payment, error) {
	// PayPal forgets orders that nobody approved, and doesn't show one
	// environment's orders to the other. Neither can be paid anymore...
	if notFound(err) {
		return payment.Payment{Status: payment.Canceled}, nil
	}
	if err != nil {
		return payment.Payment{}, err
	}

	return current.payment()
}

// Cancel makes sure that Slate never captures the payment. PayPal has no way
// to withdraw an order, but takes no money for one that isn't captured.
func (p Provider) Cancel(ctx context.Context, ref string) (ended payment.Payment, err error) {
	c, err := p.connect(ctx)
	if err != nil {
		return ended, err
	}

	err = exclusively(ctx, ref, func(ctx context.Context) error {
		current, err := get[order](ctx, c, orderPath(ref))
		if ended, err = result(current, err); err != nil {
			return err
		}

		if _, captured := current.captured(); captured || ended.Status != payment.Pending {
			return nil
		}

		ended.Status = payment.Canceled

		return cache.Put(ctx, stoppedKey(ref), true, 7*24*time.Hour)
	})

	return ended, err
}

// exclusively keeps a payment from being captured while it is being canceled.
func exclusively(ctx context.Context, ref string, work func(ctx context.Context) error) error {
	return cache.Lock("paypal-order:"+ref, 3*time.Minute).BlockRun(ctx, 20*time.Second, work)
}

func stoppedKey(ref string) string { return "paypal-stopped:" + ref }

func orderPath(ref string) string { return "/v2/checkout/orders/" + url.PathEscape(ref) }

func (p Provider) Refund(ctx context.Context, refund payment.Refund) (string, error) {
	c, err := p.connect(ctx)
	if err != nil {
		return "", err
	}

	paid, err := get[order](ctx, c, orderPath(refund.PaymentRef))
	if notFound(err) {
		return "", fmt.Errorf("%w: PayPal doesn't know this payment. It was made in another environment or account", payment.ErrRefused)
	}
	if err != nil {
		return "", err
	}

	taken, ok := paid.captured()
	if !ok {
		return "", fmt.Errorf("%w: PayPal took no money for this order", payment.ErrRefused)
	}

	created, err := post[struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}](ctx, c, "/v2/payments/captures/"+url.PathEscape(taken.ID)+"/refund", refund.Key, map[string]any{
		"amount": amountOf(refund.Amount, refund.Currency),
	})
	if err != nil {
		return "", err
	}

	if created.Status == "FAILED" || created.Status == "CANCELLED" {
		return "", fmt.Errorf("%w: the refund %s", payment.ErrRefused, strings.ToLower(created.Status))
	}

	return created.ID, nil
}

func (p Provider) ParseWebhook(ctx context.Context, header http.Header, body []byte) (string, error) {
	var event struct {
		Type     string `json:"event_type"`
		Resource struct {
			ID            string `json:"id"`
			Supplementary struct {
				Related struct {
					OrderID string `json:"order_id"`
				} `json:"related_ids"`
			} `json:"supplementary_data"`
		} `json:"resource"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return "", payment.ErrInvalidWebhook
	}

	if err := p.verify(ctx, header, body); err != nil {
		return "", err
	}

	switch {
	case event.Type == orderApproved:
		return event.Resource.ID, nil
	case strings.HasPrefix(event.Type, "PAYMENT.CAPTURE."):
		return event.Resource.Supplementary.Related.OrderID, nil
	}

	return "", nil
}

// verify asks PayPal whether it sent a webhook.
func (p Provider) verify(ctx context.Context, header http.Header, body []byte) error {
	settings, err := module.Load(ctx, id)
	if err != nil {
		return err
	}

	signature := map[string]any{
		"auth_algo":         header.Get("Paypal-Auth-Algo"),
		"cert_url":          header.Get("Paypal-Cert-Url"),
		"transmission_id":   header.Get("Paypal-Transmission-Id"),
		"transmission_sig":  header.Get("Paypal-Transmission-Sig"),
		"transmission_time": header.Get("Paypal-Transmission-Time"),
		"webhook_id":        settings["webhook_id"],
	}
	for _, value := range signature {
		if value == "" {
			return payment.ErrInvalidWebhook
		}
	}

	signed, err := json.Marshal(signature)
	if err != nil {
		return err
	}

	// The signature covers the exact bytes that PayPal sent, and encoding the
	// event again would change them...
	question := slices.Concat(signed[:len(signed)-1], []byte(`,"webhook_event":`), body, []byte("}"))

	c, err := p.connect(ctx)
	if err != nil {
		return err
	}

	verdict, err := call[struct {
		Status string `json:"verification_status"`
	}](ctx, c, func(http *httpclient.Client) (*httpclient.Response, error) {
		return http.Body(question, "application/json").Post(ctx, "/v1/notifications/verify-webhook-signature")
	})
	if errors.Is(err, payment.ErrRefused) || err == nil && verdict.Status != "SUCCESS" {
		return payment.ErrInvalidWebhook
	}

	return err
}
