package rewards

import (
	"context"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

type channel struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func Index(r *web.Request) *web.Response {
	ctx := store.Managing(r)

	program, err := rewards.Program(ctx)
	if err != nil {
		return web.Fail(err)
	}

	all, err := rewards.Rewards(ctx).OrderBy("points").OrderBy("id").Get(ctx)
	if err != nil {
		return web.Fail(err)
	}

	if err := nameGoods(ctx, all); err != nil {
		return web.Fail(err)
	}

	connections, err := model.Query[models.SyncConnection]().WhereEq("store_id", store.Managed(r).ID).WhereEq("copies_orders", true).WhereRaw("connector <> ?", syncing.SlateConnector).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	channels := []channel{}
	for _, c := range connections {
		channels = append(channels, channel{c.ID, c.Name})
	}

	levels, err := rewards.Levels(ctx)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Rewards/Index", inertia.Props{
		"program": program, "rewards": append([]models.Reward{}, all...), "levels": append([]models.RewardLevel{}, levels...), "channels": channels,
	})
}

type programForm struct {
	RateMilli          int64     `json:"rate_milli"`
	StartsAt           time.Time `json:"starts_at"`
	SkippedConnections []int64   `json:"skipped_connections"`
	JoinPoints         int64     `json:"join_points"`
	BirthdayPoints     int64     `json:"birthday_points"`
	ReferrerPoints     int64     `json:"referrer_points"`
	FriendPoints       int64     `json:"friend_points"`
	LevelMonths        int64     `json:"level_months"`
	TimeZone           string    `json:"time_zone"`
}

func (f *programForm) Rules() validation.Rules {
	extra := rule.Between(int64(0), int64(1_000_000)).Message("Enter a number from 0 to 1,000,000.")

	return validation.For(f,
		rule.Field(&f.RateMilli, rule.Between(int64(0), int64(1_000_000)).Message("Enter a number from 0 to 1000.")),
		rule.Field(&f.StartsAt, rule.Required),
		rule.Field(&f.JoinPoints, extra), rule.Field(&f.BirthdayPoints, extra), rule.Field(&f.ReferrerPoints, extra), rule.Field(&f.FriendPoints, extra),
		rule.Field(&f.LevelMonths, rule.Between(int64(0), int64(120)).Message("Enter a number from 0 to 120.")),
		rule.Field(&f.TimeZone, rule.Max(100)),
	)
}

func UpdateProgram(r *web.Request) *web.Response {
	f, err := r.Validate[programForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, rewards.SaveProgram(store.Managing(r), models.RewardProgram{
		RateMilli: f.RateMilli, StartsAt: f.StartsAt, SkippedConnections: db.NewJSON(f.SkippedConnections),
		JoinPoints: f.JoinPoints, BirthdayPoints: f.BirthdayPoints, ReferrerPoints: f.ReferrerPoints, FriendPoints: f.FriendPoints,
		LevelMonths: f.LevelMonths, TimeZone: f.TimeZone,
	}), "Saved. Customers get their points within a minute or two.")
}

type rewardForm struct {
	Name   string `json:"name"`
	Points int64  `json:"points"`
	// Kind is amount, percentage, or free_item. Without one it's amount.
	Kind       string `json:"kind"`
	Amount     int64  `json:"amount"`
	PercentOff int64  `json:"percent_off"`
	// AppliesTo is what the reward is good for, or empty for everything.
	AppliesTo []models.Goods `json:"applies_to"`
	// HighestPrice leaves out items that cost more, or is 0 for no limit.
	HighestPrice int64 `json:"highest_price"`
	// MostOff is the most that a percentage takes off, or 0 for no limit.
	MostOff int64 `json:"most_off"`
	Active  bool  `json:"active"`
}

func (f *rewardForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(200)),
		rule.Field(&f.Points, rule.Between(int64(1), int64(mostPoints)).Message("Enter how many points it takes.")),
		rule.Field(&f.Kind, rule.In(models.RewardAmount, models.RewardPercentage, models.RewardFreeItem)),
		rule.Field(&f.Amount, rule.Between(int64(0), int64(mostMoney))),
		rule.Field(&f.PercentOff, rule.Between(int64(0), int64(10_000)).Message("Enter a percentage up to 100.")),
		rule.Field(&f.HighestPrice, rule.Between(int64(0), int64(mostMoney))),
		rule.Field(&f.MostOff, rule.Between(int64(0), int64(mostMoney))),
	)
}

// These catch typing mistakes.
const (
	mostPoints = 1_000_000_000
	mostMoney  = 1_000_000_00
)

func Store(r *web.Request) *web.Response { return save(r, models.Reward{}) }

func Update(r *web.Request) *web.Response {
	reward, err := rewards.Rewards(store.Managing(r)).FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	return save(r, reward)
}

func save(r *web.Request, reward models.Reward) *web.Response {
	f, err := r.Validate[rewardForm]()
	if err != nil {
		return web.Fail(err)
	}

	reward.Name, reward.Points, reward.Amount, reward.Active = strings.TrimSpace(f.Name), f.Points, f.Amount, f.Active

	reward.Kind, reward.PercentOff, reward.AppliesTo = f.Kind, f.PercentOff, db.NewJSON(f.AppliesTo)
	reward.HighestPrice, reward.MostOff = f.HighestPrice, f.MostOff

	return respond.Saved(r, rewards.SaveReward(store.Managing(r), reward), "Reward saved.")
}

func Destroy(r *web.Request) *web.Response {
	reward, err := rewards.Rewards(store.Managing(r)).FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &reward), "Reward deleted. Customers keep what they got for their points.")
}

type friend struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Rewarded is true once both have their points.
	Rewarded bool `json:"rewarded"`
}

func emailOf(c models.Customer) string {
	if c.Email == nil {
		return ""
	}

	return *c.Email
}

// Show is a customer's points, for all staff. Only managers see the rest of
// what the store knows about someone.
func Show(r *web.Request) *web.Response {
	customer, err := model.FromRoute[models.Customer](r)
	if err != nil {
		return web.Fail(err)
	}

	ctx := store.Managing(r)

	points, err := rewards.Balance(ctx, customer.ID)
	if err != nil {
		return web.Fail(err)
	}

	entries, err := rewards.Entries(ctx, customer.ID)
	if err != nil {
		return web.Fail(err)
	}

	available, err := rewards.Available(ctx)
	if err != nil {
		return web.Fail(err)
	}

	if err := nameGoods(ctx, available); err != nil {
		return web.Fail(err)
	}

	coupons, err := rewards.Coupons(ctx, customer.ID)
	if err != nil {
		return web.Fail(err)
	}

	program, err := rewards.Program(ctx)
	if err != nil {
		return web.Fail(err)
	}

	standing, err := rewards.StandingOf(ctx, program, customer.ID)
	if err != nil {
		return web.Fail(err)
	}

	referral, err := rewards.ReferralOf(ctx, customer.ID)
	if err != nil {
		return web.Fail(err)
	}

	var referrer *friend
	if referral != nil {
		referrer = &friend{referral.ReferrerID, referral.Referrer.Label(), referral.RewardedAt != nil}
	}

	return inertia.Render("Admin/Rewards/Show", inertia.Props{
		"standing": standing, "referrer": referrer, "refers": program != nil && program.Refers(),
		"customer": map[string]any{
			"id": customer.ID, "name": strings.TrimSpace(customer.FirstName + " " + customer.LastName), "email": emailOf(customer), "phone": customer.Phone,
			"points": points, "store_credit": customer.StoreCredit, "birthday": customer.Birthday,
		},
		"entries": append([]models.PointsEntry{}, entries...), "rewards": append([]models.Reward{}, available...),
		"coupons": append([]models.Discount{}, coupons...),
	})
}

type redemptionForm struct {
	// Key makes a repeated click count once.
	Key      string `json:"key"`
	RewardID int64  `json:"reward_id"`
	// AsCredit is for later. It adds money to the customer's store credit, and
	// gives them a coupon for the website for any other reward.
	AsCredit bool `json:"as_credit"`
}

func (f *redemptionForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Key, rule.Required, rule.Max(100)))
}

func StoreRedemption(r *web.Request) *web.Response {
	customer, err := model.FromRoute[models.Customer](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[redemptionForm]()
	if err != nil {
		return web.Fail(err)
	}

	message := "Points taken. Give them the reward now."
	if f.AsCredit {
		message = "Done. They have it for the next time they shop online."
	}

	return respond.Saved(r, rewards.Redeem(store.Managing(r), rewards.Redemption{
		CustomerID: customer.ID, RewardID: f.RewardID, Online: f.AsCredit, Key: "staff:" + f.Key, UserID: &models.CurrentUser(r).ID,
	}), message)
}

// DestroyCoupon gives the points back for a coupon that wasn't used.
func DestroyCoupon(r *web.Request) *web.Response {
	customer, err := model.FromRoute[models.Customer](r)
	if err != nil {
		return web.Fail(err)
	}

	id, _ := strconv.ParseInt(r.PathValue("coupon"), 10, 64)

	return respond.Saved(r, rewards.Return(store.Managing(r), customer.ID, id, &models.CurrentUser(r).ID), "They have their points back, and the coupon doesn't work anymore.")
}

func nameGoods(ctx context.Context, all []models.Reward) error {
	goods := make([][]models.Goods, len(all))
	for i, reward := range all {
		goods[i] = reward.AppliesTo.V
	}

	return catalog.NameGoods(ctx, goods...)
}

type adjustmentForm struct {
	Key    string `json:"key"`
	Points int64  `json:"points"`
	Note   string `json:"note"`
}

func (f *adjustmentForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Key, rule.Required, rule.Max(100)),
		rule.Field(&f.Note, rule.Required.Message("Say what this is for."), rule.Max(200)),
	)
}

func StoreAdjustment(r *web.Request) *web.Response {
	customer, err := model.FromRoute[models.Customer](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[adjustmentForm]()
	if err != nil {
		return web.Fail(err)
	}

	if f.Points == 0 || max(f.Points, -f.Points) > mostPoints {
		return web.Invalid("points", "Enter a number of points up to "+strconv.Itoa(mostPoints)+".")
	}

	return respond.Saved(r, rewards.Adjust(store.Managing(r), customer.ID, f.Points, f.Note, "staff:"+f.Key, &models.CurrentUser(r).ID), "Points changed.")
}
