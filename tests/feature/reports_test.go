package feature_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/database/factories"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/reports"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// soldOn adds a paid order with one line.
func soldOn(t testing.TB, ctx context.Context, number, title string, quantity, price int64, at time.Time, change ...func(*models.Order)) models.Order {
	t.Helper()

	order := models.Order{
		Number: number, Token: number, Source: models.SourceOnline, Email: number + "@example.com", Currency: "USD", Subtotal: quantity * price, Total: quantity * price,
		Status: models.OrderOpen, PaymentStatus: models.PaymentPaid, FulfillmentStatus: models.Unfulfilled, PlacedAt: at, PaidAt: &at,
	}
	for _, c := range change {
		c(&order)
	}
	must(t, model.Create(ctx, &order))
	must(t, model.Create(ctx, &models.OrderItem{OrderID: order.ID, Title: title, Price: price, Quantity: quantity, Total: quantity * price}))

	return order
}

var everyone = reports.Viewer{Can: func(...access.Permission) bool { return true }}

func answer(t testing.TB, ctx context.Context, q reports.Question, zone string) reports.Answer {
	t.Helper()

	found, err := reports.From(ctx).Ask(ctx, everyone, q, reports.Scope{Zone: zone})
	must(t, err)

	return found
}

func TestEverySourceAnswersWithAllItHas(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	sell(t, ctx, "Dice", 500, 4)
	soldOn(t, ctx, "1", "Dice", 2, 500, date.Now(ctx))

	for _, source := range reports.Sources {
		t.Run(source.ID, func(t *testing.T) {
			for _, field := range source.Fields {
				answer(t, ctx, reports.Question{Source: source.ID, Columns: []string{field.ID}}, "America/Detroit")

				group := reports.Group{Field: field.ID}
				if field.Kind == reports.Time {
					group.Step = "week"
				}
				if field.Kind == reports.Text || field.Kind == reports.Choice || field.Kind == reports.YesNo || field.Kind == reports.Time {
					for _, figure := range source.Figures {
						answer(t, ctx, reports.Question{Source: source.ID, Groups: []reports.Group{group}, Figures: []reports.Ask{{ID: figure.ID}}}, "UTC")
					}
				}

				operator, value := "is", "1"
				switch field.Kind {
				case reports.YesNo:
					value = "yes"
				case reports.Time:
					operator = "last_days"
				}
				answer(t, ctx, reports.Question{Source: source.ID, Columns: []string{field.ID}, Filters: []reports.Filter{
					{Field: field.ID, Operator: operator, Values: []string{value}}, {Field: field.ID, Operator: "not_empty"},
				}}, "UTC")

				if field.Kind == reports.Number || field.Kind == reports.Money {
					for _, by := range []string{"sum", "average", "lowest", "highest", "distinct"} {
						answer(t, ctx, reports.Question{Source: source.ID, Figures: []reports.Ask{{ID: field.ID, By: by}}}, "UTC")
					}
				}
			}
		})
	}
}

func TestReportsKnowEveryTableTheyWatch(t *testing.T) {
	marks, err := reports.Marks(tests.New(t).Context())
	must(t, err)

	for _, source := range reports.Sources {
		if marks[source.ID] == "" {
			t.Errorf("%s has no mark", source.ID)
		}
	}
}

func TestReportDaysStartInTheReportsTimeZone(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	client.TravelTo(time.Date(2026, 12, 26, 17, 0, 0, 0, time.UTC))

	// This is still the evening of the 25th in Detroit...
	soldOn(t, ctx, "1", "Dice", 1, 700, time.Date(2026, 12, 26, 3, 0, 0, 0, time.UTC))
	soldOn(t, ctx, "2", "Dice", 1, 300, time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC))

	q := reports.Question{
		Source: "orders", Figures: []reports.Ask{{ID: "sales"}}, Groups: []reports.Group{{Field: "placed_at", Step: "day"}}, Period: reports.Period{ID: "last_7_days"}, Compare: true,
	}

	found := answer(t, ctx, q, "America/Detroit")
	if len(found.Rows) != 7 || found.Rows[0][0] != "2026-12-20" || found.Rows[0][1] != 0 || found.Rows[5][1] != 700.0 || found.Rows[6][1] != 300.0 {
		t.Errorf("rows in Detroit: %v", found.Rows)
	}
	if len(found.Before) != 7 || found.Before[0][0] != "2026-12-13" {
		t.Errorf("the week before: %v", found.Before)
	}

	if found = answer(t, ctx, q, "UTC"); found.Rows[6][1] != 1000.0 {
		t.Errorf("rows in UTC: %v", found.Rows)
	}
}

func TestTodayIsComparedWithTheSamePartOfYesterday(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	client.TravelTo(time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC))

	soldOn(t, ctx, "1", "Dice", 1, 300, time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC))
	soldOn(t, ctx, "2", "Dice", 1, 200, time.Date(2026, 12, 25, 11, 0, 0, 0, time.UTC))
	soldOn(t, ctx, "3", "Dice", 1, 9900, time.Date(2026, 12, 25, 18, 0, 0, 0, time.UTC))

	found := answer(t, ctx, reports.Question{Source: "orders", Figures: []reports.Ask{{ID: "sales"}}, Period: reports.Period{ID: "today"}, Compare: true}, "UTC")
	if found.Rows[0][0] != 300.0 || found.Before[0][0] != 200.0 {
		t.Errorf("today %v, before %v", found.Rows, found.Before)
	}
}

func TestSalesLeaveOutWhatDoesNotCount(t *testing.T) {
	client := tests.New(t)
	ctx, now := client.Context(), date.Now(client.Context())

	soldOn(t, ctx, "1", "Dice", 2, 500, now)
	soldOn(t, ctx, "2", "Dice", 1, 500, now, func(o *models.Order) { o.PaymentStatus, o.RefundedTotal = models.PaymentPartiallyRefunded, 200 })
	soldOn(t, ctx, "3", "Dice", 1, 500, now, func(o *models.Order) { o.Currency = "EUR" })
	soldOn(t, ctx, "4", "Dice", 1, 500, now, func(o *models.Order) { o.PaymentStatus, o.PaidAt = models.PaymentPending, nil })
	soldOn(t, ctx, "5", "Dice", 1, 500, now, func(o *models.Order) {
		o.Status, o.PaymentStatus, o.PaidAt = models.OrderPending, models.PaymentPending, nil
	})

	found := answer(t, ctx, reports.Question{Source: "orders", Figures: []reports.Ask{{ID: "sales"}, {ID: "orders"}, {ID: "placed"}, {ID: "total", By: "sum"}}}, "UTC")
	if row := found.Rows[0]; row[0] != 1300.0 || row[1] != 3.0 || row[2] != 4.0 || row[3] != 2000.0 {
		t.Errorf("figures: %v", row)
	}
}

func TestReportsFilterGroupAndSort(t *testing.T) {
	client := tests.New(t)
	ctx, now := client.Context(), date.Now(client.Context())

	for i, title := range []string{"Dice", "Playmat", "Sleeves"} {
		soldOn(t, ctx, text(int64(i+1)), title, int64(i+1), 100, now)
	}

	q := reports.Question{Source: "items", Figures: []reports.Ask{{ID: "units"}}, Groups: []reports.Group{{Field: "product"}}, Rows: 2}

	found := answer(t, ctx, q, "UTC")
	if len(found.Rows) != 2 || !found.Cut || found.Rows[0][0] != "Sleeves" || found.Rows[0][1] != 3.0 {
		t.Errorf("best sellers: %v", found.Rows)
	}

	q.Sort = &reports.Sort{Column: 0}
	q.Filters = []reports.Filter{{Field: "product", Operator: "is_not", Values: []string{"DICE"}}, {Field: "product", Operator: "contains", Values: []string{"play%", "PLAY"}}}
	if found = answer(t, ctx, q, "UTC"); len(found.Rows) != 1 || found.Rows[0][0] != "Playmat" {
		t.Errorf("filtered: %v", found.Rows)
	}
}

func TestReportsRefuseWhatTheyDoNotKnow(t *testing.T) {
	ctx := tests.New(t).Context()
	units := []reports.Ask{{ID: "units"}}

	for name, q := range map[string]reports.Question{
		"source":        {Source: "users", Figures: units},
		"figure":        {Source: "items", Figures: []reports.Ask{{ID: "count(*)"}}},
		"nothing":       {Source: "items"},
		"aggregate":     {Source: "items", Figures: []reports.Ask{{ID: "quantity", By: "string_agg"}}},
		"sum of text":   {Source: "items", Figures: []reports.Ask{{ID: "sku", By: "sum"}}},
		"field":         {Source: "items", Columns: []string{"password"}},
		"group":         {Source: "items", Figures: units, Groups: []reports.Group{{Field: "tags"}}},
		"step":          {Source: "items", Figures: units, Groups: []reports.Group{{Field: "placed_at", Step: "day'; --"}}},
		"operator":      {Source: "items", Figures: units, Filters: []reports.Filter{{Field: "sku", Operator: "or", Values: []string{"1"}}}},
		"empty filter":  {Source: "items", Figures: units, Filters: []reports.Filter{{Field: "sku", Operator: "is"}}},
		"not a number":  {Source: "items", Figures: units, Filters: []reports.Filter{{Field: "quantity", Operator: "is", Values: []string{"NaN"}}}},
		"sort":          {Source: "items", Figures: units, Sort: &reports.Sort{Column: 1}},
		"period":        {Source: "items", Figures: units, Period: reports.Period{ID: "ever"}},
		"custom period": {Source: "items", Figures: units, Period: reports.Period{ID: "custom", From: "2026-02-01", To: "2026-01-01"}},
	} {
		_, err := reports.From(ctx).Ask(ctx, everyone, q, reports.Scope{Zone: "UTC"})
		if _, ok := err.(*reports.Problem); !ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestReportsOnlyLookAtTheStoresSomeoneMaySee(t *testing.T) {
	client := tests.New(t)
	ctx, now := client.Context(), date.Now(client.Context())
	other := models.Store{Name: "Craft Export", URL: new("https://craft.example")}
	must(t, model.Create(ctx, &other))

	soldOn(t, ctx, "1", "Dice", 1, 100, now)
	soldOn(t, ctx, "2", "Soda", 1, 900, now, func(o *models.Order) { o.StoreID = other.ID })

	q := reports.Question{Source: "orders", Figures: []reports.Ask{{ID: "sales"}}}
	limited := everyone
	limited.Stores = []int64{models.FirstStore}

	for _, c := range []struct {
		viewer reports.Viewer
		store  int64
		want   float64
	}{{everyone, 0, 1000}, {everyone, other.ID, 900}, {limited, 0, 100}, {limited, other.ID, 0}} {
		found, err := reports.From(ctx).Ask(ctx, c.viewer, q, reports.Scope{Zone: "UTC", StoreID: c.store})
		must(t, err)
		if found.Rows[0][0] != c.want {
			t.Errorf("store %d: got %v, want %v", c.store, found.Rows[0][0], c.want)
		}
	}
}

func draft(name, chart string, question obj, more ...obj) obj {
	form := obj{"name": name, "chart": chart, "time_zone": "America/Detroit", "question": question}
	for _, m := range more {
		for key, value := range m {
			form[key] = value
		}
	}

	return form
}

var salesQuestion = obj{"source": "orders", "figures": []obj{{"id": "sales"}}, "period": obj{"id": "last_30_days"}}

func lastReport(t testing.TB, client *laraveltest.Client) models.Report {
	t.Helper()

	report, err := model.Query[models.Report]().OrderByDesc("id").First(client.Context())
	must(t, err)

	return report
}

func TestStaffBuildReportsAndDownloadThem(t *testing.T) {
	client := tests.New(t)
	soldOn(t, client.Context(), "1001", "=Dice", 2, 1250, date.Now(client.Context()))
	manager := signIn(client, models.RoleManager)

	manager.Get("/admin/reports/create").AssertInertia("Admin/Reports/Form")
	manager.PostJSON("/admin/reports/previews", draft("", "number", salesQuestion)).AssertOK().AssertJSONPath("rows.0.0", 2500.0)

	manager.PostJSON("/admin/reports", draft("Best sellers", "table", obj{
		"source": "items", "figures": []obj{{"id": "units"}, {"id": "sales"}}, "groups": []obj{{"field": "product"}},
	})).AssertRedirectContains("/admin/reports/")
	path := "/admin/reports/" + text(lastReport(t, client).ID)

	manager.Get(path).AssertInertia("Admin/Reports/Show").AssertProp("report.name", "Best sellers")
	manager.Get(path + "/edit").AssertInertia("Admin/Reports/Form")
	manager.Get(path+"/answer?period=today").AssertOK().AssertJSONPath("rows.0.2", 2500.0)

	if file := manager.Get(path + "/rows.csv").AssertOK().Body; !strings.Contains(file, "Product,Units sold,Item sales (USD)\n'=Dice,2,25.00") {
		t.Errorf("file: %s", file)
	}

	manager.PutJSON(path, draft("", "table", salesQuestion)).AssertInvalid("name")
	manager.PutJSON(path, draft("Sales", "line", salesQuestion)).AssertInvalid("chart")
	manager.Delete(path).AssertRedirect("/admin/reports")
	client.AssertDatabaseCount("reports", 0)
}

func TestReportsShowWhatTheirViewerMaySee(t *testing.T) {
	client := tests.New(t)
	manager, packer := signIn(client, models.RoleManager), signIn(client, models.RoleFulfillment)

	customers := obj{"source": "customers", "columns": []string{"name", "email"}, "period": obj{"id": "all"}}
	manager.PostJSON("/admin/reports", draft("Private", "number", salesQuestion)).AssertRedirectContains("/admin/reports/")
	private := "/admin/reports/" + text(lastReport(t, client).ID)
	manager.PostJSON("/admin/reports", draft("Everyone we know", "table", customers, obj{"shared": true})).AssertRedirectContains("/admin/reports/")
	shared := "/admin/reports/" + text(lastReport(t, client).ID)

	for _, path := range []string{private, private + "/answer", private + "/rows.csv", private + "/edit"} {
		packer.Get(path).AssertNotFound()
	}

	packer.Get(shared).AssertOK()
	packer.Get(shared+"/answer").AssertOK().AssertJSONPath("refused", "You don't have access to customers.").AssertJSONMissingPath("rows")
	packer.Get(shared+"/rows.csv").AssertJSONPath("refused", "You don't have access to customers.")
	packer.Get(shared + "/edit").AssertForbidden()
	packer.Delete(shared).AssertForbidden()

	// The order's customer needs the same permission, as a column and as a filter...
	for _, question := range []obj{
		{"source": "orders", "columns": []string{"number", "email"}},
		{"source": "orders", "columns": []string{"number"}, "filters": []obj{{"field": "email", "operator": "contains", "values": []string{"a"}}}},
	} {
		packer.PostJSON("/admin/reports/previews", draft("", "table", question)).AssertJSONMissingPath("rows").AssertJSONPath("field", "")
		packer.PostJSON("/admin/reports", draft("Emails", "table", question)).AssertInvalid("question")
	}

	packer.PostJSON("/admin/reports", draft("For all", "number", salesQuestion, obj{"shared": true})).AssertInvalid("shared")
	packer.Get("/admin/reports/suggestions?source=customers&field=email&search=a").AssertJSON([]string{})
}

func TestSharingADashboardSharesItsReports(t *testing.T) {
	client := tests.New(t)
	manager, packer := signIn(client, models.RoleManager), signIn(client, models.RoleFulfillment)

	manager.PostJSON("/admin/reports", draft("Sales", "number", salesQuestion)).AssertRedirectContains("/admin/reports/")
	report := lastReport(t, client)
	manager.PostJSON("/admin/dashboards", obj{"name": "The shop", "tiles": []obj{{"report_id": report.ID, "width": 2}}}).AssertRedirectContains("/admin/dashboards/")

	board, err := model.Query[models.Dashboard]().First(client.Context())
	must(t, err)
	path := "/admin/dashboards/" + text(board.ID)

	packer.Get(path).AssertNotFound()
	manager.PutJSON(path, obj{"name": "The shop", "shared": true, "tiles": []obj{{"report_id": report.ID, "width": 4}}}).AssertRedirectContains("")
	packer.Get(path).AssertInertia("Admin/Reports/Dashboard").AssertProp("tiles.0.width", 4).AssertProp("mine", false)
	packer.Get("/admin/reports/" + text(report.ID) + "/answer").AssertOK()
	packer.PutJSON(path, obj{"name": "Mine now"}).AssertForbidden()

	manager.PutJSON("/admin/reports/"+text(report.ID), draft("Sales", "number", salesQuestion)).AssertInvalid("shared")
	manager.PostJSON("/admin/reports", draft("Orders", "number", salesQuestion, obj{"dashboard_id": board.ID})).AssertRedirect(path)
	client.AssertDatabaseCount("dashboard_tiles", 2)

	manager.Delete(path).AssertRedirect("/admin/reports")
	client.AssertDatabaseCount("reports", 2)
}

func TestReadyMadeDashboards(t *testing.T) {
	client := tests.New(t)
	manager := signIn(client, models.RoleManager)

	manager.Get("/admin/reports").AssertInertia("Admin/Reports/Index").AssertPropCount("ready", len(reports.ReadyMade))
	signIn(client, models.RoleFulfillment).Get("/admin/reports").AssertPropCount("ready", 1)

	for _, ready := range reports.ReadyMade {
		manager.PostJSON("/admin/dashboards", obj{"ready": ready.ID, "time_zone": "America/Detroit"}).AssertRedirectContains("/admin/dashboards/")
	}

	made, err := model.Query[models.Report]().Get(client.Context())
	must(t, err)
	for _, report := range made {
		manager.Get("/admin/reports/" + text(report.ID) + "/answer").AssertOK().AssertJSONMissingPath("refused")
	}
}

func TestSomeonesOwnReportsGoWhenTheyLeave(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	user := client.Create(factories.User)

	for _, shared := range []bool{true, false} {
		must(t, model.Create(ctx, &models.Report{UserID: &user.ID, Name: "Sales", Shared: shared, Question: db.NewJSON(json.RawMessage(`{}`))}))
	}
	must(t, model.Delete(ctx, &user))
	must(t, reports.Prune(ctx))

	client.AssertDatabaseCount("reports", 1)
}

// one is the only number that a report without groups comes to.
func one(t testing.TB, ctx context.Context, source, figure string) any {
	t.Helper()

	return answer(t, ctx, reports.Question{Source: source, Figures: []reports.Ask{{ID: figure}}, Period: reports.Period{ID: "all"}}, "UTC").Rows[0][0]
}

func TestReportsAddUpWhatHappensAtTheCounter(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	now := date.Now(ctx)
	place := mainLocation(t, ctx)
	robin := models.Customer{FirstName: "Robin"}
	must(t, model.Create(ctx, &robin))

	trade := models.TradeIn{
		Key: "a", Number: "T1", StoreID: 1, CustomerID: robin.ID, LocationID: place, Status: models.TradeInAccepted, Currency: "USD", Payout: models.PayoutCredit, Total: 3000, DecidedAt: &now,
	}
	must(t, model.Create(ctx, &trade))
	must(t, model.Create(ctx, &models.TradeInItem{TradeInID: trade.ID, Key: "b", Title: "Catan", Quantity: 2, Price: 4000, Cash: 1000, Credit: 1500}))
	must(t, model.Create(ctx, &models.TradeIn{Key: "c", Number: "T2", StoreID: 1, CustomerID: robin.ID, LocationID: place, Status: models.TradeInDeclined, Currency: "USD", DecidedAt: &now}))

	repair := models.Repair{Key: "a", Number: "R1", Token: "a", StoreID: 1, CustomerID: robin.ID, LocationID: place, Status: models.RepairWorking, Device: "Game Boy", Currency: "USD", TaxTotal: 300}
	must(t, model.Create(ctx, &repair))
	must(t, model.Create(ctx, &models.RepairItem{RepairID: repair.ID, Kind: models.RepairLabor, Title: "New screen", Quantity: 1, Price: 4000}))
	must(t, model.Create(ctx, &models.RepairItem{RepairID: repair.ID, Kind: models.RepairPart, Title: "Screen", Quantity: 2, Price: 500}))
	must(t, model.Create(ctx, &models.RepairPayment{RepairID: repair.ID, Method: models.PayoutCash, Amount: 1000, Key: "a", PaidAt: now}))
	must(t, model.Create(ctx, &models.RepairPayment{RepairID: repair.ID, Method: models.PayoutCash, Amount: 500, Key: "b", PaidAt: now}))

	for _, want := range []struct {
		source, figure string
		value          float64
	}{
		{"trade_ins", "paid", 3000}, {"trade_ins", "accepted_share", 50}, {"trade_in_items", "paid", 3000}, {"trade_in_items", "worth", 8000},
		{"repairs", "total", 5300}, {"repairs", "to_pay", 3800}, {"repairs", "open", 1}, {"repair_lines", "units", 3}, {"repair_payments", "amount", 1500},
	} {
		if got := one(t, ctx, want.source, want.figure); got != want.value {
			t.Errorf("%s of %s: got %v, want %v", want.figure, want.source, got, want.value)
		}
	}
}

func TestStaffWorkOutFiguresOfTheirOwn(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	soldOn(t, ctx, "1", "Dice", 1, 1000, date.Now(ctx))
	soldOn(t, ctx, "2", "Dice", 1, 501, date.Now(ctx))

	ask := func(made ...reports.Made) (reports.Answer, error) {
		return reports.From(ctx).Ask(ctx, everyone, reports.Question{
			Source: "orders", Figures: []reports.Ask{{ID: "sales"}, {ID: "orders"}, {ID: "refunded"}}, Made: made, Period: reports.Period{ID: "today"},
		}, reports.Scope{Zone: "UTC"})
	}

	found, err := ask(
		reports.Made{Name: "Sales per order", Left: 0, Operator: "each", Right: 1},
		reports.Made{Name: "Refunded share", Left: 2, Operator: "share", Right: 0},
		reports.Made{Name: "Kept", Left: 0, Operator: "minus", Right: 2},
	)
	must(t, err)
	if row := found.Rows[0]; row[3] != 751.0 || row[4] != 0.0 || row[5] != 1501.0 {
		t.Errorf("own figures: %v", row)
	}
	if found.Columns[3].Kind != reports.Money || found.Columns[4].Kind != reports.Percent || found.Columns[5].Name != "Kept" {
		t.Errorf("columns: %+v", found.Columns)
	}

	// Nothing to divide by isn't an error, and dollars plus orders is...
	found, err = ask(reports.Made{Name: "Odd", Left: 0, Operator: "each", Right: 2})
	must(t, err)
	if found.Rows[0][3] != nil {
		t.Errorf("divided by zero: %v", found.Rows[0])
	}

	for _, wrong := range []reports.Made{
		{Name: "Sum", Left: 0, Operator: "plus", Right: 1}, {Name: "", Left: 0, Operator: "each", Right: 1},
		{Name: "Far", Left: 0, Operator: "each", Right: 9}, {Name: "SQL", Left: 0, Operator: "; drop", Right: 1},
	} {
		if _, err := ask(wrong); err == nil {
			t.Errorf("%+v was accepted", wrong)
		}
	}
}

func TestReportsOfferWhatIsSwitchedOnAndAllowed(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	offered := func(viewer reports.Viewer, current string) string {
		sources, err := reports.Offered(ctx, viewer, current)
		must(t, err)

		ids := ""
		for _, source := range sources {
			ids += " " + source.ID
		}

		return ids + " "
	}

	if ids := offered(everyone, ""); strings.Contains(ids, " repairs ") {
		t.Errorf("repairs are offered while they're off: %s", ids)
	}
	if ids := offered(everyone, "repairs"); !strings.Contains(ids, " repairs ") {
		t.Errorf("a report about repairs can't be changed: %s", ids)
	}

	enable(t, ctx, "repairs", nil)
	enable(t, ctx, "singles", nil)
	if ids := offered(everyone, ""); !strings.Contains(ids, " repairs ") || !strings.Contains(ids, " lots ") {
		t.Errorf("repairs or lots are missing: %s", ids)
	}

	noCosts := reports.Viewer{Can: func(needs ...access.Permission) bool { return !slices.Contains(needs, access.ViewCosts) }}
	if ids := offered(noCosts, ""); strings.Contains(ids, " lots ") {
		t.Errorf("lots are offered without their costs: %s", ids)
	}
	if _, err := reports.From(ctx).Ask(ctx, noCosts, reports.Question{Source: "lots", Figures: []reports.Ask{{ID: "lots"}}}, reports.Scope{Zone: "UTC"}); err == nil {
		t.Error("lots were shown without their costs")
	}
}

func TestReportsAddUpWhatCustomersComeBackFor(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	now := date.Now(ctx)
	robin := models.Customer{FirstName: "Robin"}
	must(t, model.Create(ctx, &robin))

	plan := models.SubscriptionPlan{Name: "Every 2 weeks", Unit: "week", Count: 2, Active: true}
	must(t, model.Create(ctx, &plan))
	subscribe := func(status string) {
		order := soldOn(t, ctx, status, "Coffee", 1, 1200, now)
		s := models.Subscription{
			StoreID: 1, Token: status, CustomerID: robin.ID, OrderID: order.ID, SubscriptionPlanID: plan.ID, Status: status, Unit: "week", Count: 2, Currency: "USD", AnchorAt: now, NextAt: now,
		}
		must(t, model.Create(ctx, &s))
		must(t, model.Create(ctx, &models.SubscriptionItem{SubscriptionID: s.ID, VariantID: sell(t, ctx, "Coffee "+status, 1200, 5).ID, Quantity: 2, Price: 1200}))
	}
	subscribe(models.SubscriptionActive)
	subscribe(models.SubscriptionCanceled)

	for i, points := range []int64{120, 30, -100} {
		kind := models.PointsOrder
		if points < 0 {
			kind = models.PointsRedeemed
		}
		must(t, model.Create(ctx, &models.PointsEntry{StoreID: 1, CustomerID: robin.ID, Points: points, Kind: kind, Key: text(int64(i)), HappenedAt: now}))
	}

	article := models.Article{Kind: "event"}
	must(t, model.Create(ctx, &article))
	event := models.Event{ArticleID: article.ID, TimeZone: "UTC", Admission: models.AdmissionTickets, Seats: new(int64(10)), PerBooking: 4, StartsAt: now}
	must(t, model.Create(ctx, &event))
	night := models.EventDate{EventID: event.ID, StartsAt: now.Add(-time.Hour)}
	must(t, model.Create(ctx, &night))
	must(t, model.Create(ctx, &models.EventDate{EventID: event.ID, StartsAt: now.Add(time.Hour)}))
	for i, status := range []string{models.BookingConfirmed, models.BookingCanceled} {
		booking := models.Booking{StoreID: 1, EventDateID: night.ID, Token: status, Name: "Robin", Status: status}
		must(t, model.Create(ctx, &booking))
		must(t, model.Create(ctx, &models.Ticket{BookingID: booking.ID, Code: "in" + text(int64(i)), CheckedInAt: &now}))
		must(t, model.Create(ctx, &models.Ticket{BookingID: booking.ID, Code: "out" + text(int64(i))}))
	}

	for _, want := range []struct {
		source, figure string
		value          float64
	}{
		// $24.00 every 2 weeks is 26.09 times a year...
		{"subscriptions", "monthly", 5218}, {"subscriptions", "active", 1}, {"points", "earned", 150}, {"points", "redeemed", 100},
		{"event_dates", "seats", 20}, {"event_dates", "tickets", 2}, {"event_dates", "full", 10}, {"tickets", "came", 1}, {"tickets", "missed", 1},
	} {
		if got := one(t, ctx, want.source, want.figure); got != want.value {
			t.Errorf("%s of %s: got %v, want %v", want.figure, want.source, got, want.value)
		}
	}
}
