package testpayments

import (
	"context"
	"crypto/rand"
	"fmt"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"

	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Neither card needs anything in the cache, so subscriptions go on after a
// restart.
const (
	goodCard = "good"
	badCard  = "declined"
)

func (Provider) AskCard(ctx context.Context, req payment.CardRequest) (payment.Session, error) {
	if store.From(ctx).Production {
		return payment.Session{}, errProduction
	}

	ref := rand.Text()
	expires := date.Now(ctx).Add(24 * time.Hour)

	return payment.Session{Ref: ref, URL: store.From(ctx).URL + "/test-payments/" + ref}, save(ctx, ref, record{
		Status: payment.Pending, ExpiresAt: expires, Refunds: map[string]string{}, AsksCard: true,
		Request: payment.Request{Key: req.Key, Currency: req.Currency, ReturnURL: req.ReturnURL, CancelURL: req.CancelURL},
	})
}

func (Provider) Kept(ctx context.Context, ref string) (payment.Card, error) {
	found, err := load(ctx, ref)

	switch {
	case err != nil || found.Status != payment.Paid || !found.AsksCard && !found.Request.KeepCard:
		return payment.Card{}, err
	case found.Card == badCard:
		return payment.Card{Ref: badCard, Label: "Test card that gets declined"}, nil
	}

	return payment.Card{Ref: goodCard, Label: "Test card"}, nil
}

func (p Provider) Charge(ctx context.Context, charge payment.Charge) (string, payment.Payment, error) {
	if store.From(ctx).Production {
		return "", payment.Payment{}, fmt.Errorf("%w: %w", payment.ErrRefused, errProduction)
	}

	if charge.Card != goodCard {
		return "", payment.Payment{}, payment.ErrDeclined
	}

	ref := "charge-" + charge.Key
	paid := payment.Payment{Status: payment.Paid, Amount: charge.Amount, Currency: charge.Currency}

	known, err := cache.Has(ctx, "test-payment:"+ref)
	if err != nil || known {
		return ref, paid, err
	}

	return ref, paid, save(ctx, ref, record{
		Status: payment.Paid, Refunds: map[string]string{},
		Request: payment.Request{Key: charge.Key, Reference: charge.Reference, Amount: charge.Amount, Currency: charge.Currency},
	})
}
