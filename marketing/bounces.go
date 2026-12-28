package marketing

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/mailers"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

var (
	ErrNoWebhooks     = errors.New("no webhooks are expected")
	ErrInvalidWebhook = errors.New("the webhook isn't from the mail provider")
)

// webhookSettings has the secrets. Every store sends with the same provider, so
// the first one has it for all.
func webhookSettings(ctx context.Context) (models.MarketingSettings, error) {
	return LoadSettings(store.With(ctx, store.First(ctx)))
}

// teller is a service that tells about emails that didn't arrive.
type teller struct {
	// owns reports whether a secret is one of this service.
	owns func(secret string) bool
	// signed reports whether a webhook was signed with a secret.
	signed func(header http.Header, body []byte, secret string, now time.Time) bool
	// read finds the addresses to stop writing to, and why.
	read func(body []byte) ([]lost, error)
}

type lost struct{ email, reason string }

var tellers = map[string]teller{
	mailers.Resend:   {ownsResend, signedByResend, readResend},
	mailers.SendGrid: {ownsSendGrid, signedBySendGrid, readSendGrid},
}

// Webhook is where a service can tell about bounces.
type Webhook struct {
	Service string `json:"service"`
	URL     string `json:"url"`
	// Ready is whether Slate has the secret for it.
	Ready bool `json:"ready"`
}

// Webhooks lists those of the services that send the store's emails. It is
// empty when they go through a mail server that can't tell.
func Webhooks(ctx context.Context) ([]Webhook, error) {
	settings, err := webhookSettings(ctx)
	if err != nil {
		return nil, err
	}

	used, err := services(ctx)
	if err != nil {
		return nil, err
	}

	webhooks := []Webhook{}
	for _, service := range used {
		webhooks = append(webhooks, Webhook{
			Service: service,
			URL:     store.First(ctx).URL + "/api/webhooks/email/" + service,
			Ready:   len(secretsOf(settings, service)) > 0,
		})
	}

	return webhooks, nil
}

func secretsOf(settings models.MarketingSettings, service string) []string {
	if settings.WebhookSecret == nil {
		return nil
	}

	return slices.DeleteFunc(strings.Fields(settings.WebhookSecret.Value), func(secret string) bool { return !tellers[service].owns(secret) })
}

// SetWebhookSecret keeps what the mail provider signs its webhooks with. Each
// account has a secret of its own, so there may be several with spaces between
// them. An empty one stops listening to them.
func SetWebhookSecret(ctx context.Context, secret string) error {
	settings, err := webhookSettings(ctx)
	if err != nil {
		return err
	}

	secret = strings.Join(strings.Fields(secret), " ")
	if secret == "" {
		return model.Update(ctx, &settings, map[string]any{"webhook_secret": nil})
	}

	for one := range strings.FieldsSeq(secret) {
		if !ownsResend(one) && !ownsSendGrid(one) {
			return &Problem{"webhook_secret", "Copy the whole signing secret from Resend, which starts with whsec_, or the verification key from SendGrid."}
		}
	}

	return model.Update(ctx, &settings, map[string]any{"webhook_secret": secret})
}

// Heard takes in what a service tells about emails that didn't arrive or that
// someone marked as spam.
func Heard(ctx context.Context, service string, header http.Header, body []byte) error {
	settings, err := webhookSettings(ctx)
	if err != nil {
		return err
	}

	secrets := secretsOf(settings, service)
	if len(secrets) == 0 {
		return ErrNoWebhooks
	}

	teller, now := tellers[service], date.Now(ctx)
	if !slices.ContainsFunc(secrets, func(secret string) bool { return teller.signed(header, body, secret, now) }) {
		return ErrInvalidWebhook
	}

	found, err := teller.read(body)
	if err != nil {
		return ErrInvalidWebhook
	}

	for _, one := range found {
		if err := Suppress(ctx, one.email, one.reason); err != nil {
			return err
		}
	}

	return nil
}

// recent keeps someone from sending an old webhook again.
func recent(timestamp string, now time.Time, tolerance time.Duration) bool {
	seconds, err := strconv.ParseInt(timestamp, 10, 64)

	return err == nil && now.Sub(time.Unix(seconds, 0)).Abs() <= tolerance
}
