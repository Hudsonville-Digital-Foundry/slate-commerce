package rewards

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	// late is how many days after a birthday its points still arrive, such as
	// when the server was off.
	late = 6
	// Someone who ordered longer ago than this isn't a new customer.
	newFor = 30 * 24 * time.Hour

	batch = 500
)

// giveExtras gives the points that aren't for an order.
func giveExtras(ctx context.Context, program *models.RewardProgram) error {
	if program.StartsAt.After(date.Now(ctx)) {
		return nil
	}

	if program.JoinPoints > 0 {
		if err := welcome(ctx, program); err != nil {
			return err
		}
	}

	if program.BirthdayPoints > 0 {
		if err := celebrate(ctx, program); err != nil {
			return err
		}
	}

	return rewardReferrals(ctx, program.StoreID)
}

func welcome(ctx context.Context, program *models.RewardProgram) error {
	joined, err := db.Select[int64](ctx, `
		select a.customer_id from reward_accounts a where a.store_id = ? and a.signed_in_at >= ?
			and not exists (select 1 from points_entries p where p.store_id = a.store_id and p.key = 'joined:' || a.customer_id)
		order by a.customer_id limit ?`, program.StoreID, program.StartsAt, batch)
	if err != nil {
		return err
	}

	for _, id := range joined {
		_, err := add(ctx, &models.PointsEntry{
			CustomerID: id, Points: program.JoinPoints, Kind: models.PointsJoined, Note: "Welcome", Key: fmt.Sprintf("joined:%d", id),
		})
		if err != nil {
			return err
		}
	}

	return nil
}

func celebrate(ctx context.Context, program *models.RewardProgram) error {
	now := date.Now(ctx)

	birthdays, err := db.Select[struct {
		ID   int64
		Year int64
	}](ctx, `
		select c.id, extract(year from b.day)::bigint as year
		from `+models.StoreTimeZone(program.StoreID)+` z
		cross join lateral generate_series(
			date_trunc('day', greatest(?::timestamptz, ?::timestamptz) at time zone z.name), ?::timestamptz at time zone z.name, interval '1 day'
		) b(day)
		join customers c on `+models.OnBirthday+`
		join reward_accounts a on a.customer_id = c.id and a.store_id = ?
		where not exists (select 1 from points_entries p where p.store_id = a.store_id and p.key = 'birthday:' || c.id || ':' || extract(year from b.day)::bigint)
		order by c.id limit ?`, now.AddDate(0, 0, -late), program.StartsAt, now, program.StoreID, batch)
	if err != nil {
		return err
	}

	for _, b := range birthdays {
		_, err := add(ctx, &models.PointsEntry{
			CustomerID: b.ID, Points: program.BirthdayPoints, Kind: models.PointsBirthday, Note: "Happy birthday",
			Key: fmt.Sprintf("birthday:%d:%d", b.ID, b.Year),
		})
		if err != nil {
			return err
		}
	}

	return nil
}

// rewardReferrals thanks both once the friend's first order earned something.
func rewardReferrals(ctx context.Context, storeID int64) error {
	ids, err := db.Select[int64](ctx, `
		select r.id from referrals r where r.store_id = ? and r.rewarded_at is null
			and (select sum(points) from points_entries p where p.store_id = r.store_id and p.customer_id = r.customer_id and p.kind = ?) > 0
		order by r.id limit ?`, storeID, models.PointsOrder, batch)
	if err != nil {
		return err
	}

	for _, id := range ids {
		err := db.Transaction(ctx, func(ctx context.Context) error {
			referral, err := model.Query[models.Referral]().LockForUpdate().Find(ctx, id)
			if err != nil || referral.RewardedAt != nil {
				return err
			}

			for _, e := range []models.PointsEntry{
				{CustomerID: referral.ReferrerID, Points: referral.ReferrerPoints, Note: "A friend’s first order", Key: fmt.Sprintf("referrer:%d", id)},
				{CustomerID: referral.CustomerID, Points: referral.FriendPoints, Note: "Welcome from a friend", Key: fmt.Sprintf("friend:%d", id)},
			} {
				if e.Points == 0 {
					continue
				}

				e.Kind = models.PointsReferral
				if _, err := add(ctx, &e); err != nil {
					return err
				}
			}

			return model.Update(ctx, &referral, db.Values{"rewarded_at": date.Now(ctx)})
		})
		if err != nil {
			return err
		}
	}

	return nil
}

// ReferralCode returns what a customer gives to friends, and makes it if they
// have none yet.
func ReferralCode(ctx context.Context, customer models.Customer) (string, error) {
	if customer.ReferralCode != nil {
		return *customer.ReferralCode, nil
	}

	// Two pages may ask at once, and only one of them gets to choose...
	_, err := model.Query[models.Customer]().WhereEq("id", customer.ID).WhereNull("referral_code").
		Update(ctx, db.Values{"referral_code": rand.Text()[:8]})
	if err != nil {
		return "", err
	}

	customer, err = model.Find[models.Customer](ctx, customer.ID)
	if err != nil {
		return "", err
	}

	return *customer.ReferralCode, nil
}

// ReferByCode is for customers who type in the code of a friend.
func ReferByCode(ctx context.Context, customerID int64, code string) error {
	referrer, err := model.Query[models.Customer]().WhereEq("referral_code", strings.ToUpper(strings.Join(strings.Fields(code), ""))).First(ctx)
	if db.IsNotFound(err) {
		return &Problem{"code", "Nobody has this code. Check it and try again."}
	}
	if err != nil {
		return err
	}

	return refer(ctx, customerID, referrer.ID, "code")
}

// Refer records who brought a new customer.
func Refer(ctx context.Context, customerID, referrerID int64) error {
	return refer(ctx, customerID, referrerID, "referrer_id")
}

func refer(ctx context.Context, customerID, referrerID int64, field string) error {
	program, err := Program(ctx)
	if err != nil {
		return err
	}
	if program == nil || !program.Refers() {
		return &Problem{field, "This store doesn't give points for bringing friends."}
	}
	if customerID == referrerID {
		return &Problem{field, "People can't bring themselves in. Enter a friend instead."}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		// Both rows, in a fixed order, so that two friends can't bring each other at once...
		both, err := model.Query[models.Customer]().WhereIn("id", []int64{customerID, referrerID}).OrderBy("id").LockForUpdate().Get(ctx)
		if err != nil {
			return err
		}
		if len(both) != 2 {
			return &Problem{field, "This customer doesn't exist."}
		}

		mutual, err := model.Query[models.Referral]().WhereEq("store_id", program.StoreID).WhereEq("customer_id", referrerID).WhereEq("referrer_id", customerID).Exists(ctx)
		if err != nil {
			return err
		}

		b, err := background(ctx, customerID)

		switch {
		case err != nil:
			return err
		case b.Referred:
			return &Problem{field, "There's already a friend entered here."}
		case mutual:
			return &Problem{field, "Two customers can't bring each other."}
		case b.Regular:
			return &Problem{field, "This is only for new customers, up to 30 days after their first order."}
		}

		return model.Create(ctx, &models.Referral{
			StoreID: program.StoreID, CustomerID: customerID, ReferrerID: referrerID, ReferrerPoints: program.ReferrerPoints, FriendPoints: program.FriendPoints,
		})
	})
}

type history struct {
	Referred bool
	Regular  bool
}

func background(ctx context.Context, customerID int64) (history, error) {
	storeID := store.From(ctx).ID

	return db.SelectOne[history](ctx, `
		select exists (select 1 from referrals where store_id = ? and customer_id = ?) as referred,
			exists (select 1 from orders where store_id = ? and customer_id = ? and paid_at is not null and placed_at < ?) as regular`,
		storeID, customerID, storeID, customerID, date.Now(ctx).Add(-newFor))
}

// MayBeReferred reports whether a customer can still say who brought them.
func MayBeReferred(ctx context.Context, customerID int64) (bool, error) {
	b, err := background(ctx, customerID)

	return !b.Referred && !b.Regular, err
}

// ReferralOf returns who brought a customer, or nil.
func ReferralOf(ctx context.Context, customerID int64) (*models.Referral, error) {
	referral, err := model.Query[models.Referral]().With("referrer").WhereEq("store_id", store.From(ctx).ID).WhereEq("customer_id", customerID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &referral, err
}

// SetBirthday takes a month and a day, such as 02-29, or nothing to forget it.
// The customer gets points for it in the store that ctx is about.
func SetBirthday(ctx context.Context, customer *models.Customer, birthday string) error {
	// 2000 was a leap year...
	if _, err := time.Parse(time.DateOnly, "2000-"+cmp.Or(birthday, "01-01")); err != nil {
		return &Problem{"birthday", "Choose a month and a day."}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, customer, db.Values{"birthday": birthday}); err != nil {
			return err
		}

		now := date.Now(ctx)
		_, err := db.Exec(ctx, "insert into reward_accounts (customer_id, store_id, created_at, updated_at) values (?, ?, ?, ?) on conflict (store_id, customer_id) do nothing",
			customer.ID, store.From(ctx).ID, now, now)

		return err
	})
}

// SetOwnBirthday is for customers. They can't change it later, because each
// birthday is worth points.
func SetOwnBirthday(ctx context.Context, customer *models.Customer, birthday string) error {
	if customer.Birthday != "" && customer.Birthday != birthday {
		return &Problem{"birthday", "You've already entered your birthday. If it's wrong, ask the store to change it."}
	}
	if birthday == "" {
		return &Problem{"birthday", "Choose a month and a day."}
	}

	return SetBirthday(ctx, customer, birthday)
}
