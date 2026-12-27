// Package reports holds the screens where staff build and read reports.
package reports

import (
	"bytes"
	"context"
	"errors"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/reportemails"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/reports"
)

// entry is a report or a dashboard in the list.
type entry struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Chart       string `json:"chart"`
	Shared      bool   `json:"shared"`
	// By is who made it, or empty when that is the viewer or someone who left.
	By   string `json:"by"`
	Mine bool   `json:"mine"`
	// Count is how many reports are on a dashboard, or how many dashboards show
	// a report.
	Count int `json:"count"`
}

func Index(r *web.Request) *web.Response {
	viewer := viewerOf(r)

	dashboards, err := reports.SeenDashboards(viewer).With("user", "tiles").OrderBy("name").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	found, err := reports.Seen(viewer).With("user").OrderBy("name").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	boards, used := []entry{}, map[int64]int{}
	for _, d := range dashboards {
		boards = append(boards, entry{ID: d.ID, Name: d.Name, Shared: d.Shared, By: by(viewer, d.User), Mine: mine(viewer, d.UserID), Count: len(d.Tiles)})
		for _, tile := range d.Tiles {
			used[tile.ReportID]++
		}
	}

	list := []entry{}
	for _, f := range found {
		list = append(list, entry{
			ID: f.ID, Name: f.Name, Description: f.Description, Chart: f.Chart, Shared: f.Shared,
			By: by(viewer, f.User), Mine: mine(viewer, f.UserID), Count: used[f.ID],
		})
	}

	return inertia.Render("Admin/Reports/Index", inertia.Props{
		"dashboards": boards, "reports": list, "ready": reports.ReadyFor(r, viewer),
	})
}

func mine(viewer reports.Viewer, userID *int64) bool {
	return userID != nil && *userID == viewer.UserID
}

func by(viewer reports.Viewer, user *models.User) string {
	if user == nil || user.ID == viewer.UserID {
		return ""
	}

	return user.Name
}

func viewerOf(r *web.Request) reports.Viewer {
	return reports.ViewerOf(*models.CurrentUser(r), access.From(r))
}

func find(r *web.Request) (reports.Viewer, models.Report, error) {
	viewer := viewerOf(r)
	report, err := reports.Seen(viewer).FromRouteBy(r, "report", "id")

	return viewer, report, err
}

// own finds a report that the viewer may change.
func own(r *web.Request) (reports.Viewer, models.Report, error) {
	viewer, report, err := find(r)
	if err == nil {
		err = auth.Allow(viewer.Owns(report.UserID, report.Shared))
	}

	return viewer, report, err
}

type createQuery struct {
	// Copy is a report to start from.
	Copy int64 `json:"copy"`
	// Dashboard is where to put the report once it is saved.
	Dashboard int64 `json:"dashboard"`
}

func Create(r *web.Request) *web.Response {
	q, err := r.Query[createQuery]()
	if err != nil {
		return web.Fail(err)
	}

	viewer := viewerOf(r)

	var from *models.Report
	if q.Copy != 0 {
		original, err := reports.Seen(viewer).Find(r, q.Copy)
		if err != nil {
			return web.Fail(err)
		}

		original.ID, original.Shared = 0, false
		original.Name = str.Limit(original.Name, 100) + " (copy)"
		from = &original
	}

	props, err := builder(r, viewer, from)
	if err != nil {
		return web.Fail(err)
	}

	if q.Dashboard != 0 {
		dashboard, err := reports.SeenDashboards(viewer).Find(r, q.Dashboard)
		if err != nil {
			return web.Fail(err)
		}
		props["dashboard"] = map[string]any{"id": dashboard.ID, "name": dashboard.Name, "shared": dashboard.Shared}
	}

	return inertia.Render("Admin/Reports/Form", props)
}

func builder(ctx context.Context, viewer reports.Viewer, report *models.Report) (inertia.Props, error) {
	var current reports.Question
	if report != nil {
		var err error
		if current, err = reports.Of(*report); err != nil {
			return nil, err
		}
	}

	sources, err := reports.Offered(ctx, viewer, current.Source)

	return inertia.Props{
		"report": report, "sources": sources, "periods": reports.Periods, "can_share": viewer.Can(access.ManageReports), "dashboard": nil,
	}, err
}

type form struct {
	reports.Draft

	// DashboardID is where a new report goes, or 0.
	DashboardID int64 `json:"dashboard_id"`
}

func Store(r *web.Request) *web.Response {
	f, err := r.JSON[form]()
	if err != nil {
		return web.Fail(err)
	}

	viewer := viewerOf(r)

	var report models.Report
	if f.DashboardID == 0 {
		err = reports.Save(r, viewer, &report, f.Draft)

		return respond.Moved(r, err, "/admin/reports/"+strconv.FormatInt(report.ID, 10), "Report saved.")
	}

	dashboard, err := reports.SeenDashboards(viewer).With("tiles").Find(r, f.DashboardID)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Allow(viewer.Owns(dashboard.UserID, dashboard.Shared)); err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, reports.AddTo(r, viewer, dashboard, f.Draft), "/admin/dashboards/"+strconv.FormatInt(dashboard.ID, 10), "Report added.")
}

func Show(r *web.Request) *web.Response {
	viewer, report, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	emails, err := reportemails.Props(r, viewer, "report_id", report.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Reports/Show", inertia.Props{
		"report": report, "periods": reports.Periods, "mine": viewer.Owns(report.UserID, report.Shared), "mailing": emails,
	})
}

func Edit(r *web.Request) *web.Response {
	viewer, report, err := own(r)
	if err != nil {
		return web.Fail(err)
	}

	props, err := builder(r, viewer, &report)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Reports/Form", props)
}

func Update(r *web.Request) *web.Response {
	viewer, report, err := own(r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[form]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, reports.Save(r, viewer, &report, f.Draft), "/admin/reports/"+strconv.FormatInt(report.ID, 10), "Report saved.")
}

func Destroy(r *web.Request) *web.Response {
	_, report, err := own(r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, model.Delete(r, &report), "/admin/reports", "Report deleted.")
}

// around is what someone chose above a report or a dashboard.
type around struct {
	Period  string `json:"period"`
	From    string `json:"from"`
	To      string `json:"to"`
	StoreID int64  `json:"store_id"`
}

func ask(r *web.Request, rows int) (models.Report, reports.Answer, error) {
	viewer, report, err := find(r)
	if err != nil {
		return report, reports.Answer{}, err
	}

	chosen, err := r.Query[around]()
	if err != nil {
		return report, reports.Answer{}, err
	}

	q, err := reports.Of(report)
	if err != nil {
		return report, reports.Answer{}, err
	}
	if chosen.Period != "" {
		q.Period = reports.Period{ID: chosen.Period, From: chosen.From, To: chosen.To}
	}

	answer, err := reports.From(r).Ask(r, viewer, q, reports.Scope{StoreID: chosen.StoreID, Zone: report.TimeZone, Rows: rows})

	return report, answer, err
}

// ShowAnswer answers a report for the page that shows it.
func ShowAnswer(r *web.Request) *web.Response {
	_, answer, err := ask(r, 0)

	return answered(answer, err)
}

// answered sends an answer, or the reason why there is none, which takes the
// place of the chart.
func answered(answer reports.Answer, err error) *web.Response {
	hidden, isHidden := errors.AsType[*reports.Hidden](err)
	problem, isProblem := errors.AsType[*reports.Problem](err)

	switch {
	case isHidden:
		return web.JSON(map[string]any{"refused": hidden.Error(), "field": ""})
	case isProblem:
		return web.JSON(map[string]any{"refused": problem.Message, "field": problem.Field})
	case errors.Is(err, reports.ErrSlow):
		return web.JSON(map[string]any{"refused": "This took too long, so Slate stopped it to keep your store fast. Try a shorter period or fewer groups.", "field": ""})
	case err != nil:
		return web.Fail(err)
	}

	return web.JSON(answer)
}

// StorePreview answers a report that isn't saved yet.
func StorePreview(r *web.Request) *web.Response {
	d, err := r.JSON[reports.Draft]()
	if err != nil {
		return web.Fail(err)
	}

	if err := d.Question.Suits(d.Chart); err != nil {
		return answered(reports.Answer{}, err)
	}

	return answered(reports.From(r).Ask(r, viewerOf(r), d.Question, reports.Scope{Zone: d.TimeZone}))
}

// Export sends all rows of a report as a file for spreadsheets.
func Export(r *web.Request) *web.Response {
	report, answer, err := ask(r, reports.FileRows)
	if err != nil {
		return answered(answer, err)
	}

	var file bytes.Buffer
	if err := answer.WriteCSV(&file); err != nil {
		return web.Fail(err)
	}

	name := str.Slug(report.Name)
	if name == "" {
		name = "report"
	}

	return web.Attachment(name+".csv", &file)
}

type suggestionQuery struct {
	Source string `json:"source"`
	Field  string `json:"field"`
	Search string `json:"search"`
}

func IndexSuggestions(r *web.Request) *web.Response {
	q, err := r.Query[suggestionQuery]()
	if err != nil {
		return web.Fail(err)
	}

	names, err := reports.From(r).Suggestions(r, viewerOf(r), q.Source, q.Field, q.Search)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(names)
}

// IndexMarks says which sources changed since a page last looked.
func IndexMarks(r *web.Request) *web.Response {
	marks, err := reports.Marks(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(marks)
}
