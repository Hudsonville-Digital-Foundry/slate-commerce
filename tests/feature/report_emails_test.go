package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/database/factories"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func mailPlan(more ...obj) obj {
	plan := obj{"staff_ids": []int64{}, "addresses": []string{}, "period": "", "every": "day", "day": 1, "hour": 7, "time_zone": "America/Detroit"}
	for _, m := range more {
		for key, value := range m {
			plan[key] = value
		}
	}

	return plan
}

func theReportEmail(t testing.TB, client *laraveltest.Client) models.ReportEmail {
	t.Helper()

	email, err := model.Query[models.ReportEmail]().OrderByDesc("id").First(client.Context())
	must(t, err)

	return email
}

func sendReports(t testing.TB, client *laraveltest.Client) {
	t.Helper()
	must(t, client.Tick("report-emails"))
	deliverEvents(t, client)
}

func TestAReportGoesOutOnSchedule(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	// Wednesday, 9 PM in Detroit...
	client.TravelTo(time.Date(2026, 12, 24, 2, 0, 0, 0, time.UTC))
	soldOn(t, ctx, "1", "Dice", 2, 125_000, time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC))
	soldOn(t, ctx, "2", "Mats", 1, 90_000, time.Date(2026, 12, 24, 13, 0, 0, 0, time.UTC))

	owner := client.Create(factories.User, func(u *models.User) { u.Role = models.RoleOwner })
	staff := client.ActingAs(&owner)
	question := obj{"source": "items", "figures": []obj{{"id": "sales"}}, "groups": []obj{{"field": "product"}}, "period": obj{"id": "today"}}
	staff.PostJSON("/admin/reports", draft("Best sellers", "bars", question, obj{"time_zone": "America/Detroit"})).AssertRedirectContains("/admin/reports/")
	path := "/admin/reports/" + text(lastReport(t, client).ID)

	staff.PostJSON(path+"/emails", mailPlan()).AssertInvalid("staff_ids")
	staff.PostJSON(path+"/emails", mailPlan(obj{"addresses": []string{"nobody"}})).AssertInvalid("addresses")
	staff.PostJSON(path+"/emails", mailPlan(obj{"staff_ids": []int64{owner.ID}, "every": "week", "day": 8})).AssertInvalid("day")
	staff.PostJSON(path+"/emails", mailPlan(obj{"staff_ids": []int64{owner.ID}, "period": "custom"})).AssertInvalid("period")
	staff.PostJSON(path+"/emails", mailPlan(obj{"staff_ids": []int64{owner.ID}, "period": "yesterday"})).AssertRedirectContains("")
	staff.Get(path).AssertPropCount("mailing.emails", 1).AssertProp("mailing.emails.0.period", "yesterday")

	sendReports(t, client)
	sent.AssertNothingSent()

	client.TravelTo(time.Date(2026, 12, 24, 12, 1, 0, 0, time.UTC))
	sendReports(t, client)
	sendReports(t, client)
	sent.AssertSentTimes[mails.Report](1)
	sent.AssertSent(func(m mails.Report, e *mail.Email) bool {
		if len(m.Reports) != 1 || len(m.Reports[0].Rows) != 1 || len(e.Attachments) != 1 {
			t.Fatalf("the email: %+v", m)
		}
		row := m.Reports[0].Rows[0]

		return e.HasTo(owner.Email) && row[0].Text == "Dice" && row[1].Text == "2,500.00 USD" && m.Reports[0].Period == "Yesterday, Dec 23, 2026" && m.Sender == "" && strings.Contains(e.HTML, "Open it in Slate")
	})

	// After a night without the server, an old email isn't worth sending...
	client.TravelTo(time.Date(2026, 12, 26, 3, 0, 0, 0, time.UTC))
	sendReports(t, client)
	sent.AssertSentTimes[mails.Report](1)
	if next := theReportEmail(t, client).NextAt; !next.Equal(time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("the next one is at %v", next)
	}
}

func TestReportEmailsFallOnTheRightDay(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User, func(u *models.User) { u.Role = models.RoleOwner })
	staff := client.ActingAs(&user)
	staff.PostJSON("/admin/reports", draft("Sales", "number", salesQuestion)).AssertRedirectContains("/admin/reports/")
	path := "/admin/reports/" + text(lastReport(t, client).ID) + "/emails"

	for _, test := range []struct {
		now, every string
		day, hour  int
		want       string
	}{
		{"2026-12-23T12:00:00Z", "week", 1, 7, "2026-12-28T12:00:00Z"},
		{"2026-12-28T11:59:00Z", "week", 1, 7, "2026-12-28T12:00:00Z"},
		{"2027-02-01T12:00:00Z", "month", 31, 7, "2027-02-28T12:00:00Z"},
		{"2027-01-31T12:00:00Z", "month", 1, 0, "2027-02-01T05:00:00Z"},
		// The clock goes forward that night...
		{"2027-03-13T13:00:00Z", "day", 1, 7, "2027-03-14T11:00:00Z"},
	} {
		now, _ := time.Parse(time.RFC3339, test.now)
		client.TravelTo(now)
		staff.PostJSON(path, mailPlan(obj{"staff_ids": []int64{user.ID}, "every": test.every, "day": test.day, "hour": test.hour})).AssertRedirectContains("")
		if got := theReportEmail(t, client).NextAt.UTC().Format(time.RFC3339); got != test.want {
			t.Errorf("after %s comes %s, want %s", test.now, got, test.want)
		}
	}
}

func TestEveryoneOnlyGetsWhatTheyMaySee(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	client.TravelTo(time.Date(2026, 12, 24, 2, 0, 0, 0, time.UTC))
	soldOn(t, ctx, "1", "Dice", 1, 500, time.Date(2026, 12, 23, 20, 0, 0, 0, time.UTC))

	manager := client.Create(factories.User, func(u *models.User) { u.Role = models.RoleManager })
	packer := client.Create(factories.User, func(u *models.User) { u.Role = models.RoleFulfillment })
	staff := client.ActingAs(&manager)

	staff.PostJSON("/admin/reports", draft("Customers", "number", obj{"source": "customers", "figures": []obj{{"id": "customers"}}, "period": obj{"id": "all"}})).AssertRedirectContains("/admin/reports/")
	customers := lastReport(t, client)
	staff.PostJSON("/admin/reports", draft("Orders", "table", obj{"source": "orders", "columns": []string{"number"}})).AssertRedirectContains("/admin/reports/")
	orders := lastReport(t, client)
	staff.PostJSON("/admin/dashboards", obj{"name": "Mornings", "tiles": []obj{{"report_id": customers.ID, "width": 1}, {"report_id": orders.ID, "width": 2}}}).AssertRedirectContains("")
	board, err := model.Query[models.Dashboard]().First(ctx)
	must(t, err)
	path := "/admin/dashboards/" + text(board.ID)

	staff.PostJSON(path+"/emails", mailPlan(obj{"period": "yesterday", "staff_ids": []int64{packer.ID}, "addresses": []string{"books@example.com", " Books@example.com "}})).AssertRedirectContains("")
	client.TravelTo(time.Date(2026, 12, 24, 12, 1, 0, 0, time.UTC))
	sendReports(t, client)

	sent.AssertSentTimes[mails.Report](2)
	sent.AssertSent(func(m mails.Report, e *mail.Email) bool {
		return e.HasTo("books@example.com") && !m.Staff && m.Sender == manager.Name && m.Reports[0].Numbers[0].Value == "0" && m.Reports[0].Period == "" &&
			m.Reports[1].Period == "Yesterday, Dec 23, 2026" && len(e.Attachments) == 1
	})
	sent.AssertSent(func(m mails.Report, e *mail.Email) bool {
		return e.HasTo(packer.Email) && m.Reports[0].Refused != "" && len(m.Reports[0].Numbers) == 0 && len(m.Reports[1].Rows) == 1
	})

	// Someone who left gets nothing, not even what the sender may see. Neither do
	// people outside once the sender can't share anymore...
	must(t, model.Delete(ctx, &packer))
	client.TravelTo(time.Date(2026, 12, 25, 12, 1, 0, 0, time.UTC))
	sendReports(t, client)
	sent.AssertSentTimes[mails.Report](3)

	manager.Role = models.RoleFulfillment
	must(t, model.Save(ctx, &manager))
	client.TravelTo(time.Date(2026, 12, 26, 12, 1, 0, 0, time.UTC))
	sendReports(t, client)
	sent.AssertSentTimes[mails.Report](3)
}

func TestStaffWhoCantShareOnlyMailThemselves(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	sent := mailtest.New(client)
	manager := client.Create(factories.User, func(u *models.User) { u.Role = models.RoleManager })
	packer := client.Create(factories.User, func(u *models.User) { u.Role = models.RoleFulfillment })
	boss, staff := client.ActingAs(&manager), client.ActingAs(&packer)

	question := obj{"source": "orders", "figures": []obj{{"id": "placed"}}}
	boss.PostJSON("/admin/reports", draft("Orders", "number", question, obj{"shared": true})).AssertRedirectContains("/admin/reports/")
	report := lastReport(t, client)
	path := "/admin/reports/" + text(report.ID)

	staff.PostJSON(path+"/emails", mailPlan(obj{"staff_ids": []int64{packer.ID, manager.ID}})).AssertInvalid("staff_ids")
	staff.PostJSON(path+"/emails", mailPlan(obj{"staff_ids": []int64{packer.ID}, "addresses": []string{"a@example.com"}})).AssertInvalid("staff_ids")
	boss.PostJSON(path+"/emails", mailPlan(obj{"staff_ids": []int64{manager.ID}})).AssertRedirectContains("")
	bosses := "/admin/report-emails/" + text(theReportEmail(t, client).ID)
	staff.PostJSON(path+"/emails", mailPlan(obj{"staff_ids": []int64{packer.ID}})).AssertRedirectContains("")
	own := "/admin/report-emails/" + text(theReportEmail(t, client).ID)

	staff.Get(path).AssertPropCount("mailing.emails", 1).AssertPropCount("mailing.staff", 1)
	staff.Delete(bosses).AssertNotFound()
	boss.Get(path).AssertPropCount("mailing.emails", 2)
	// What others see depends on the sender, so nobody else changes who they are...
	boss.PutJSON(own, mailPlan(obj{"addresses": []string{"a@example.com"}})).AssertForbidden()

	staff.PostJSON(own+"/tests", nil).AssertRedirectContains("")
	deliverEvents(t, client)
	sent.AssertSentTimes[mails.Report](1)
	sent.AssertSent(func(_ mails.Report, e *mail.Email) bool { return e.HasTo(packer.Email) })

	// It ends when the report isn't theirs to see...
	report.Shared = false
	must(t, model.Save(ctx, &report))
	client.TravelTo(theReportEmail(t, client).NextAt.Add(time.Minute))
	sendReports(t, client)
	stopped, err := model.Query[models.ReportEmail]().WhereEq("user_id", packer.ID).First(ctx)
	must(t, err)
	if stopped.NextAt != nil || stopped.Stopped == "" {
		t.Errorf("it goes on: %+v", stopped)
	}

	boss.Delete(bosses).AssertRedirectContains("")
	client.AssertDatabaseCount("report_emails", 1)
}

func TestReportEmailsStayInTheSendersStores(t *testing.T) {
	client := tests.New(t)
	second, _ := secondStore(t, client)
	user := limitedTo(client, models.RoleManager, second.ID)
	staff := client.NewBrowser().ActingAs(&user)

	question := obj{"source": "orders", "figures": []obj{{"id": "placed"}}}
	staff.PostJSON("/admin/reports", draft("Orders", "number", question)).AssertRedirectContains("/admin/reports/")
	path := "/admin/reports/" + text(lastReport(t, client).ID) + "/emails"

	staff.PostJSON(path, mailPlan(obj{"store_id": models.FirstStore, "staff_ids": []int64{user.ID}})).AssertInvalid("store_id")
	staff.PostJSON(path, mailPlan(obj{"store_id": second.ID, "staff_ids": []int64{user.ID}})).AssertRedirectContains("")
}
