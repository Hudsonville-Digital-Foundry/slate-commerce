package events

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const (
	ScanIn = "in"
	// ScanAgain is a ticket that someone else came in with.
	ScanAgain = "again"
	// ScanRefused is a ticket that doesn't let anyone in, such as one that was
	// canceled or is for another date.
	ScanRefused = "refused"
	// ScanOut is a check-in that staff took back.
	ScanOut = "out"

	mostScans = 500
)

// Scan is what a phone did. It may have been offline then, so it can arrive
// late and more than once.
type Scan struct {
	// Key names the check-in. Taking it back has the same key.
	Key  string    `json:"key"`
	Code string    `json:"code"`
	At   time.Time `json:"at"`
	Out  bool      `json:"out"`
}

type ScanResult struct {
	Key    string `json:"key"`
	Code   string `json:"code"`
	Result string `json:"result"`
	// At is when the ticket was used first.
	At *time.Time `json:"at"`
}

// Record writes down what a phone scanned for a date, in order.
func Record(ctx context.Context, dateID int64, scans []Scan, userID *int64) ([]ScanResult, error) {
	if len(scans) > mostScans {
		return nil, &Problem{"scans", "These are too many at once."}
	}

	results := make([]ScanResult, 0, len(scans))
	for _, scan := range scans {
		result, err := record(ctx, dateID, scan, userID)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}

	return results, nil
}

func record(ctx context.Context, dateID int64, scan Scan, userID *int64) (ScanResult, error) {
	result := ScanResult{Key: scan.Key, Code: scan.Code, Result: ScanRefused}

	// A phone's clock may be wrong, but nobody comes in later than now...
	now := date.Now(ctx)
	if scan.At.IsZero() || scan.At.After(now) {
		scan.At = now
	}

	err := db.Transaction(ctx, func(ctx context.Context) error {
		ticket, err := model.Query[models.Ticket]().WhereEq("code", scan.Code).LockForUpdate().First(ctx)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := model.Load(ctx, &ticket, "booking"); err != nil {
			return err
		}

		if ticket.Booking.EventDateID != dateID {
			return nil
		}

		if scan.Out {
			result.Result = ScanOut
			if ticket.CheckInKey != scan.Key {
				return nil
			}

			return model.Update(ctx, &ticket, db.Values{"checked_in_at": nil, "checked_in_by": nil, "check_in_key": ""})
		}

		switch {
		case ticket.CanceledAt != nil || ticket.Booking.Status != models.BookingConfirmed:
			return nil
		case ticket.CheckedInAt != nil && ticket.CheckInKey == scan.Key:
			result.Result, result.At = ScanIn, ticket.CheckedInAt

			return nil
		case ticket.CheckedInAt != nil:
			result.Result, result.At = ScanAgain, ticket.CheckedInAt

			return nil
		}

		result.Result, result.At = ScanIn, &scan.At

		return model.Update(ctx, &ticket, db.Values{"checked_in_at": scan.At, "checked_in_by": userID, "check_in_key": scan.Key})
	})

	return result, err
}

// Expected is what a phone keeps, so that it can check people in without
// internet. It has no email addresses, because phones get lost.
type Expected struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// Number tells the tickets of one booking apart, such as 2 of 4.
	Number      int64      `json:"number"`
	Of          int64      `json:"of"`
	CheckInKey  string     `json:"check_in_key"`
	CheckedInAt *time.Time `json:"checked_in_at"`
}

// Guests lists the tickets that let someone in on a date.
func Guests(ctx context.Context, dateID int64) ([]Expected, error) {
	return db.Select[Expected](ctx, `
		select t.code, b.name, t.check_in_key, t.checked_in_at,
			row_number() over (partition by b.id order by t.id) as number, count(*) over (partition by b.id) as of
		from tickets t join bookings b on b.id = t.booking_id
		where b.event_date_id = ? and b.status = 'confirmed' and t.canceled_at is null
		order by lower(b.name), b.id, t.id`, dateID)
}
