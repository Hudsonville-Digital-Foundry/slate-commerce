// Package rewards is the only code that changes a customer's points. Every
// change is an entry in a ledger, and each entry has a key so that repeating it
// does nothing.
package rewards

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/credit"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Problem is something about a request that has to be corrected.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Program returns the one of the store that ctx is about, or nil when staff
// haven't set it up yet.
func Program(ctx context.Context) (*models.RewardProgram, error) {
	program, err := model.Query[models.RewardProgram]().WhereEq("store_id", store.From(ctx).ID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &program, err
}

// SaveProgram changes how customers earn from now on. Orders that earned
// already keep what they earned.
func SaveProgram(ctx context.Context, changed models.RewardProgram) error {
	if _, err := time.LoadLocation(changed.TimeZone); err != nil || changed.TimeZone == "" || changed.TimeZone == "Local" {
		changed.TimeZone = "UTC"
	}

	if changed.SkippedConnections.V == nil {
		changed.SkippedConnections = db.NewJSON([]int64{})
	}

	changed.StoreID = store.From(ctx).ID

	program, err := Program(ctx)
	if err != nil {
		return err
	}

	if program != nil {
		changed.ID, changed.CreatedAt = program.ID, program.CreatedAt
	}

	return models.Save(ctx, changed.ID, &changed)
}

// Balance is how many points a customer has in the store that ctx is about.
func Balance(ctx context.Context, customerID int64) (int64, error) {
	account, err := accountOf(ctx, customerID)

	return account.Points, err
}

// accountOf returns an empty account for someone who has none in this store.
func accountOf(ctx context.Context, customerID int64) (models.RewardAccount, error) {
	storeID := store.From(ctx).ID

	account, err := model.Query[models.RewardAccount]().WhereEq("store_id", storeID).WhereEq("customer_id", customerID).First(ctx)
	if db.IsNotFound(err) {
		return models.RewardAccount{CustomerID: customerID, StoreID: storeID}, nil
	}

	return account, err
}

// SignedIn remembers that a customer signed in at the store that ctx is about,
// which is how they join its rewards.
func SignedIn(ctx context.Context, customerID int64) error {
	now := date.Now(ctx)

	_, err := db.Exec(ctx, `
		insert into reward_accounts (customer_id, store_id, signed_in_at, created_at, updated_at) values (?, ?, ?, ?, ?)
		on conflict (store_id, customer_id) do update set signed_in_at = excluded.signed_in_at, updated_at = excluded.updated_at`,
		customerID, store.From(ctx).ID, now, now, now)

	return err
}

// add records an entry that wasn't recorded yet, and reports whether it was new.
// Only what an order loses may take a balance below zero.
func add(ctx context.Context, e *models.PointsEntry) (bool, error) {
	if e.HappenedAt.IsZero() {
		e.HappenedAt = date.Now(ctx)
	}

	e.StoreID = store.From(ctx).ID

	return db.TransactionValue(ctx, func(ctx context.Context) (bool, error) {
		// Someone's first points have no account to lock yet, but a customer...
		if _, err := model.Query[models.Customer]().LockForUpdate().Find(ctx, e.CustomerID); err != nil {
			return false, err
		}

		if known, err := model.Query[models.PointsEntry]().WhereEq("store_id", e.StoreID).WhereEq("key", e.Key).Exists(ctx); err != nil || known {
			return false, err
		}

		account, err := accountOf(ctx, e.CustomerID)
		if err != nil {
			return false, err
		}

		if e.Points < 0 && e.Kind != models.PointsOrder && account.Points+e.Points < 0 {
			return false, &Problem{"points", fmt.Sprintf("That takes %d points, and there are %d.", -e.Points, account.Points)}
		}

		if err := model.Create(ctx, e); err != nil {
			return false, err
		}

		account.Points += e.Points

		return true, models.Save(ctx, account.ID, &account)
	})
}

// Adjust is a correction by staff.
func Adjust(ctx context.Context, customerID, points int64, note, key string, userID *int64) error {
	_, err := add(ctx, &models.PointsEntry{
		CustomerID: customerID, Points: points, Kind: models.PointsAdjusted, Note: strings.TrimSpace(note), Key: key, UserID: userID,
	})

	return err
}

// Import gives a customer the points that they had in another system. They get
// them once: if they did before, it returns that entry.
func Import(ctx context.Context, customerID, points int64, note string) (*models.PointsEntry, error) {
	key := fmt.Sprintf("opening:%d", customerID)

	added, err := add(ctx, &models.PointsEntry{CustomerID: customerID, Points: points, Kind: models.PointsImported, Note: note, Key: key})
	if err != nil || added {
		return nil, err
	}

	known, err := model.Query[models.PointsEntry]().WhereEq("store_id", store.From(ctx).ID).WhereEq("key", key).First(ctx)

	return &known, err
}

type Redemption struct {
	CustomerID int64
	RewardID   int64
	// Online gives the customer store credit or a coupon, whichever the reward
	// is. Otherwise staff give it in person.
	Online bool
	Key    string
	// UserID is the member of staff who did it, or nil for the customer.
	UserID *int64
}

// Redeem takes a reward's points and gives the reward.
func Redeem(ctx context.Context, r Redemption) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		reward, err := Rewards(ctx).WhereEq("active", true).LockForUpdate().WhereEq("id", r.RewardID).First(ctx)
		if db.IsNotFound(err) || err == nil && r.Online && !reward.Online() {
			return &Problem{"reward_id", "This reward isn't available anymore."}
		}
		if err != nil {
			return err
		}

		if r.Online && reward.Coupon() {
			if err := checkCoupon(ctx, reward, r.CustomerID); err != nil {
				return err
			}
		}

		entry := models.PointsEntry{
			CustomerID: r.CustomerID, Points: -reward.Points, Kind: models.PointsRedeemed, Note: reward.Name, Key: r.Key,
			RewardID: &reward.ID, UserID: r.UserID,
		}

		added, err := add(ctx, &entry)
		if err != nil || !added || !r.Online {
			return err
		}

		if reward.Coupon() {
			return giveCoupon(ctx, reward, entry)
		}

		return credit.Add(ctx, credit.Entry{
			CustomerID: r.CustomerID, Amount: reward.Amount, Kind: models.CreditReward, Note: reward.Name + " for points",
			Key: fmt.Sprintf("points:%d:%s", reward.StoreID, r.Key), UserID: r.UserID,
		})
	})
}

// Rewards are those of the store that ctx is about.
func Rewards(ctx context.Context) *model.Builder[models.Reward] {
	return model.Query[models.Reward]().WhereEq("store_id", store.From(ctx).ID)
}

// Available lists the rewards that customers can get, cheapest first.
func Available(ctx context.Context) ([]models.Reward, error) {
	return Rewards(ctx).WhereEq("active", true).OrderBy("points").OrderBy("id").Get(ctx)
}

// Entries lists a customer's latest changes.
func Entries(ctx context.Context, customerID int64) ([]models.PointsEntry, error) {
	return model.Query[models.PointsEntry]().With("user").WhereEq("store_id", store.From(ctx).ID).WhereEq("customer_id", customerID).
		OrderByDesc("happened_at").OrderByDesc("id").Limit(50).Get(ctx)
}

func skips(program *models.RewardProgram, order models.Order) bool {
	return order.SyncConnectionID != nil && slices.Contains(program.SkippedConnections.V, *order.SyncConnectionID)
}
