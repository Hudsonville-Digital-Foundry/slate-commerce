package stripe

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
)

// chargeKey is where a charge says which one of Slate's it is.
const chargeKey = "slate_charge"

// charged reports whether a payment was taken from a saved card, and not on
// Stripe's page.
func charged(ref string) bool { return strings.HasPrefix(ref, "pi_") }

func intentURL(ref string) string { return apiURL + "/payment_intents/" + url.PathEscape(ref) }

type intent struct {
	ID       string            `json:"id"`
	Status   string            `json:"status"`
	Amount   int64             `json:"amount"`
	Currency string            `json:"currency"`
	Metadata map[string]string `json:"metadata"`
}

func (i intent) payment() payment.Payment {
	status := payment.Pending

	switch i.Status {
	case "succeeded":
		status = payment.Paid
	// Nobody is there to try another card or to confirm it...
	case "canceled", "requires_payment_method", "requires_action":
		status = payment.Canceled
	}

	return payment.Payment{Status: status, Amount: i.Amount, Currency: strings.ToUpper(i.Currency)}
}

// Stripe charges a card for a customer, so Slate remembers the two together.
func splitCard(card string) (customer, method string, err error) {
	customer, method, ok := strings.Cut(card, "/")
	if !ok {
		return "", "", payment.ErrDeclined
	}

	return customer, method, nil
}

func (Provider) AskCard(ctx context.Context, req payment.CardRequest) (payment.Session, error) {
	form := url.Values{
		"mode":                            {"setup"},
		"currency":                        {strings.ToLower(req.Currency)},
		"success_url":                     {req.ReturnURL},
		"cancel_url":                      {req.CancelURL},
		"allowed_payment_method_types[0]": {"card"},
		"wallet_options[link][display]":   {"never"},
	}

	if customer, _, err := splitCard(req.Card); err == nil {
		form.Set("customer", customer)
	} else {
		form.Set("customer_creation", "always")
	}

	client, err := connect(ctx)
	if err != nil {
		return payment.Session{}, err
	}

	created, err := read[session](client.Header("Idempotency-Key", req.Key).Form(form).Post(ctx, apiURL+"/checkout/sessions"))

	return payment.Session{Ref: created.ID, URL: created.URL}, err
}

type savedCard struct {
	Customer      string `json:"customer"`
	PaymentMethod *struct {
		ID   string `json:"id"`
		Card struct {
			Brand string `json:"brand"`
			Last4 string `json:"last4"`
		} `json:"card"`
	} `json:"payment_method"`
}

func (Provider) Kept(ctx context.Context, ref string) (payment.Card, error) {
	client, err := connect(ctx)
	if err != nil {
		return payment.Card{}, err
	}

	found, err := read[struct {
		Status        string     `json:"status"`
		PaymentIntent *savedCard `json:"payment_intent"`
		SetupIntent   *savedCard `json:"setup_intent"`
	}](client.Get(ctx, sessionURL(ref)+"?expand[]=payment_intent.payment_method&expand[]=setup_intent.payment_method"))
	if err != nil || found.Status != "complete" {
		return payment.Card{}, err
	}

	saved := found.PaymentIntent
	if saved == nil {
		saved = found.SetupIntent
	}
	if saved == nil || saved.PaymentMethod == nil || saved.Customer == "" {
		return payment.Card{}, nil
	}

	return payment.Card{Ref: saved.Customer + "/" + saved.PaymentMethod.ID, Label: label(saved.PaymentMethod.Card.Brand, saved.PaymentMethod.Card.Last4)}, nil
}

func label(brand, last4 string) string {
	names := map[string]string{
		"amex": "American Express", "diners": "Diners Club", "discover": "Discover", "jcb": "JCB",
		"mastercard": "Mastercard", "unionpay": "UnionPay", "visa": "Visa",
	}

	name, ok := names[brand]
	if !ok {
		name = "Card"
	}

	if last4 == "" {
		return name
	}

	return name + " ending in " + last4
}

func (Provider) Charge(ctx context.Context, charge payment.Charge) (string, payment.Payment, error) {
	customer, method, err := splitCard(charge.Card)
	if err != nil {
		return "", payment.Payment{}, err
	}

	client, err := connect(ctx)
	if err != nil {
		return "", payment.Payment{}, err
	}

	// Stripe forgets idempotency keys after a day, so look for the charge first...
	if charge.Repeated {
		recent, err := read[struct {
			Data []intent `json:"data"`
		}](client.Get(ctx, apiURL+"/payment_intents?limit=100&customer="+url.QueryEscape(customer)))
		if err != nil {
			return "", payment.Payment{}, err
		}

		for _, i := range recent.Data {
			if i.Metadata[chargeKey] == charge.Key {
				return outcome(i)
			}
		}
	}

	created, err := read[intent](client.Header("Idempotency-Key", charge.Key).Form(url.Values{
		"amount":                          {strconv.FormatInt(charge.Amount, 10)},
		"currency":                        {strings.ToLower(charge.Currency)},
		"customer":                        {customer},
		"payment_method":                  {method},
		"off_session":                     {"true"},
		"confirm":                         {"true"},
		"description":                     {"Order " + charge.Reference},
		"metadata[" + chargeKey + "]":     {charge.Key},
		"allowed_payment_method_types[0]": {"card"},
	}).Post(ctx, apiURL+"/payment_intents"))
	if refused, ok := errors.AsType[*refusal](err); ok && refused.status == http.StatusPaymentRequired {
		return "", payment.Payment{}, fmt.Errorf("%w (%s: %s)", payment.ErrDeclined, refused.Code, refused.Message)
	}
	if err != nil {
		return "", payment.Payment{}, err
	}

	return outcome(created)
}

func outcome(i intent) (string, payment.Payment, error) {
	result := i.payment()

	switch result.Status {
	case payment.Paid:
		return i.ID, result, nil
	case payment.Canceled:
		return i.ID, result, payment.ErrDeclined
	}

	return i.ID, result, fmt.Errorf("stripe: the charge %s is still %s", i.ID, i.Status)
}
