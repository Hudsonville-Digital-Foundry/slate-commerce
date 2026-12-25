package marketing

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	netmail "net/mail"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// tolerance keeps someone from sending an old webhook again.
const tolerance = 5 * time.Minute

var (
	ErrNoWebhooks     = errors.New("no webhooks are expected")
	ErrInvalidWebhook = errors.New("the webhook isn't from the mail provider")
)

// webhookSettings has the secret. Every store sends with the same provider, so
// the first one has it for all.
func webhookSettings(ctx context.Context) (models.MarketingSettings, error) {
	return LoadSettings(store.With(ctx, store.First(ctx)))
}

// HearsBounces reports whether the mail provider can tell about bounces.
func HearsBounces(ctx context.Context) (bool, error) {
	settings, err := webhookSettings(ctx)

	return settings.WebhookSecret != nil, err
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
		if _, err := keyOf(one); err != nil {
			return &Problem{"webhook_secret", "Copy the signing secret from Resend. It starts with whsec_."}
		}
	}

	return model.Update(ctx, &settings, map[string]any{"webhook_secret": secret})
}

// Heard takes in what Resend tells about an email that didn't arrive or that
// someone marked as spam.
func Heard(ctx context.Context, header http.Header, body []byte) error {
	settings, err := webhookSettings(ctx)
	if err != nil {
		return err
	}
	if settings.WebhookSecret == nil {
		return ErrNoWebhooks
	}

	now := date.Now(ctx)
	if !slices.ContainsFunc(strings.Fields(settings.WebhookSecret.Value), func(secret string) bool { return signed(header, body, secret, now) }) {
		return ErrInvalidWebhook
	}

	var event struct {
		Type string `json:"type"`
		Data struct {
			To     []string `json:"to"`
			Bounce struct {
				Type string `json:"type"`
			} `json:"bounce"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		return ErrInvalidWebhook
	}

	reason := ""
	switch event.Type {
	case "email.complained":
		reason = models.SuppressedComplained
	case "email.suppressed":
		reason = models.SuppressedBounced
	case "email.bounced":
		// A full mailbox may have room again tomorrow...
		if event.Data.Bounce.Type == "Permanent" {
			reason = models.SuppressedBounced
		}
	}

	if reason == "" {
		return nil
	}

	for _, to := range event.Data.To {
		if parsed, err := netmail.ParseAddress(to); err == nil {
			to = parsed.Address
		}

		if err := Suppress(ctx, to, reason); err != nil {
			return err
		}
	}

	return nil
}

func keyOf(secret string) ([]byte, error) {
	encoded, ok := strings.CutPrefix(secret, "whsec_")
	if !ok || encoded == "" {
		return nil, ErrInvalidWebhook
	}

	return base64.StdEncoding.DecodeString(encoded)
}

// signed checks a webhook the way of Svix, which Resend sends them with.
func signed(header http.Header, body []byte, secret string, now time.Time) bool {
	key, err := keyOf(secret)
	if err != nil {
		return false
	}

	id, timestamp := header.Get("svix-id"), header.Get("svix-timestamp")

	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || now.Sub(time.Unix(seconds, 0)).Abs() > tolerance {
		return false
	}

	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + timestamp + "."))
	mac.Write(body)
	want := mac.Sum(nil)

	for candidate := range strings.FieldsSeq(header.Get("svix-signature")) {
		version, signature, _ := strings.Cut(candidate, ",")
		if got, err := base64.StdEncoding.DecodeString(signature); version == "v1" && err == nil && hmac.Equal(got, want) {
			return true
		}
	}

	return false
}
