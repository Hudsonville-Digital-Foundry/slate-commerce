package models

import (
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/model"
)

const (
	ArticleEvent = "event"

	// AdmissionOpen is for anyone who shows up, and AdmissionTickets for people
	// who booked.
	AdmissionOpen    = "open"
	AdmissionTickets = "tickets"

	Weekly      = "weekly"
	Fortnightly = "fortnightly"
	// Monthly is on the same weekday of each month, such as the third Friday.
	Monthly = "monthly"

	// BookingPending holds seats while someone pays.
	BookingPending   = "pending"
	BookingConfirmed = "confirmed"
	BookingCanceled  = "canceled"

	// unsaidLength is how long an event without an end counts as going on.
	unsaidLength = 3 * time.Hour
)

// Event is what an article about an event can't say in words: where it is,
// when, and who gets in. All of it shows as soon as the article is public.
type Event struct {
	model.Model

	ID        int64  `json:"id"`
	ArticleID int64  `json:"article_id"`
	Place     string `json:"place"`
	Address   string `json:"address"`
	// TimeZone is where the event is, so that it keeps its hour when clocks change.
	TimeZone  string `json:"time_zone"`
	Admission string `json:"admission"`
	// Price is for one ticket, before tax. Most tickets are free.
	Price   int64 `json:"price"`
	Taxable bool  `json:"taxable"`
	// Seats is how many people fit on each date, or nil for no limit.
	Seats      *int64 `json:"seats"`
	PerBooking int64  `json:"per_booking"`
	// StartsAt and EndsAt are the first date, which the others follow.
	StartsAt     time.Time  `json:"starts_at"`
	EndsAt       *time.Time `json:"ends_at"`
	Repeats      string     `json:"repeats"`
	RepeatsUntil *time.Time `json:"repeats_until"`
	CreatedAt    time.Time  `json:"-"`
	UpdatedAt    time.Time  `json:"-"`

	Article *Article    `json:"-" model:"belongs_to"`
	Dates   []EventDate `json:"-" model:"has_many"`
}

// Zone is where the event is.
func (e Event) Zone() *time.Location {
	if zone, err := time.LoadLocation(e.TimeZone); err == nil {
		return zone
	}

	return time.UTC
}

// EventDate is one time that an event takes place.
type EventDate struct {
	model.Model

	ID      int64 `json:"id"`
	EventID int64 `json:"event_id"`
	// PlannedAt is when it would be if staff hadn't moved it. It is nil for a
	// date that they added themselves.
	PlannedAt *time.Time `json:"-"`
	StartsAt  time.Time  `json:"starts_at"`
	EndsAt    *time.Time `json:"ends_at"`
	// Seats takes the place of the event's own limit.
	Seats      *int64     `json:"seats"`
	CanceledAt *time.Time `json:"canceled_at"`
	CreatedAt  time.Time  `json:"-"`
	UpdatedAt  time.Time  `json:"-"`

	Event *Event `json:"-" model:"belongs_to"`
}

// Over reports whether nobody can go there anymore.
func (d EventDate) Over(now time.Time) bool {
	if d.EndsAt != nil {
		return !d.EndsAt.After(now)
	}

	return !d.StartsAt.Add(unsaidLength).After(now)
}

// UpcomingDateSQL is a condition that a date isn't over. It takes the time.
const UpcomingDateSQL = "coalesce(event_dates.ends_at, event_dates.starts_at + interval '3 hours') > ?"

// Booking is one or more tickets that someone got together.
type Booking struct {
	model.Model

	ID          int64  `json:"id"`
	StoreID     int64  `json:"-"`
	EventDateID int64  `json:"event_date_id"`
	Token       string `json:"token"`
	CustomerID  *int64 `json:"customer_id"`
	// OrderID is the order that pays for it. Free tickets have none.
	OrderID *int64 `json:"order_id"`
	// UserID is who added it in the admin.
	UserID    *int64    `json:"-"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"-"`

	EventDate *EventDate `json:"-" model:"belongs_to"`
	Order     *Order     `json:"-" model:"belongs_to"`
	Tickets   []Ticket   `json:"tickets,omitzero" model:"has_many"`
}

// Ticket lets one person in.
type Ticket struct {
	model.Model

	ID        int64 `json:"id"`
	BookingID int64 `json:"-"`
	// Code is what the QR code on it says.
	Code       string     `json:"code"`
	CanceledAt *time.Time `json:"canceled_at"`
	// CheckedInAt is when they came in, according to the phone that scanned it.
	CheckedInAt *time.Time `json:"checked_in_at"`
	CheckedInBy *int64     `json:"-"`
	// CheckInKey tells a scan that is sent again from a second scan.
	CheckInKey string    `json:"-"`
	CreatedAt  time.Time `json:"-"`
	UpdatedAt  time.Time `json:"-"`

	Booking *Booking `json:"-" model:"belongs_to"`
}

// WalletAccount is what a store needs to put its tickets in Apple Wallet and
// Google Wallet. A store without one has tickets with a QR code all the same.
type WalletAccount struct {
	model.Model

	ID      int64 `json:"-"`
	StoreID int64 `json:"-"`
	// AppleKey is made here, and Apple signs a certificate for it.
	AppleKey crypt.Encrypted[string] `json:"-"`
	// AppleCertificate and AppleIssuer are PEM, and aren't secret.
	AppleCertificate string                  `json:"-"`
	AppleIssuer      string                  `json:"-"`
	GoogleIssuer     string                  `json:"-"`
	GoogleKey        crypt.Encrypted[string] `json:"-"`
	CreatedAt        time.Time               `json:"-"`
	UpdatedAt        time.Time               `json:"-"`
}
