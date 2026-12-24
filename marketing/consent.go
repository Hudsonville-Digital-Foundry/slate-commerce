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

		lifted, err := model.Query[models.EmailSuppression]().WhereEq("email", email).
			WhereEq("reason", models.SuppressedUnsubscribed).Delete(ctx)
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

// Subscribers counts the people who agreed to marketing emails.
func Subscribers(ctx context.Context) (int64, error) {
	return db.SelectOne[int64](ctx, `
		select count(*) from customers c where c.accepts_marketing and c.email is not null
		and not exists (select 1 from email_suppressions s where s.email = c.email)`)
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
