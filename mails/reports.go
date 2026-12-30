package mails

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/str"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/reports"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	// shownRows is how much of a report is in the email itself. The file has all
	// of it.
	shownRows = 12
	// Many mail servers refuse more than 10 MB, and files grow when they are
	// attached.
	maxFiles = 7 << 20
	// enough is how long the reports of one email may take, because other emails
	// wait for them.
	enough = time.Minute
)

// Report is an email with a report, or with those on a dashboard.
type Report struct {
	Store   string
	Name    string
	When    string
	Reports []ReportPart
	URL     string
	// Sender is who set it up, or empty when that is the reader.
	Sender string
	// Staff says that the reader can open it in Slate.
	Staff bool

	files []mail.Attachment
	from  sender
}

// ReportPart is one report in the email.
type ReportPart struct {
	Name string
	// Period says which days it is about, or is empty.
	Period string
	// Refused says why there is nothing to show, or is empty.
	Refused string
	Numbers []ReportNumber
	Columns []ReportCell
	Rows    [][]ReportCell
	Note    string
}

type ReportNumber struct{ Name, Value, Change string }

type ReportCell struct {
	Text  string
	Right bool
}

func (m Report) Build() mail.Message {
	return m.from.sign(mail.Message{Subject: m.Name + ", " + m.When, View: "mails.report", Data: m, Attachments: m.files})
}

func sendReport(ctx context.Context, event outbox.Event) error {
	var due reports.Due
	if err := json.Unmarshal(event.Data, &due); err != nil {
		return err
	}

	email, err := model.Query[models.ReportEmail]().With("user", "report", "dashboard.tiles.report").Find(ctx, due.EmailID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	// Something may have changed since it was handed out...
	sender, stopped, err := reports.SenderOf(ctx, email)
	if err != nil || stopped != "" {
		return err
	}

	to, viewer, reader, err := readerOf(ctx, email, due, sender)
	if err != nil || to == "" {
		return err
	}

	shop := store.First(ctx)
	if email.StoreID != nil {
		if shop, err = store.Find(ctx, *email.StoreID); err != nil {
			return err
		}
	}

	message := Report{Store: shop.Name, from: signed(shop), Staff: reader != 0, URL: store.First(ctx).URL + "/admin/reports/"}
	if reader != email.UserID {
		message.Sender = email.User.Name
	}

	var list []models.Report
	if email.Report != nil {
		list, message.Name = []models.Report{*email.Report}, email.Report.Name
		message.URL += strconv.FormatInt(email.Report.ID, 10)
	} else {
		message.Name, message.URL = email.Dashboard.Name, store.First(ctx).URL+"/admin/dashboards/"+strconv.FormatInt(email.Dashboard.ID, 10)
		slices.SortFunc(email.Dashboard.Tiles, func(a, b models.DashboardTile) int { return a.Position - b.Position })
		for _, tile := range email.Dashboard.Tiles {
			list = append(list, *tile.Report)
		}
	}

	zone, err := time.LoadLocation(email.TimeZone)
	if err != nil {
		return err
	}
	message.When = due.At.In(zone).Format("Monday, January 2")

	scope := reports.Scope{At: due.At}
	if email.StoreID != nil {
		scope.StoreID = *email.StoreID
	}

	if err := message.fill(ctx, viewer, list, email, scope); err != nil {
		return err
	}

	// The email looks like the store that it is about...
	return mail.To(mail.Addr(to)).Send(store.With(ctx, shop), message)
}

func signed(shop *store.Store) sender { return sender{shop} }

// readerOf finds the address and the permissions of who gets an email. Staff
// see what their own role allows. The address is empty when they shouldn't get
// it anymore.
func readerOf(ctx context.Context, email models.ReportEmail, due reports.Due, sender reports.Viewer) (string, reports.Viewer, int64, error) {
	shares := sender.Can(access.ManageReports)

	query := model.Query[models.User]()
	if due.StaffID != 0 {
		if due.StaffID != email.UserID && (!shares || !slices.Contains(email.StaffIDs.V, due.StaffID)) {
			return "", sender, 0, nil
		}
		query = query.WhereEq("id", due.StaffID)
	} else {
		if !shares || !slices.Contains(email.Addresses.V, due.Address) {
			return "", sender, 0, nil
		}
		query = query.WhereRaw("lower(email) = lower(?)", due.Address)
	}

	user, err := query.First(ctx)
	if db.IsNotFound(err) {
		return due.Address, sender, 0, nil
	}
	if err != nil || user.InvitedAt != nil {
		return "", sender, 0, err
	}

	may, err := access.Of(ctx, user)

	return user.Email, reports.ViewerOf(user, may), user.ID, err
}

func (m *Report) fill(ctx context.Context, viewer reports.Viewer, list []models.Report, email models.ReportEmail, scope reports.Scope) error {
	started, size, names := date.Now(ctx), 0, map[string]int{}

	for _, report := range list {
		part := ReportPart{Name: report.Name}
		if len(list) == 1 {
			part.Name = ""
		}

		if date.Now(ctx).Sub(started) > enough {
			part.Refused = "The other reports took too long, so this one isn't in the email."
			m.Reports = append(m.Reports, part)

			continue
		}

		answer, q, err := askFor(ctx, viewer, report, email, scope)
		if part.Refused, err = refusal(err); err != nil {
			return err
		}
		if part.Refused == "" {
			part.show(answer, report.Chart)
		}

		if part.Refused == "" && report.Chart != reports.ChartNumber && len(answer.Rows) > 0 {
			file, err := fileOf(ctx, viewer, q, answer, report, scope)
			if err != nil {
				return err
			}

			if size+len(file) > maxFiles {
				part.Note = "All of it is too big to attach. Open it in Slate and choose Download CSV."
			} else {
				size += len(file)
				name := fileName(report.Name)
				if names[name]++; names[name] > 1 {
					name += "-" + strconv.Itoa(names[name])
				}
				m.files = append(m.files, mail.AttachData(file, name+".csv"))
			}
		}

		m.Reports = append(m.Reports, part)
	}

	return nil
}

func fileName(name string) string {
	if slug := str.Slug(name); slug != "" {
		return slug
	}

	return "report"
}

func askFor(ctx context.Context, viewer reports.Viewer, report models.Report, email models.ReportEmail, scope reports.Scope) (reports.Answer, reports.Question, error) {
	q, err := reports.Of(report)
	if err != nil {
		return reports.Answer{}, q, err
	}
	// On a dashboard, what is about all time stays that way, such as the orders to send...
	if email.Period != "" && (email.ReportID != nil || q.Period.ID != "all") {
		q.Period = reports.Period{ID: email.Period}
	}

	scope.Zone = report.TimeZone
	answer, err := reports.From(ctx).Ask(ctx, viewer, q, scope)

	return answer, q, err
}

// refusal tells the reader why a report has no answer. Any other error is worth
// another try.
func refusal(err error) (string, error) {
	hidden, isHidden := errors.AsType[*reports.Hidden](err)
	problem, isProblem := errors.AsType[*reports.Problem](err)

	switch {
	case isHidden:
		return hidden.Error(), nil
	case isProblem:
		return problem.Message, nil
	case errors.Is(err, reports.ErrSlow):
		return "This took too long, so Slate stopped it to keep your store fast. Try a shorter period or fewer groups.", nil
	}

	return "", err
}

// fileOf writes all rows of a report, of which the answer may only have some.
func fileOf(ctx context.Context, viewer reports.Viewer, q reports.Question, answer reports.Answer, report models.Report, scope reports.Scope) ([]byte, error) {
	if answer.Cut {
		scope.Zone, scope.Rows = report.TimeZone, reports.FileRows

		all, err := reports.From(ctx).Ask(ctx, viewer, q, scope)
		if err != nil && !errors.Is(err, reports.ErrSlow) {
			return nil, err
		}
		if err == nil {
			answer = all
		}
	}

	var file bytes.Buffer
	err := answer.WriteCSV(&file)

	return file.Bytes(), err
}

func (p *ReportPart) show(answer reports.Answer, chart string) {
	p.Period = answer.Period

	if chart == reports.ChartNumber && len(answer.Rows) > 0 {
		for i, column := range answer.Columns {
			number := ReportNumber{Name: column.Name, Value: answer.Text(column, answer.Rows[0][i])}
			if len(answer.Before) > 0 {
				number.Change = change(answer, column, answer.Rows[0][i], answer.Before[0][i])
			}
			p.Numbers = append(p.Numbers, number)
		}

		// The name of the report says enough about one...
		if len(p.Numbers) == 1 {
			p.Numbers[0].Name = ""
		}

		return
	}

	if len(answer.Rows) == 0 {
		p.Note = "Nothing to show for this period."

		return
	}

	rows := answer.Rows
	if len(rows) > shownRows {
		p.Note = fmt.Sprintf("These are the first %d. The attached file has the rest.", shownRows)

		// Of days in a row, the latest say the most...
		if len(answer.Buckets) > 0 && strings.Compare(fmt.Sprint(rows[0][0]), fmt.Sprint(rows[len(rows)-1][0])) < 0 {
			p.Note = fmt.Sprintf("These are the last %d. The attached file has the rest.", shownRows)
			rows = rows[len(rows)-shownRows:]
		}
		rows = rows[:shownRows]
	}

	right := make([]bool, len(answer.Columns))
	for i, column := range answer.Columns {
		right[i] = !column.Group && (column.Kind == reports.Number || column.Kind == reports.Money || column.Kind == reports.Percent)
		p.Columns = append(p.Columns, ReportCell{column.Name, right[i]})
	}

	for _, row := range rows {
		cells := make([]ReportCell, len(row))
		for i, value := range row {
			cells[i] = ReportCell{answer.Text(answer.Columns[i], value), right[i]}
		}
		p.Rows = append(p.Rows, cells)
	}
}

func change(answer reports.Answer, column reports.Column, now, before any) string {
	was := answer.Text(column, before)
	a, known := now.(float64)
	b, knownBefore := before.(float64)
	if !known || !knownBefore || b <= 0 {
		return was + " the period before"
	}

	switch percent := int(math.Round((a - b) / b * 100)); {
	case percent > 0:
		return fmt.Sprintf("%d%% up from %s", percent, was)
	case percent < 0:
		return fmt.Sprintf("%d%% down from %s", -percent, was)
	}

	return "About the same as " + was
}
