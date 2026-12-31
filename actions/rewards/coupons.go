package rewards

import (
	"context"
	"crypto/rand"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/plans"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/pricing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// SaveReward adds or changes a reward of the store that ctx is about. Only the
// fields that go with its kind count.
func SaveReward(ctx context.Context, reward models.Reward) error {
	switch reward.Kind {
	case models.RewardPercentage:
		reward.Amount = 0
		if reward.PercentOff <= 0 {
			return &Problem{"percent_off", "Enter a percentage above 0."}
		}
	case models.RewardFreeItem:
		reward.Amount, reward.PercentOff, reward.MostOff = 0, 0, 0
	default:
		reward.Kind, reward.PercentOff, reward.MostOff = models.RewardAmount, 0, 0
		if reward.Amount == 0 {
			reward.AppliesTo.V, reward.HighestPrice = nil, 0
		}
	}

	goods, err := catalog.CheckGoods(ctx, reward.AppliesTo.V)
	if err != nil {
		return err
	}

	if reward.Kind == models.RewardFreeItem && len(goods) == 0 && reward.HighestPrice == 0 {
		return &Problem{"applies_to", "Choose which items they can pick from, or set the highest price."}
	}

	reward.StoreID, reward.AppliesTo = store.From(ctx).ID, db.NewJSON(goods)

	return models.Save(ctx, reward.ID, &reward)
}

// checkCoupon makes sure that a customer can do something with a coupon before
// they spend points on it.
func checkCoupon(ctx context.Context, reward models.Reward, customerID int64) error {
	customer, err := model.Find[models.Customer](ctx, customerID)
	if err != nil {
		return err
	}
	if customer.Email == nil {
		return &Problem{"reward_id", "They need an email address to sign in and use this online. Add one first, or give it to them in person."}
	}

	products, err := catalog.Among(ctx, models.OnSale(reward.StoreID), reward.AppliesTo.V)
	if err != nil {
		return err
	}
	if reward.Kind == models.RewardFreeItem {
		if products, err = plans.SoldOnce(ctx, products); err != nil {
			return err
		}
	}
	if reward.HighestPrice > 0 {
		terms, err := pricing.For(ctx, &customerID, nil)
		if err != nil {
			return err
		}
		products = products.WhereRaw("exists (select 1 from variants v where v.product_id = products.id and v.deleted_at is null and " + terms.Within(reward.HighestPrice) + ")")
	}

	some, err := products.Exists(ctx)
	if err == nil && !some {
		return &Problem{"reward_id", "Nothing that this reward is for is on the website right now."}
	}

	return err
}

// giveCoupon makes a code that works once, for the customer who paid for it
// with entry. It keeps what the reward was worth then.
func giveCoupon(ctx context.Context, reward models.Reward, entry models.PointsEntry) error {
	once := 1
	discount := models.Discount{
		StoreID: reward.StoreID, Title: reward.Name, UsageLimit: &once, Active: true,
		AppliesTo: reward.AppliesTo, HighestPrice: reward.HighestPrice, MostOff: reward.MostOff,
		CustomerID: &entry.CustomerID, PointsEntryID: &entry.ID,
	}

	switch reward.Kind {
	case models.RewardPercentage:
		discount.Kind, discount.Value = models.DiscountPercentage, reward.PercentOff
	case models.RewardFreeItem:
		discount.Kind = models.DiscountFreeItem
	default:
		discount.Kind, discount.Value = models.DiscountFixedAmount, reward.Amount
	}

	if err := model.Create(ctx, &discount); err != nil {
		return err
	}

	return model.Create(ctx, &models.DiscountCode{DiscountID: discount.ID, Code: "REWARD-" + rand.Text()[:10]})
}

// Coupons lists what a customer got for points in the store that ctx is about,
// and hasn't used.
func Coupons(ctx context.Context, customerID int64) ([]models.Discount, error) {
	coupons, err := unused(ctx, customerID).With("codes").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	goods := make([][]models.Goods, len(coupons))
	for i, c := range coupons {
		goods[i] = c.AppliesTo.V
	}

	return coupons, catalog.NameGoods(ctx, goods...)
}

func unused(ctx context.Context, customerID int64) *model.Builder[models.Discount] {
	return model.Query[models.Discount]().WhereEq("store_id", store.From(ctx).ID).WhereEq("customer_id", customerID).
		WhereEq("active", true).WhereEq("used_count", 0)
}

// Return takes back a coupon that wasn't used, and gives the customer their
// points again.
func Return(ctx context.Context, customerID, couponID int64, userID *int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		coupon, err := unused(ctx, customerID).WhereEq("id", couponID).LockForUpdate().First(ctx)
		if db.IsNotFound(err) || err == nil && coupon.PointsEntryID == nil {
			return &Problem{"coupon_id", "This coupon has been used already, or it's in an order that isn't paid yet."}
		}
		if err != nil {
			return err
		}

		paid, err := model.Find[models.PointsEntry](ctx, *coupon.PointsEntryID)
		if err != nil {
			return err
		}

		// It stays in the database, because an order that was canceled can refer to it...
		if err := model.Update(ctx, &coupon, db.Values{"active": false}); err != nil {
			return err
		}

		_, err = add(ctx, &models.PointsEntry{
			CustomerID: customerID, Points: -paid.Points, Kind: models.PointsReturned, Note: "Returned: " + coupon.Title,
			Key: fmt.Sprintf("return:%d", coupon.ID), RewardID: paid.RewardID, UserID: userID,
		})

		return err
	})
}
