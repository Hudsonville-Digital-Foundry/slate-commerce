package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// The kinds of entries in a customer's points.
const (
	// PointsOrder is what an order earned, or lost again after a refund.
	PointsOrder    = "order"
	PointsRedeemed = "redeemed"
	PointsAdjusted = "adjusted"
	PointsJoined   = "joined"
	PointsBirthday = "birthday"
	PointsReferral = "referral"
	// PointsImported is what a customer had in another system.
	PointsImported = "imported"
)

// OnBirthday matches the customers c whose birthday is on the date b.day. Who
// was born on February 29 has it a day earlier in most years.
const OnBirthday = `(c.birthday = to_char(b.day, 'MM-DD')
	or c.birthday = '02-29' and to_char(b.day, 'MM-DD') = '02-28' and to_char(b.day + interval '1 day', 'MM-DD') = '03-01')`

// StoreTimeZone is a query for the time zone that birthdays start in.
const StoreTimeZone = "(select coalesce((select nullif(time_zone, '') from reward_programs order by id limit 1), 'UTC') as name)"

// RewardProgram says how customers earn points. There is none until staff save
// it for the first time.
type RewardProgram struct {
	model.Model

	ID int64 `json:"-"`
	// RateMilli is how many thousandths of a point one dollar earns, or one
	// whole unit of the store's currency.
	RateMilli int64 `json:"rate_milli"`
	// StartsAt is when the first orders that earn points were placed.
	StartsAt time.Time `json:"starts_at"`
	// SkippedConnections are synced systems whose orders earn nothing.
	SkippedConnections db.JSON[[]int64] `json:"skipped_connections"`
	// JoinPoints are for signing in to an account for the first time.
	JoinPoints     int64 `json:"join_points"`
	BirthdayPoints int64 `json:"birthday_points"`
	// ReferrerPoints are for a customer who brings a friend, and FriendPoints
	// for the friend.
	ReferrerPoints int64 `json:"referrer_points"`
	FriendPoints   int64 `json:"friend_points"`
	// LevelMonths is how far back spending counts for a level, or 0 for ever.
	LevelMonths int64 `json:"level_months"`
	// TimeZone says when a birthday starts. It is empty until staff save the
	// program with it.
	TimeZone  string    `json:"time_zone"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// Reward is something that customers get for their points.
type Reward struct {
	model.Model

	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Points int64  `json:"points"`
	// Amount is what the reward is worth in money, or 0 for something that
	// staff hand over.
	Amount    int64     `json:"amount"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// PointsEntry is one change to a customer's points. Their balance is always the
// sum of their entries.
type PointsEntry struct {
	model.Model

	ID         int64  `json:"id"`
	CustomerID int64  `json:"-"`
	Points     int64  `json:"points"`
	Kind       string `json:"kind"`
	Note       string `json:"note"`
	// Key makes repeating an entry do nothing.
	Key        string    `json:"-"`
	OrderID    *int64    `json:"order_id"`
	RewardID   *int64    `json:"-"`
	UserID     *int64    `json:"-"`
	HappenedAt time.Time `json:"happened_at"`
	CreatedAt  time.Time `json:"-"`
	UpdatedAt  time.Time `json:"-"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}

// RewardOrder remembers what an order earns by, so that a refund takes back
// what was given, whatever the program says by then.
type RewardOrder struct {
	model.Model

	ID        int64
	OrderID   int64
	RateMilli int64
	// SeenAt is the order's updated_at when its points were last worked out.
	SeenAt    time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Refers reports whether customers get points for bringing friends.
func (p RewardProgram) Refers() bool { return p.ReferrerPoints > 0 || p.FriendPoints > 0 }

// RewardLevel is for customers who spend a certain amount. They earn more
// points for each order.
type RewardLevel struct {
	model.Model

	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Spend int64  `json:"spend"`
	// MultiplierMilli is 1500 for one and a half times the points.
	MultiplierMilli int64     `json:"multiplier_milli"`
	CreatedAt       time.Time `json:"-"`
	UpdatedAt       time.Time `json:"-"`
}

// Referral is a new customer whom another one brought. It keeps the points that
// both were promised.
type Referral struct {
	model.Model

	ID int64
	// CustomerID is the friend, who can only be brought once.
	CustomerID     int64
	ReferrerID     int64
	ReferrerPoints int64
	FriendPoints   int64
	RewardedAt     *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time

	Referrer *Customer `model:"belongs_to"`
}
