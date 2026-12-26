package reports

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const (
	maxName  = 120
	maxTiles = 24
)

// Charts are the ways to show an answer.
const (
	ChartNumber = "number"
	ChartLine   = "line"
	ChartBars   = "bars"
	ChartTable  = "table"
)

// Draft is what someone fills in for a report.
type Draft struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Shared      bool     `json:"shared"`
	Chart       string   `json:"chart"`
	TimeZone    string   `json:"time_zone"`
	Question    Question `json:"question"`
}

// check finds what is wrong with a draft, without asking the database.
func (d Draft) check(ctx context.Context, viewer Viewer) error {
	if _, err := time.LoadLocation(d.TimeZone); err != nil || d.TimeZone == "" || d.TimeZone == "Local" {
		return &Problem{"time_zone", "Choose a time zone."}
	}
	if err := checkName(d.Name); err != nil {
		return err
	}
	if err := d.Question.Suits(d.Chart); err != nil {
		return err
	}

	return d.Question.check(ctx, viewer, d.TimeZone)
}

func checkName(name string) error {
	if name = strings.TrimSpace(name); name == "" || len([]rune(name)) > maxName {
		return &Problem{"name", "Enter a name of up to 120 characters."}
	}

	return nil
}

// Suits reports whether a chart can show the answer.
func (q Question) Suits(chart string) error {
	if len(q.Columns) > 0 && chart != ChartTable {
		return &Problem{"chart", "A list can only be a table."}
	}

	first := Group{}
	if len(q.Groups) > 0 {
		first = q.Groups[0]
	}

	switch chart {
	case ChartTable:
		return nil
	case ChartNumber:
		if len(q.Groups) > 0 {
			return &Problem{"chart", "A number can't be grouped. Take the groups off, or choose another chart."}
		}

		return nil
	case ChartLine:
		if !goesOn(first.Step) {
			return &Problem{"chart", "A line needs to be grouped by a date first."}
		}

		return nil
	case ChartBars:
		if len(q.Groups) != 1 {
			return &Problem{"chart", "Bars need to be grouped by one thing."}
		}

		return nil
	}

	return &Problem{"chart", "Choose how to show the report."}
}

// Seen finds the reports that a viewer may open: their own and shared ones.
func Seen(viewer Viewer) *model.Builder[models.Report] {
	return model.Query[models.Report]().WhereRaw("(reports.shared or reports.user_id = ?)", viewer.UserID)
}

// SeenDashboards finds the dashboards that a viewer may open.
func SeenDashboards(viewer Viewer) *model.Builder[models.Dashboard] {
	return model.Query[models.Dashboard]().WhereRaw("(dashboards.shared or dashboards.user_id = ?)", viewer.UserID)
}

// Owns reports whether a viewer may change something that userID made. What is
// shared belongs to everyone who may share.
func (v Viewer) Owns(userID *int64, shared bool) bool {
	return userID != nil && *userID == v.UserID || shared && v.Can(access.ManageReports)
}

// Of returns the question that a report asks.
func Of(report models.Report) (Question, error) {
	var q Question

	return q, json.Unmarshal(report.Question.V, &q)
}

// Save creates or changes a report.
func Save(ctx context.Context, viewer Viewer, report *models.Report, d Draft) error {
	if err := d.check(ctx, viewer); err != nil {
		return err
	}
	if d.Shared && !report.Shared && !viewer.Can(access.ManageReports) {
		return &Problem{"shared", "You can't share reports. Ask an owner or a manager."}
	}

	question, err := json.Marshal(d.Question)
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if report.Shared && !d.Shared {
			used, err := model.Query[models.Dashboard]().WhereEq("shared", true).
				WhereRaw("exists (select 1 from dashboard_tiles t where t.dashboard_id = dashboards.id and t.report_id = ?)", report.ID).Exists(ctx)
			if err != nil {
				return err
			}
			if used {
				return &Problem{"shared", "This report is on a dashboard that others can see. Take it off there first."}
			}
		}

		if report.ID == 0 {
			report.UserID = &viewer.UserID
		}
		report.Name, report.Description, report.Shared = strings.TrimSpace(d.Name), strings.TrimSpace(d.Description), d.Shared
		report.Chart, report.TimeZone, report.Question = d.Chart, d.TimeZone, db.NewJSON(json.RawMessage(question))

		return models.Save(ctx, report.ID, report)
	})
}

// Board is what someone fills in for a dashboard.
type Board struct {
	Name   string `json:"name"`
	Shared bool   `json:"shared"`
	Tiles  []Tile `json:"tiles"`
}

type Tile struct {
	ReportID int64 `json:"report_id"`
	Width    int   `json:"width"`
}

// SaveDashboard creates or changes a dashboard with its tiles. Sharing it also
// shares the reports on it, or others would see gaps.
func SaveDashboard(ctx context.Context, viewer Viewer, dashboard *models.Dashboard, b Board) error {
	if err := checkName(b.Name); err != nil {
		return err
	}
	if len(b.Tiles) > maxTiles {
		return &Problem{"tiles", "A dashboard can have up to 24 reports."}
	}
	if b.Shared && !dashboard.Shared && !viewer.Can(access.ManageReports) {
		return &Problem{"shared", "You can't share dashboards. Ask an owner or a manager."}
	}

	ids := []int64{}
	for _, tile := range b.Tiles {
		if tile.Width < 1 || tile.Width > 4 {
			return &Problem{"tiles", "Choose a width for every report."}
		}
		if !slices.Contains(ids, tile.ReportID) {
			ids = append(ids, tile.ReportID)
		}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if len(ids) > 0 {
			seen, err := Seen(viewer).WhereIn("id", ids).LockForUpdate().Get(ctx)
			if err != nil {
				return err
			}
			if len(seen) != len(ids) {
				return &Problem{"tiles", "One of these reports was deleted, or isn't shared with you anymore."}
			}

			if err := shareAll(ctx, viewer, seen, b.Shared); err != nil {
				return err
			}
		}

		if dashboard.ID == 0 {
			dashboard.UserID = &viewer.UserID
		}
		dashboard.Name, dashboard.Shared = strings.TrimSpace(b.Name), b.Shared
		if err := models.Save(ctx, dashboard.ID, dashboard); err != nil {
			return err
		}

		if _, err := model.Query[models.DashboardTile]().WhereEq("dashboard_id", dashboard.ID).Delete(ctx); err != nil {
			return err
		}

		for i, tile := range b.Tiles {
			row := models.DashboardTile{DashboardID: dashboard.ID, ReportID: tile.ReportID, Width: tile.Width, Position: i}
			if err := model.Create(ctx, &row); err != nil {
				return err
			}
		}

		return nil
	})
}

// AddTo saves a new report and puts it at the end of a dashboard.
func AddTo(ctx context.Context, viewer Viewer, dashboard models.Dashboard, d Draft) error {
	slices.SortFunc(dashboard.Tiles, func(a, b models.DashboardTile) int { return a.Position - b.Position })

	return db.Transaction(ctx, func(ctx context.Context) error {
		var report models.Report
		if err := Save(ctx, viewer, &report, d); err != nil {
			return err
		}

		board := Board{Name: dashboard.Name, Shared: dashboard.Shared}
		for _, tile := range dashboard.Tiles {
			board.Tiles = append(board.Tiles, Tile{tile.ReportID, tile.Width})
		}
		board.Tiles = append(board.Tiles, Tile{report.ID, widths[d.Chart]})

		return SaveDashboard(ctx, viewer, &dashboard, board)
	})
}

// widths are how wide each chart starts out.
var widths = map[string]int{ChartNumber: 1, ChartLine: 4, ChartBars: 2, ChartTable: 2}

func shareAll(ctx context.Context, viewer Viewer, seen []models.Report, shared bool) error {
	if !shared {
		return nil
	}

	for _, report := range seen {
		if report.Shared {
			continue
		}
		if !viewer.Can(access.ManageReports) {
			return &Problem{"tiles", "Others can see this dashboard, so it can only have shared reports."}
		}

		if err := model.Update(ctx, &report, db.Values{"shared": true}); err != nil {
			return err
		}
	}

	return nil
}

// Prune deletes what someone who left had for themselves. What they shared
// stays.
func Prune(ctx context.Context) error {
	if _, err := model.Query[models.Dashboard]().WhereNull("user_id").WhereEq("shared", false).Delete(ctx); err != nil {
		return err
	}

	_, err := model.Query[models.Report]().WhereNull("user_id").WhereEq("shared", false).Delete(ctx)

	return err
}

// check compiles a question to find out what is wrong with it.
func (q Question) check(ctx context.Context, viewer Viewer, zone string) error {
	s, err := settingOf(ctx, viewer, Scope{Zone: zone})
	if err != nil {
		return err
	}

	current, _, err := q.Period.span(date.Now(ctx), s.zone)
	if err != nil {
		return err
	}

	_, err = q.compile(s, current)

	return err
}
