package models

import (
	"strconv"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

const (
	SubscriptionActive   = "active"
	SubscriptionPaused   = "paused"
	SubscriptionCanceled = "canceled"

	// What keeps a subscription from placing its next order.
	TroubleCard  = "card"
	TroubleGoods = "goods"
	TroubleOther = "other"
)

// Interval is how often something happens.
type Interval struct {
	Unit  string `json:"unit"`
	Count int    `json:"count"`
}

// String is such as "every month" or "every 2 weeks".
func (i Interval) String() string {
	if i.Count == 1 {
		return "every " + i.Unit
	}

	return "every " + strconv.Itoa(i.Count) + " " + i.Unit + "s"
}

// after is the moment a number of intervals after the start. The last days of a
// month stay the last ones, so January 31 is followed by February 28.
func (i Interval) after(start time.Time, times int) time.Time {
	switch steps := i.Count * times; i.Unit {
	case "day":
		return start.AddDate(0, 0, steps)
	case "week":
		return start.AddDate(0, 0, 7*steps)
	case "year":
		steps *= 12

		fallthrough
	default:
		moved := start.AddDate(0, steps, 0)
		if moved.Day() != start.Day() {
			moved = moved.AddDate(0, 0, -moved.Day())
		}

		return moved
	}
}

// Next is the first moment later than a given one, counted from the start.
func (i Interval) Next(start, later time.Time) time.Time {
	times := 1
	for !i.after(start, times).After(later) {
		times++
	}

	return i.after(start, times)
}

// SubscriptionPlan is a way to subscribe to products.
type SubscriptionPlan struct {
	model.Model

	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Unit  string `json:"unit"`
	Count int    `json:"count"`
	// PercentOff is in hundredths of a percent.
	PercentOff int64 `json:"percent_off"`
	// Active is false for a plan that nobody can start anymore. Subscriptions that
	// have it go on.
	Active    bool       `json:"active"`
	DeletedAt *time.Time `json:"-"`
	CreatedAt time.Time  `json:"-"`
	UpdatedAt time.Time  `json:"-"`
}

func (p SubscriptionPlan) Interval() Interval { return Interval{p.Unit, p.Count} }

func (SubscriptionPlan) NotDeleted(q *model.Builder[SubscriptionPlan]) *model.Builder[SubscriptionPlan] {
	return q.WhereNull("deleted_at")
}

// OrderPlan is a plan as it was when someone ordered with it.
type OrderPlan struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Interval
	// Every says the interval in words.
	Every string `json:"every"`
}

// Subscription places the same order again and again, and pays for it with a
// card that the customer left with a payment provider.
type Subscription struct {
	model.Model

	ID         int64  `json:"id"`
	StoreID    int64  `json:"store_id"`
	Token      string `json:"-"`
	CustomerID int64  `json:"customer_id"`
	// OrderID is the order that it started with.
	OrderID            int64  `json:"order_id"`
	SubscriptionPlanID int64  `json:"-"`
	Email              string `json:"email"`
	Status             string `json:"status"`
	Unit               string `json:"unit"`
	Count              int    `json:"count"`
	Currency           string `json:"currency"`
	// TaxesIncluded says that the prices that the customer agreed to already have
	// the tax in them, whatever the store does by now.
	TaxesIncluded bool `json:"taxes_included"`

	Address        db.JSON[Address] `json:"address"`
	ShippingRateID string           `json:"-"`

	// Provider is the module that keeps the card, and Card is what it calls it.
	Provider  string `json:"provider"`
	Card      string `json:"-"`
	CardLabel string `json:"card_label"`
	// CardSession is the page where the customer is giving another card, since
	// CardAskedAt.
	CardSession string     `json:"-"`
	CardAskedAt *time.Time `json:"-"`

	// AnchorAt is what the dates are counted from, and NextAt is the date of the
	// next order.
	AnchorAt time.Time `json:"-"`
	NextAt   time.Time `json:"next_at"`
	// TryAt is when to try again to place an order that is late, or nil.
	TryAt *time.Time `json:"try_at"`
	// NoticedFor is the last order that the customer got a reminder of.
	NoticedFor *time.Time `json:"-"`
	// Attempts counts the declined charges for the next order.
	Attempts int `json:"attempts"`
	// Trouble says what kind of problem there is, and Problem describes it for
	// staff and the customer.
	Trouble    string     `json:"trouble"`
	Problem    string     `json:"problem"`
	CanceledAt *time.Time `json:"canceled_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"-"`

	Items    []SubscriptionItem  `json:"items,omitzero" model:"has_many"`
	Events   []SubscriptionEvent `json:"events,omitzero" model:"has_many"`
	Customer *Customer           `json:"customer,omitzero" model:"belongs_to"`
}

func (s Subscription) Interval() Interval { return Interval{s.Unit, s.Count} }

// Subtotal is what an order costs before delivery and tax. It needs the items.
func (s Subscription) Subtotal() (sum int64) {
	for _, item := range s.Items {
		sum += item.Price * item.Quantity
	}

	return sum
}

type SubscriptionItem struct {
	model.Model

	ID             int64 `json:"id"`
	SubscriptionID int64 `json:"-"`
	VariantID      int64 `json:"variant_id"`
	Quantity       int64 `json:"quantity"`
	// Price is what the customer agreed to pay for each, every time.
	Price      int64               `json:"price"`
	Properties db.JSON[Properties] `json:"properties"`
	CreatedAt  time.Time           `json:"-"`
	UpdatedAt  time.Time           `json:"-"`

	Variant *Variant `json:"-" model:"belongs_to"`
}

// SubscriptionEvent is a line in the history that staff see.
type SubscriptionEvent struct {
	model.Model

	ID             int64     `json:"id"`
	SubscriptionID int64     `json:"-"`
	UserID         *int64    `json:"-"`
	Body           string    `json:"body"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"-"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}
