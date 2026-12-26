package reports

import (
	"cmp"
	"slices"
	"time"
)

// Period is the time that a report is about. From and To are days, such as
// 2026-12-26, and only for the period "custom".
type Period struct {
	ID   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
}

// Periods are the ones to choose from, besides custom ones.
var Periods = []Option{
	{"today", "Today"}, {"yesterday", "Yesterday"}, {"last_7_days", "Last 7 days"}, {"last_30_days", "Last 30 days"}, {"last_90_days", "Last 90 days"},
	{"last_12_months", "Last 12 months"}, {"this_week", "This week"}, {"last_week", "Last week"}, {"this_month", "This month"}, {"last_month", "Last month"},
	{"this_quarter", "This quarter"}, {"this_year", "This year"}, {"last_year", "Last year"}, {"all", "All time"},
}

// Known reports whether a period is one that Slate has.
func (p Period) Known() bool {
	return p.ID == "custom" || slices.ContainsFunc(Periods, func(o Option) bool { return o.Value == p.ID })
}

// span is the time from one moment until just before another. It is zero for all
// time.
type span struct{ from, to time.Time }

func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// span says when the period is, and when the one before it was. Of a period
// that isn't over yet, the one before stops at the same point, so that this
// morning isn't compared with all of yesterday.
func (p Period) span(now time.Time, zone *time.Location) (current, before span, err error) {
	now = now.In(zone)
	today := startOfDay(now)
	tomorrow := today.AddDate(0, 0, 1)
	month := today.AddDate(0, 0, 1-today.Day())
	year := time.Date(today.Year(), 1, 1, 0, 0, 0, 0, zone)

	// Whole minutes would give every look its own answer...
	elapsed := func(from time.Time) time.Duration { return now.Sub(from).Truncate(5 * time.Minute) }
	soFar := func(from, earlier time.Time) (span, span, error) {
		return span{from, tomorrow}, span{earlier, earliest(earlier.Add(elapsed(from)), from)}, nil
	}

	switch p.ID {
	case "today":
		return soFar(today, today.AddDate(0, 0, -1))
	case "yesterday":
		return span{today.AddDate(0, 0, -1), today}, span{today.AddDate(0, 0, -2), today.AddDate(0, 0, -1)}, nil
	case "last_7_days":
		return soFar(today.AddDate(0, 0, -6), today.AddDate(0, 0, -13))
	case "", "last_30_days":
		return soFar(today.AddDate(0, 0, -29), today.AddDate(0, 0, -59))
	case "last_90_days":
		return soFar(today.AddDate(0, 0, -89), today.AddDate(0, 0, -179))
	case "last_12_months":
		return soFar(month.AddDate(0, -11, 0), month.AddDate(0, -23, 0))
	case "this_week":
		monday := today.AddDate(0, 0, -(int(today.Weekday())+6)%7)

		return soFar(monday, monday.AddDate(0, 0, -7))
	case "last_week":
		monday := today.AddDate(0, 0, -(int(today.Weekday())+6)%7)

		return span{monday.AddDate(0, 0, -7), monday}, span{monday.AddDate(0, 0, -14), monday.AddDate(0, 0, -7)}, nil
	case "this_month":
		return soFar(month, month.AddDate(0, -1, 0))
	case "last_month":
		return span{month.AddDate(0, -1, 0), month}, span{month.AddDate(0, -2, 0), month.AddDate(0, -1, 0)}, nil
	case "this_quarter":
		quarter := month.AddDate(0, -(int(month.Month())-1)%3, 0)

		return soFar(quarter, quarter.AddDate(0, -3, 0))
	case "this_year":
		return soFar(year, year.AddDate(-1, 0, 0))
	case "last_year":
		return span{year.AddDate(-1, 0, 0), year}, span{year.AddDate(-2, 0, 0), year.AddDate(-1, 0, 0)}, nil
	case "all":
		return span{}, span{}, nil
	case "custom":
		from, wrongFrom := time.ParseInLocation(time.DateOnly, p.From, zone)
		to, wrongTo := time.ParseInLocation(time.DateOnly, p.To, zone)
		if wrongFrom != nil || wrongTo != nil || to.Before(from) || from.Year() < 1990 || to.Year() > 2200 {
			return span{}, span{}, &Problem{"period", "Choose a first and a last day."}
		}

		to = to.AddDate(0, 0, 1)
		days := int(to.Sub(from).Hours()/24 + 0.5)

		return span{from, to}, span{from.AddDate(0, 0, -days), from}, nil
	}

	return span{}, span{}, &Problem{"period", "Choose a period."}
}

func earliest(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}

	return a
}

// buckets names every step in a span, as the database writes them.
func (s span) buckets(step string, now time.Time) []string {
	names := []string{}
	zone := s.from.Location()

	// The rest of a period that isn't over yet has nothing to show...
	until := s.to
	if now = now.In(zone); now.After(s.from) && now.Before(until) {
		until = now.Add(time.Nanosecond)
	}

	at := s.from
	switch step {
	case "week":
		at = at.AddDate(0, 0, -(int(at.Weekday())+6)%7)
	case "month":
		at = at.AddDate(0, 0, 1-at.Day())
	case "quarter":
		at = at.AddDate(0, -(int(at.Month())-1)%3, 1-at.Day())
	case "year":
		at = time.Date(at.Year(), 1, 1, 0, 0, 0, 0, zone)
	}

	for at.Before(until) && len(names) < maxBuckets {
		format := time.DateOnly
		if step == "hour" {
			format = "2006-01-02T15:00"
		}
		// An hour comes twice when the clock goes back...
		if name := at.Format(format); len(names) == 0 || names[len(names)-1] != name {
			names = append(names, name)
		}

		switch step {
		case "hour":
			at = at.Add(time.Hour)
		case "day":
			at = at.AddDate(0, 0, 1)
		case "week":
			at = at.AddDate(0, 0, 7)
		case "month":
			at = at.AddDate(0, 1, 0)
		case "quarter":
			at = at.AddDate(0, 3, 0)
		default:
			at = at.AddDate(1, 0, 0)
		}
	}

	return names
}

// describe names a period with its first and last day, or is empty for all time.
func (p Period) describe(at span) string {
	if at.from.IsZero() {
		return ""
	}

	name := ""
	if i := slices.IndexFunc(Periods, func(o Option) bool { return o.Value == cmp.Or(p.ID, "last_30_days") }); i >= 0 {
		name = Periods[i].Name
	}

	const day = "Jan 2, 2006"
	from, to := at.from.Format(day), at.to.AddDate(0, 0, -1).Format(day)
	if from != to {
		from += " to " + to
	}
	if name == "" {
		return from
	}

	return name + ", " + from
}
