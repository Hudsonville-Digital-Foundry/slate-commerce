package marketing

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Where someone agreed to marketing emails, or stopped them.
const (
	SourceCheckout = "checkout"
	SourceAccount  = "account"
	SourceStaff    = "staff"
	SourceEmail    = "email"
	SourceSignup   = "signup"
	// SourceComplaint is someone who marked an email as spam.
	SourceComplaint = "complaint"
)

// Subscribe records that someone agreed to marketing emails, also when they
// unsubscribed before. Only call it when they said so themselves.
func Subscribe(ctx context.Context, email, source, wording string) error {
	email = normalize(email)

	return db.Transaction(ctx, func(ctx context.Context) error {
		customer, _, err := model.FirstOrCreate[models.Customer](ctx, db.Values{"email": email}, db.Values{})
		if err != nil {
			return err
		}

		// Staff can say that an address works again, such as a mailbox that was full.
		// Whoever is signed in got a code there, and may take back a complaint too...
		reasons := []string{models.SuppressedUnsubscribed}
		if source == SourceStaff || source == SourceAccount {
			reasons = append(reasons, models.SuppressedBounced)
		}
		if source == SourceAccount {
			reasons = append(reasons, models.SuppressedComplained)
		}

		lifted, err := model.Query[models.EmailSuppression]().WhereEq("email", email).WhereIn("reason", reasons).Delete(ctx)
		if err != nil || customer.AcceptsMarketing && lifted == 0 {
			return err
		}

		if err := model.Update(ctx, &customer, db.Values{"accepts_marketing": true}); err != nil {
			return err
		}

		return model.Create(ctx, &models.MarketingConsent{Email: email, Granted: true, Source: source, Wording: wording})
	})
}

// Unsubscribe stops marketing emails to an address, also when no customer
// has it.
func Unsubscribe(ctx context.Context, email, source string) error {
	email = normalize(email)

	return db.Transaction(ctx, func(ctx context.Context) error {
		_, added, err := model.FirstOrCreate[models.EmailSuppression](ctx, db.Values{"email": email}, db.Values{"reason": models.SuppressedUnsubscribed})
		if err != nil {
			return err
		}

		changed, err := model.Query[models.Customer]().WhereEq("email", email).WhereEq("accepts_marketing", true).
			Update(ctx, db.Values{"accepts_marketing": false})
		if err != nil {
			return err
		}

		if !added && changed == 0 {
			return nil
		}

		// Paying for a cart later mustn't subscribe them again...
		if _, err := db.Exec(ctx, "update carts set accepts_marketing = false where email = ?", email); err != nil {
			return err
		}

		return model.Create(ctx, &models.MarketingConsent{Email: email, Source: source})
	})
}

// Suppressed reports whether an address must not get marketing emails.
func Suppressed(ctx context.Context, email string) (bool, error) {
	return model.Query[models.EmailSuppression]().WhereEq("email", normalize(email)).Exists(ctx)
}

// Suppression is why an address gets no marketing emails, or empty.
func Suppression(ctx context.Context, email string) (string, error) {
	found, err := model.Query[models.EmailSuppression]().WhereEq("email", normalize(email)).Get(ctx)
	if err != nil || len(found) == 0 {
		return "", err
	}

	return found[0].Reason, nil
}

// Suppress stops emails to an address that can't get them, or whose owner
// complained. Only the owner can undo a complaint, so it stays when the
// address bounces too.
func Suppress(ctx context.Context, email, reason string) error {
	email = normalize(email)

	return db.Transaction(ctx, func(ctx context.Context) error {
		result, err := db.Exec(ctx, `
			insert into email_suppressions (email, reason, created_at, updated_at) values (?, ?, now(), now())
			on conflict (email) do update set reason = excluded.reason, updated_at = now()
			where email_suppressions.reason not in (excluded.reason, ?)`, email, reason, models.SuppressedComplained)
		if err != nil || reason != models.SuppressedComplained {
			return err
		}

		if changed, err := result.RowsAffected(); err != nil || changed == 0 {
			return err
		}

		if _, err := model.Query[models.Customer]().WhereEq("email", email).Update(ctx, db.Values{"accepts_marketing": false}); err != nil {
			return err
		}

		if _, err := db.Exec(ctx, "update carts set accepts_marketing = false where email = ?", email); err != nil {
			return err
		}

		return model.Create(ctx, &models.MarketingConsent{Email: email, Source: SourceComplaint})
	})
}

func subscribeAtCheckout(ctx context.Context, order models.Order) error {
	settings, err := LoadSettings(ctx)
	if err != nil {
		return err
	}

	return Subscribe(ctx, order.Email, SourceCheckout, settings.ConsentText)
}

func normalize(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
