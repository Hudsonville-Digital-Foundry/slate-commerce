package storefront

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	settings "github.com/hudsonville-digital-foundry/slate-commerce/modules/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type rewardsAnswer struct {
	Points   int64    `json:"points"`
	Currency string   `json:"currency"`
	Rewards  []reward `json:"rewards"`
	// Coupons are what the customer got for points and hasn't used.
	Coupons []coupon       `json:"coupons"`
	Changes []pointsChange `json:"changes"`
	// Standing is nil when the store has no levels.
	Standing *standing `json:"standing"`
	// Birthday is nil when the store gives nothing for it.
	Birthday *birthday `json:"birthday"`
	// Referral is nil when the store gives nothing for bringing friends.
	Referral *referral `json:"referral"`
}

type standing struct {
	Level string `json:"level"`
	Spent int64  `json:"spent"`
	// Multiplier is how many times the usual points this level earns.
	Multiplier float64    `json:"multiplier"`
	Next       *nextLevel `json:"next"`
}

type nextLevel struct {
	Name  string `json:"name"`
	Spend int64  `json:"spend"`
}

type birthday struct {
	Date   string `json:"date"`
	Points int64  `json:"points"`
}

type referral struct {
	Code         string `json:"code"`
	Points       int64  `json:"points"`
	FriendPoints int64  `json:"friend_points"`
	TakesCode    bool   `json:"takes_code"`
}

type reward struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Points int64  `json:"points"`
	Amount int64  `json:"amount"`
	// Kind is amount, percentage, or free_item.
	Kind       string `json:"kind"`
	PercentOff int64  `json:"percent_off"`
	limits
	// Gives is credit, coupon, or nothing when only staff can give it.
	Gives string `json:"gives"`
}

type limits struct {
	AppliesTo    []models.Goods `json:"applies_to"`
	HighestPrice int64          `json:"highest_price"`
	MostOff      int64          `json:"most_off"`
}

type coupon struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
	limits
}

func limitsOf(goods []models.Goods, highestPrice, mostOff int64) limits {
	named := []models.Goods{}
	for _, g := range goods {
		if g.Name != "" {
			named = append(named, g)
		}
	}

	return limits{named, highestPrice, mostOff}
}

func givesOnline(r models.Reward) string {
	switch {
	case r.Coupon():
		return "coupon"
	case r.Online():
		return "credit"
	}

	return ""
}

type pointsChange struct {
	Points     int64     `json:"points"`
	Note       string    `json:"note"`
	HappenedAt time.Time `json:"happened_at"`
}

func ShowRewards(r *web.Request) *web.Response {
	return withRewards(r, func(models.Customer) error { return nil })
}

// withRewards answers with the customer's points as they are after a change.
func withRewards(r *web.Request, change func(customer models.Customer) error) *web.Response {
	return signedIn(r, func(customer models.Customer) *web.Response {
		on, err := module.Enabled(r, settings.ID)
		if err != nil {
			return web.Fail(err)
		}

		program, err := rewards.Program(r)
		if err != nil {
			return web.Fail(err)
		}
		if !on || program == nil {
			return web.Abortf(http.StatusNotFound, "This store has no rewards.")
		}

		if err := change(customer); err != nil {
			return problems.Fail(err)
		}

		if customer, err = model.Find[models.Customer](r, customer.ID); err != nil {
			return web.Fail(err)
		}

		points, err := rewards.Balance(r, customer.ID)
		if err != nil {
			return web.Fail(err)
		}

		available, err := rewards.Available(r)
		if err != nil {
			return web.Fail(err)
		}

		goods := make([][]models.Goods, len(available))
		for i, a := range available {
			goods[i] = a.AppliesTo.V
		}
		if err := catalog.NameGoods(r, goods...); err != nil {
			return web.Fail(err)
		}

		coupons, err := rewards.Coupons(r, customer.ID)
		if err != nil {
			return web.Fail(err)
		}

		entries, err := rewards.Entries(r, customer.ID)
		if err != nil {
			return web.Fail(err)
		}

		answer := rewardsAnswer{Points: points, Currency: store.From(r).Currency, Rewards: []reward{}, Coupons: []coupon{}, Changes: []pointsChange{}}
		for _, a := range available {
			answer.Rewards = append(answer.Rewards, reward{
				ID: a.ID, Name: a.Name, Points: a.Points, Amount: a.Amount, Kind: a.Kind, PercentOff: a.PercentOff,
				limits: limitsOf(a.AppliesTo.V, a.HighestPrice, a.MostOff), Gives: givesOnline(a),
			})
		}
		for _, c := range coupons {
			answer.Coupons = append(answer.Coupons, coupon{c.ID, c.Codes[0].Code, c.Title, limitsOf(c.AppliesTo.V, c.HighestPrice, c.MostOff)})
		}
		for _, e := range entries {
			// What staff write is for staff...
			note := e.Note
			if e.Kind == models.PointsAdjusted {
				note = "Changed by the store"
			}
			answer.Changes = append(answer.Changes, pointsChange{e.Points, note, e.HappenedAt})
		}

		if err := addExtras(r, program, customer, &answer); err != nil {
			return web.Fail(err)
		}

		return web.JSON(answer)
	})
}

func addExtras(ctx context.Context, program *models.RewardProgram, customer models.Customer, answer *rewardsAnswer) error {
	s, err := rewards.StandingOf(ctx, program, customer.ID)
	if err != nil {
		return err
	}

	if s != nil {
		answer.Standing = &standing{Spent: s.Spent, Multiplier: 1}
		if s.Level != nil {
			answer.Standing.Level, answer.Standing.Multiplier = s.Level.Name, float64(s.Level.MultiplierMilli)/1000
		}
		if s.Next != nil {
			answer.Standing.Next = &nextLevel{s.Next.Name, s.Next.Spend}
		}
	}

	if program.BirthdayPoints > 0 {
		answer.Birthday = &birthday{customer.Birthday, program.BirthdayPoints}
	}

	if !program.Refers() {
		return nil
	}

	code, err := rewards.ReferralCode(ctx, customer)
	if err != nil {
		return err
	}

	isNew, err := rewards.MayBeReferred(ctx, customer.ID)
	answer.Referral = &referral{code, program.ReferrerPoints, program.FriendPoints, isNew}

	return err
}

type birthdayForm struct {
	Birthday string `json:"birthday"`
}

func (f *birthdayForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Birthday, rule.Required, rule.Max(5)))
}

func UpdateBirthday(r *web.Request) *web.Response {
	return withRewards(r, func(customer models.Customer) error {
		f, err := r.Validate[birthdayForm]()
		if err != nil {
			return err
		}

		return rewards.SetOwnBirthday(r, &customer, f.Birthday)
	})
}

type referralForm struct {
	Code string `json:"code"`
}

func (f *referralForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Code, rule.Required, rule.Max(20)))
}

func StoreReferral(r *web.Request) *web.Response {
	return withRewards(r, func(customer models.Customer) error {
		f, err := r.Validate[referralForm]()
		if err != nil {
			return err
		}

		return rewards.ReferByCode(r, customer.ID, f.Code)
	})
}

type redemptionForm struct {
	RewardID int64  `json:"reward_id"`
	Key      string `json:"key"`
}

func (f *redemptionForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.RewardID, rule.Required), rule.Field(&f.Key, rule.Required, rule.Max(100)))
}

// StoreRedemption turns points into store credit or a coupon. Staff give the
// other rewards in person.
func StoreRedemption(r *web.Request) *web.Response {
	return withRewards(r, func(customer models.Customer) error {
		f, err := r.Validate[redemptionForm]()
		if err != nil {
			return err
		}

		return rewards.Redeem(r, rewards.Redemption{
			CustomerID: customer.ID, RewardID: f.RewardID, Online: true, Key: fmt.Sprintf("customer:%d:%s", customer.ID, f.Key),
		})
	})
}

// DestroyCoupon gives the points back for a coupon that wasn't used.
func DestroyCoupon(r *web.Request) *web.Response {
	return withRewards(r, func(customer models.Customer) error {
		id, _ := strconv.ParseInt(r.PathValue("coupon"), 10, 64)

		return rewards.Return(r, customer.ID, id, nil)
	})
}
