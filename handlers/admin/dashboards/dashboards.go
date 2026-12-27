// Package dashboards holds the screen that shows several reports together.
package dashboards

import (
	"encoding/json"
	"slices"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/reportemails"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/reports"
)

type tile struct {
	ReportID int64  `json:"report_id"`
	Width    int    `json:"width"`
	Name     string `json:"name"`
	Chart    string `json:"chart"`
	// Question is what the report asks.
	Question json.RawMessage `json:"question"`
}

type choice struct {
	ID       int64           `json:"id"`
	Name     string          `json:"name"`
	Chart    string          `json:"chart"`
	Question json.RawMessage `json:"question"`
}

type filters struct {
	Period  string `json:"period"`
	StoreID int64  `json:"store_id"`
}

func Show(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}
	if !(reports.Period{ID: f.Period}).Known() || f.Period == "custom" {
		f.Period = ""
	}

	viewer, dashboard, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	mine := viewer.Owns(dashboard.UserID, dashboard.Shared)

	slices.SortFunc(dashboard.Tiles, func(a, b models.DashboardTile) int { return a.Position - b.Position })
	tiles := []tile{}
	for _, t := range dashboard.Tiles {
		tiles = append(tiles, tile{t.ReportID, t.Width, t.Report.Name, t.Report.Chart, t.Report.Question.V})
	}

	choices := []choice{}
	if mine {
		seen, err := reports.Seen(viewer).OrderBy("name").OrderBy("id").Get(r)
		if err != nil {
			return web.Fail(err)
		}
		for _, report := range seen {
			choices = append(choices, choice{report.ID, report.Name, report.Chart, report.Question.V})
		}
	}

	emails, err := reportemails.Props(r, viewer, "dashboard_id", dashboard.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Reports/Dashboard", inertia.Props{
		"dashboard": map[string]any{"id": dashboard.ID, "name": dashboard.Name, "shared": dashboard.Shared},
		"tiles":     tiles, "choices": choices, "mine": mine, "can_share": viewer.Can(access.ManageReports),
		"periods": reports.Periods, "filters": f, "mailing": emails,
	})
}

func find(r *web.Request) (reports.Viewer, models.Dashboard, error) {
	viewer := reports.ViewerOf(*models.CurrentUser(r), access.From(r))
	dashboard, err := reports.SeenDashboards(viewer).With("tiles.report").FromRouteBy(r, "dashboard", "id")

	return viewer, dashboard, err
}

func own(r *web.Request) (reports.Viewer, models.Dashboard, error) {
	viewer, dashboard, err := find(r)
	if err == nil {
		err = auth.Allow(viewer.Owns(dashboard.UserID, dashboard.Shared))
	}

	return viewer, dashboard, err
}

type form struct {
	reports.Board

	// Ready is a ready-made dashboard to start with, or empty.
	Ready    string `json:"ready"`
	TimeZone string `json:"time_zone"`
}

func Store(r *web.Request) *web.Response {
	f, err := r.JSON[form]()
	if err != nil {
		return web.Fail(err)
	}

	viewer := reports.ViewerOf(*models.CurrentUser(r), access.From(r))

	var dashboard models.Dashboard
	message := "Dashboard made. Now put some reports on it."
	if f.Ready != "" {
		message = "Here's your dashboard. Change whatever you like about it."
		dashboard, err = reports.MakeReady(r, viewer, f.Ready, f.TimeZone)
	} else {
		err = reports.SaveDashboard(r, viewer, &dashboard, f.Board)
	}
	if err != nil {
		return problems.Fail(err)
	}

	return respond.Moved(r, nil, "/admin/dashboards/"+strconv.FormatInt(dashboard.ID, 10), message)
}

func Update(r *web.Request) *web.Response {
	viewer, dashboard, err := own(r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[form]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, reports.SaveDashboard(r, viewer, &dashboard, f.Board), "Dashboard saved.")
}

func Destroy(r *web.Request) *web.Response {
	_, dashboard, err := own(r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, model.Delete(r, &dashboard), "/admin/reports", "Dashboard deleted. Its reports are still here.")
}
