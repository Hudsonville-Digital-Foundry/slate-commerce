package marketing

import (
	"context"
	"crypto/rand"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	// confirmable is how long the link in a confirmation email works.
	confirmable = 7 * 24 * time.Hour
	// Signups that nobody confirmed are forgotten after this.
	forgotten = 30 * 24 * time.Hour
)

// Confirmation asks someone whether they meant to sign up.
type Confirmation struct {
	Store         string
	Wording       string
	URL           string
	PostalAddress string

	envelope
}

func (c Confirmation) Build() mail.Message {
	return c.address(mail.Message{Subject: "Confirm that you want emails from " + c.Store, View: "mails.marketing-confirm", Data: c})
}

// SignUp emails someone who filled in a signup form. The caller can't tell
// whether they are a subscriber already, or why they get no email.
func SignUp(ctx context.Context, email string) error {
	settings, err := LoadSettings(ctx)
	if err != nil {
		return err
	}
	if !settings.SignupForm {
		return &Problem{"email", "This store doesn't take signups now."}
	}

	email, shop := normalize(email), store.From(ctx)

	reason, err := Suppression(ctx, email)
	if err != nil || reason != "" && reason != models.SuppressedUnsubscribed {
		return err
	}

	// Each email makes the next one wait four times longer, so that nobody can
	// fill someone else's inbox. The link stays the same, so older ones work too...
	now := date.Now(ctx)
	tokens, err := db.Select[string](ctx, `
		insert into marketing_signups as s (store_id, email, token, wording, requests, requested_at, created_at, updated_at)
		values (?, ?, ?, ?, 1, ?, ?, ?)
		on conflict (store_id, email) do update set wording = excluded.wording, requests = s.requests + 1,
			requested_at = excluded.requested_at, confirmed_at = null, updated_at = excluded.updated_at
		where s.requested_at + interval '10 minutes' * power(4, least(s.requests - 1, 5)) <= excluded.requested_at
		returning token`,
		shop.ID, email, rand.Text(), settings.SignupText, now, now, now)
	if err != nil || len(tokens) == 0 {
		return err
	}

	mailer, err := mailTo(ctx, email)
	if err != nil {
		return err
	}

	around, err := envelopeOf(ctx, settings)
	if err != nil {
		return err
	}

	err = mailer.Send(ctx, Confirmation{
		Store: shop.Name, Wording: settings.SignupText, URL: shop.URL + "/email-signup/" + tokens[0],
		PostalAddress: settings.PostalAddress, envelope: around,
	})
	if err != nil {
		// They can try again right away...
		_, _ = model.Query[models.MarketingSignup]().WhereEq("store_id", shop.ID).WhereEq("email", email).Delete(context.WithoutCancel(ctx))
	}

	return err
}

// Expired reports whether a signup waited too long for its owner.
func Expired(ctx context.Context, signup models.MarketingSignup) bool {
	return signup.ConfirmedAt == nil && signup.RequestedAt.Before(date.Now(ctx).Add(-confirmable))
}

// Confirm subscribes the owner of an address who signed up.
func Confirm(ctx context.Context, signup models.MarketingSignup) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, &signup, db.Values{"confirmed_at": date.Now(ctx)}); err != nil {
			return err
		}

		return Subscribe(ctx, signup.Email, SourceSignup, signup.Wording)
	})
}

// Prune forgets addresses of people who never confirmed them, and of those who
// asked about a product long ago.
func Prune(ctx context.Context) error {
	_, err := model.Query[models.MarketingSignup]().WhereNull("confirmed_at").
		WhereLt("requested_at", date.Now(ctx).Add(-forgotten)).Delete(ctx)
	if err != nil {
		return err
	}

	_, err = model.Query[models.StockAlert]().WhereLt("created_at", date.Now(ctx).Add(-stale)).Delete(ctx)
	if err != nil {
		return err
	}

	_, err = model.Query[models.CopyAlert]().WhereLt("created_at", date.Now(ctx).Add(-stale)).Delete(ctx)

	return err
}
