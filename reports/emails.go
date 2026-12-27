package reports

import (
	"context"
	"net/mail"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
)

const (
	EveryDay   = "day"
	EveryWeek  = "week"
	EveryMonth = "month"

	// lastDay stands for the last day of a month, however long it is.
	lastDay      = 31
	maxAddresses = 20
	// late is when an email isn't worth sending anymore, such as after the server
	// was off for a night.
	late = 12 * time.Hour
)

// Plan is what someone fills in to get a report by email.
type Plan struct {
	StaffIDs  []int64  `json:"staff_ids"`
	Addresses []string `json:"addresses"`
	StoreID   *int64   `json:"store_id"`
	Period    string   `json:"period"`
	Every     string   `json:"every"`
	Day       int      `json:"day"`
	Hour      int      `json:"hour"`
	TimeZone  string   `json:"time_zone"`
}

func (p *Plan) check(ctx context.Context, viewer Viewer) error {
	zone, err := time.LoadLocation(p.TimeZone)
	if err != nil || p.TimeZone == "" || zone == time.Local {
		return &Problem{"time_zone", "Choose a time zone."}
	}

	last := map[string]int{EveryDay: 1, EveryWeek: 7, EveryMonth: lastDay}[p.Every]
	if p.Every == EveryDay {
		p.Day = 1
	}

	switch {
	case last == 0:
		return &Problem{"every", "Choose how often to send it."}
	case p.Day < 1 || p.Day > last:
		return &Problem{"day", "Choose a day."}
	case p.Hour < 0 || p.Hour > 23:
		return &Problem{"hour", "Choose a time."}
	case p.Period != "" && (p.Period == "custom" || !Period{ID: p.Period}.Known()):
		return &Problem{"period", "Choose a period."}
	}

	return p.checkPeople(ctx, viewer)
}

func (p *Plan) checkPeople(ctx context.Context, viewer Viewer) error {
	slices.Sort(p.StaffIDs)
	p.StaffIDs = slices.Compact(p.StaffIDs)

	addresses := []string{}
	for _, address := range p.Addresses {
		address = strings.TrimSpace(address)
		if address == "" {
			continue
		}
		if parsed, err := mail.ParseAddress(address); err != nil || parsed.Address != address || len(address) > 255 {
			return &Problem{"addresses", address + " isn't an email address."}
		}
		if !slices.ContainsFunc(addresses, func(a string) bool { return strings.EqualFold(a, address) }) {
			addresses = append(addresses, address)
		}
	}
	p.Addresses = addresses

	if len(addresses) > maxAddresses {
		return &Problem{"addresses", "You can add up to 20 addresses."}
	}
	if len(p.StaffIDs)+len(addresses) == 0 {
		return &Problem{"staff_ids", "Choose who gets it."}
	}

	if others := len(addresses) > 0 || len(p.StaffIDs) > 1 || p.StaffIDs[0] != viewer.UserID; others && !viewer.Can(access.ManageReports) {
		return &Problem{"staff_ids", "You can only send it to yourself. Ask an owner or a manager to send it to others."}
	}

	known, err := model.Query[models.User]().WhereIn("id", p.StaffIDs).Count(ctx)
	if err != nil {
		return err
	}
	if int(known) != len(p.StaffIDs) {
		return &Problem{"staff_ids", "One of these people isn't on your staff anymore."}
	}

	if p.StoreID != nil {
		if viewer.Stores != nil && !slices.Contains(viewer.Stores, *p.StoreID) {
			return &Problem{"store_id", "Choose one of your stores."}
		}

		exists, err := model.Query[models.Store]().WhereEq("id", *p.StoreID).Exists(ctx)
		if err != nil {
			return err
		}
		if !exists {
			return &Problem{"store_id", "There is no such store."}
		}
	}

	return nil
}

// SaveEmail creates or changes an email. Its sender is the viewer.
func SaveEmail(ctx context.Context, viewer Viewer, email *models.ReportEmail, p Plan) error {
	if err := p.check(ctx, viewer); err != nil {
		return err
	}

	email.UserID, email.StoreID, email.Period = viewer.UserID, p.StoreID, p.Period
	email.StaffIDs, email.Addresses = db.NewJSON(p.StaffIDs), db.NewJSON(p.Addresses)
	email.Every, email.Day, email.Hour, email.TimeZone = p.Every, p.Day, p.Hour, p.TimeZone
	email.Stopped = ""

	next, err := nextTime(*email, date.Now(ctx))
	if err != nil {
		return err
	}
	email.NextAt = &next

	return models.Save(ctx, email.ID, email)
}

// nextTime is the first moment after another that an email goes out.
func nextTime(email models.ReportEmail, after time.Time) (time.Time, error) {
	zone, err := time.LoadLocation(email.TimeZone)
	if err != nil {
		return time.Time{}, err
	}

	today := startOfDay(after.In(zone))
	at := func(day time.Time) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day(), email.Hour, 0, 0, 0, zone)
	}

	for day := today; ; day = day.AddDate(0, 0, 1) {
		if next := at(day); next.After(after) && falls(email, day) {
			return next, nil
		}
	}
}

func falls(email models.ReportEmail, day time.Time) bool {
	switch email.Every {
	case EveryWeek:
		return (int(day.Weekday())+6)%7+1 == email.Day
	case EveryMonth:
		return day.Day() == min(email.Day, day.AddDate(0, 1, -day.Day()).Day())
	}

	return true
}

// EmailsFor finds the emails that a viewer sees next to a report or a dashboard:
// their own, and everyone's when they may share reports.
func EmailsFor(viewer Viewer) *model.Builder[models.ReportEmail] {
	query := model.Query[models.ReportEmail]().With("user").OrderBy("id")
	if viewer.Can(access.ManageReports) {
		return query
	}

	return query.WhereEq("user_id", viewer.UserID)
}

// Due says that someone gets a report now.
type Due struct {
	EmailID int64 `json:"email_id"`
	// StaffID is who gets it, or 0 for Address.
	StaffID int64  `json:"staff_id"`
	Address string `json:"address"`
	// At is when it was due. A late email is still about the same days.
	At time.Time `json:"at"`
}

// SendDue hands out the emails that are due. Everyone gets one of their own, so
// one bad address holds up nobody else.
func SendDue(ctx context.Context) error {
	for {
		sent, err := db.TransactionValue(ctx, sendNext)
		if err != nil || !sent {
			return err
		}
	}
}

func sendNext(ctx context.Context) (bool, error) {
	now := date.Now(ctx)

	email, err := model.Query[models.ReportEmail]().WhereLe("next_at", now).OrderBy("next_at").LockForUpdate().SkipLocked().First(ctx)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	due := *email.NextAt
	next, err := nextTime(email, now)
	if err != nil {
		return false, err
	}

	if now.Sub(due) > late {
		return true, model.Update(ctx, &email, db.Values{"next_at": next})
	}

	sender, reason, err := SenderOf(ctx, email)
	if err != nil {
		return false, err
	}
	if reason != "" {
		return true, model.Update(ctx, &email, db.Values{"next_at": nil, "stopped": reason})
	}

	for _, id := range email.StaffIDs.V {
		if id != sender.UserID && !sender.Can(access.ManageReports) {
			continue
		}
		if err := outbox.Publish(ctx, outbox.ReportDue, Due{EmailID: email.ID, StaffID: id, At: due}); err != nil {
			return false, err
		}
	}

	if sender.Can(access.ManageReports) {
		for _, address := range email.Addresses.V {
			if err := outbox.Publish(ctx, outbox.ReportDue, Due{EmailID: email.ID, Address: address, At: due}); err != nil {
				return false, err
			}
		}
	}

	return true, model.Update(ctx, &email, db.Values{"next_at": next, "last_sent_at": now})
}

// SenderOf says what the sender of an email may see now, or why it can't be sent
// anymore.
func SenderOf(ctx context.Context, email models.ReportEmail) (Viewer, string, error) {
	user, err := model.Find[models.User](ctx, email.UserID)
	if err != nil {
		return Viewer{}, "", err
	}

	may, err := access.Of(ctx, user)
	if err != nil {
		return Viewer{}, "", err
	}
	sender := ViewerOf(user, may)

	if !may.Can(access.ViewReports) {
		return sender, user.Name + " can't see reports anymore.", nil
	}

	seen := false
	if email.ReportID != nil {
		seen, err = Seen(sender).WhereEq("id", *email.ReportID).Exists(ctx)
	} else {
		seen, err = SeenDashboards(sender).WhereEq("id", *email.DashboardID).Exists(ctx)
	}
	if err == nil && !seen {
		return sender, "This isn't shared with " + user.Name + " anymore.", nil
	}

	return sender, "", err
}
