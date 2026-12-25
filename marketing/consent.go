package marketing

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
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

// agreed is a condition that a customer, whom a query calls by a name such as
// c, wants marketing emails from a store. People agree to each store's emails
// separately.
func agreed(storeID int64, customer string) string {
	if storeID == models.FirstStore {
		return customer + ".accepts_marketing"
	}

	return fmt.Sprintf("exists (select 1 from marketing_subscriptions w where w.customer_id = %s.id and w.store_id = %d)", customer, storeID)
}

// suppressed is a condition that an address gets no emails from a store.
func suppressed(storeID int64, email string) string {
	return fmt.Sprintf("exists (select 1 from email_suppressions x where x.email = %s and coalesce(x.store_id, %d) = %[2]d)", email, storeID)
}

// Subscribed reports whether an address gets marketing emails from the store
// that ctx is about.
func Subscribed(ctx context.Context, email string) (bool, error) {
	storeID := store.From(ctx).ID

	return db.SelectOne[bool](ctx, "select exists (select 1 from customers c where c.email = ? and "+
		agreed(storeID, "c")+" and not "+suppressed(storeID, "c.email")+")", normalize(email))
}

// SetAgreed writes down whether a customer wants emails from the store that ctx
// is about, and reports whether that changed. Subscribe and Unsubscribe also
// keep the proof, so only use it for what another system knew.
func SetAgreed(ctx context.Context, email string, agrees bool) (bool, error) {
	email, now, storeID := normalize(email), date.Now(ctx), store.From(ctx).ID

	sql, args := "update customers set accepts_marketing = ?, updated_at = ? where email = ? and accepts_marketing <> ?", []any{agrees, now, email, agrees}

	switch {
	case storeID == models.FirstStore:
	case agrees:
		sql = `insert into marketing_subscriptions (store_id, customer_id, created_at, updated_at)
			select ?, id, ?, ? from customers where email = ? on conflict do nothing`
		args = []any{storeID, now, now, email}
	default:
		sql = "delete from marketing_subscriptions where store_id = ? and customer_id in (select id from customers where email = ?)"
		args = []any{storeID, email}
	}

	result, err := db.Exec(ctx, sql, args...)
	if err != nil {
		return false, err
	}

	changed, err := result.RowsAffected()

	return changed > 0, err
}

// Subscribe records that someone agreed to marketing emails, also when they
// unsubscribed before. Only call it when they said so themselves.
func Subscribe(ctx context.Context, email, source, wording string) error {
	email, storeID := normalize(email), store.From(ctx).ID

	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, _, err := model.FirstOrCreate[models.Customer](ctx, db.Values{"email": email}, db.Values{}); err != nil {
			return err
		}

		// Staff can say that an address works again, such as a mailbox that was full.
		// Whoever is signed in got a code there, and may take back a complaint too...
		reasons := []string{}
		if source == SourceStaff || source == SourceAccount {
			reasons = append(reasons, models.SuppressedBounced)
		}
		if source == SourceAccount {
			reasons = append(reasons, models.SuppressedComplained)
		}

		result, err := db.Exec(ctx, "delete from email_suppressions where email = ? and (store_id = ? or store_id is null and reason = any(?))", email, storeID, reasons)
		if err != nil {
			return err
		}

		lifted, err := result.RowsAffected()
		if err != nil {
			return err
		}

		added, err := SetAgreed(ctx, email, true)
		if err != nil || !added && lifted == 0 {
			return err
		}

		return model.Create(ctx, &models.MarketingConsent{StoreID: storeID, Email: email, Granted: true, Source: source, Wording: wording})
	})
}

// Unsubscribe stops the marketing emails of one store to an address, also when
// no customer has it.
func Unsubscribe(ctx context.Context, email, source string) error {
	email, storeID := normalize(email), store.From(ctx).ID

	return db.Transaction(ctx, func(ctx context.Context) error {
		_, added, err := model.FirstOrCreate[models.EmailSuppression](ctx, db.Values{"email": email, "store_id": storeID}, db.Values{"reason": models.SuppressedUnsubscribed})
		if err != nil {
			return err
		}

		changed, err := SetAgreed(ctx, email, false)
		if err != nil || !added && !changed {
			return err
		}

		// Paying for a cart later mustn't subscribe them again...
		if _, err := db.Exec(ctx, "update carts set accepts_marketing = false where email = ? and store_id = ?", email, storeID); err != nil {
			return err
		}

		return model.Create(ctx, &models.MarketingConsent{StoreID: storeID, Email: email, Source: source})
	})
}

// Suppressed reports whether an address must not get marketing emails from the
// store that ctx is about.
func Suppressed(ctx context.Context, email string) (bool, error) {
	reason, err := Suppression(ctx, email)

	return reason != "", err
}

// Suppression is why an address gets no marketing emails from the store that
// ctx is about, or empty. What goes for every store comes first.
func Suppression(ctx context.Context, email string) (string, error) {
	found, err := db.Select[string](ctx, `
		select reason from email_suppressions where email = ? and (store_id is null or store_id = ?)
		order by store_id nulls first limit 1`, normalize(email), store.From(ctx).ID)
	if err != nil || len(found) == 0 {
		return "", err
	}

	return found[0], nil
}

// Suppress stops the emails of every store to an address that can't get them,
// or whose owner complained. Only the owner can undo a complaint, so it stays
// when the address bounces too.
func Suppress(ctx context.Context, email, reason string) error {
	email = normalize(email)

	return db.Transaction(ctx, func(ctx context.Context) error {
		_, err := db.Exec(ctx, `
			insert into email_suppressions (email, reason, created_at, updated_at) values (?, ?, now(), now())
			on conflict (email) where store_id is null do update set reason = excluded.reason, updated_at = now()
			where email_suppressions.reason not in (excluded.reason, ?)`, email, reason, models.SuppressedComplained)
		if err != nil || reason != models.SuppressedComplained {
			return err
		}

		stores, err := store.All(ctx)
		if err != nil {
			return err
		}

		// Someone who takes the complaint back does so for one store...
		for _, s := range stores {
			if err := Unsubscribe(store.With(ctx, s), email, SourceComplaint); err != nil {
				return err
			}
		}

		return nil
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
