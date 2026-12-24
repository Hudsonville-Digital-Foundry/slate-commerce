package importer

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/rewards"
)

var (
	pointsColumns   = []string{"points", "points balance", "point balance", "current points", "available points", "balance"}
	birthdayColumns = []string{"birthday", "birth date", "birthdate", "date of birth", "dob"}

	// The month comes first when there is no way to tell...
	birthdayFormats = []string{
		"2006-01-02", "2006/01/02", "1/2/2006", "1/2/06", "1-2-2006", "1/2", "1-2", "January 2, 2006", "January 2", "Jan 2, 2006", "Jan 2", "2-Jan-2006", "2-Jan-06",
		"2006-01-02 15:04:05", "2006-01-02T15:04:05Z07:00", "1/2/2006 15:04", "1/2/2006 15:04:05", "1/2/2006 3:04:05 PM",
	}
)

// points gives customers what they had in another rewards system, once each, and
// keeps their birthdays.
func (j *job) points(ctx context.Context, rows []row) error {
	if err := require(rows, pointsColumns...); err != nil {
		return err
	}

	seen := map[int64]bool{}

	for _, r := range rows {
		text := strings.NewReplacer(",", "", " ", "").Replace(r.get(pointsColumns...))
		amount, err := strconv.ParseFloat(text, 64)

		switch {
		case text == "":
			amount = 0
		case err != nil || math.IsNaN(amount) || math.Abs(amount) > 1e9:
			j.skip(r, "%q isn't a number of points.", r.get(pointsColumns...))

			continue
		case amount < 0:
			j.skip(r, "the points are below zero.")

			continue
		}

		if err := j.openPoints(ctx, r, int64(amount), seen); err != nil {
			return err
		}
	}

	return nil
}

func (j *job) openPoints(ctx context.Context, r row, points int64, seen map[int64]bool) error {
	born := strings.TrimSpace(r.get(birthdayColumns...))
	birthday, understood := monthAndDay(born)

	if points == 0 && birthday == "" {
		j.Skipped++

		return nil
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		customer, err := j.whose(ctx, r, seen)
		if err != nil || customer == nil {
			return err
		}

		if !understood {
			j.problem(r, "%q isn't a birthday that Slate understands. Write it as 1990-12-31. The points were imported.", born)
		}

		changed := false
		if birthday != "" && customer.Birthday == "" {
			changed = true
			if err := rewards.SetBirthday(ctx, customer, birthday); err != nil {
				return err
			}
		}

		if points > 0 {
			known, err := rewards.Import(ctx, customer.ID, points, "Points from "+j.Filename)
			if err != nil {
				return err
			}

			if known == nil {
				j.count(true)

				return nil
			}

			if known.Points != points {
				j.problem(r, "this customer already got %d points from an earlier file. Change their points under Rewards.", known.Points)
			}
		}

		if changed {
			j.count(false)
		} else {
			j.Skipped++
		}

		return nil
	})
}

// monthAndDay reads a birthday, and reports whether it made sense. Years aren't
// kept.
func monthAndDay(text string) (string, bool) {
	if text == "" {
		return "", true
	}

	for _, format := range birthdayFormats {
		born, err := time.Parse(format, text)
		if err != nil && !strings.Contains(format, "06") {
			// February 29 needs a leap year...
			born, err = time.Parse(format+" 2006", text+" 2000")
		}
		if err == nil {
			return born.Format("01-02"), true
		}
	}

	return "", false
}
