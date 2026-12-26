// Package reportemails lets staff get a report or a dashboard by email.
package reportemails

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/reports"
)

type entry struct {
	models.ReportEmail

	// By is who set it up, or empty when that is the viewer.
	By string `json:"by"`
}

type colleague struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Props is what the page of a report or a dashboard needs to show its emails.
func Props(ctx context.Context, viewer reports.Viewer, column string, id int64) (inertia.Props, error) {
	found, err := reports.EmailsFor(viewer).WhereEq(column, id).Get(ctx)
	if err != nil {
		return nil, err
	}

	emails := []entry{}
	for _, email := range found {
		e := entry{ReportEmail: email}
		if email.UserID != viewer.UserID {
			e.By = email.User.Name
		}
		emails = append(emails, e)
	}

	staff := []colleague{}
	query := model.Query[models.User]().OrderBy("name").OrderBy("id")
	if !viewer.Can(access.ManageReports) {
		query = query.WhereEq("id", viewer.UserID)
	}
	users, err := query.Get(ctx)
	for _, user := range users {
		staff = append(staff, colleague{user.ID, user.Name})
	}

	return inertia.Props{"emails": emails, "staff": staff, "me": viewer.UserID, "can_send": viewer.Can(access.ManageReports)}, err
}

func viewerOf(r *web.Request) reports.Viewer {
	return reports.ViewerOf(*models.CurrentUser(r), access.From(r))
}

func StoreForReport(r *web.Request) *web.Response {
	report, err := reports.Seen(viewerOf(r)).FromRouteBy(r, "report", "id")
	if err != nil {
		return web.Fail(err)
	}

	return save(r, models.ReportEmail{ReportID: &report.ID})
}

func StoreForDashboard(r *web.Request) *web.Response {
	dashboard, err := reports.SeenDashboards(viewerOf(r)).FromRouteBy(r, "dashboard", "id")
	if err != nil {
		return web.Fail(err)
	}

	return save(r, models.ReportEmail{DashboardID: &dashboard.ID})
}

func save(r *web.Request, email models.ReportEmail) *web.Response {
	plan, err := r.JSON[reports.Plan]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, reports.SaveEmail(r, viewerOf(r), &email, plan), "Saved. Slate sends it from now on.")
}

// own finds an email that the viewer set up. Nobody else may change it, because
// those who aren't staff see what its sender may.
func own(r *web.Request) (models.ReportEmail, error) {
	email, err := reports.EmailsFor(viewerOf(r)).FromRouteBy(r, "email", "id")
	if err == nil {
		err = auth.Allow(email.UserID == models.CurrentUser(r).ID)
	}

	return email, err
}

func Update(r *web.Request) *web.Response {
	email, err := own(r)
	if err != nil {
		return web.Fail(err)
	}

	return save(r, email)
}

func Destroy(r *web.Request) *web.Response {
	email, err := reports.EmailsFor(viewerOf(r)).FromRouteBy(r, "email", "id")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &email), "Slate doesn't send it anymore.")
}

// StoreTest sends an email to the viewer alone, to see what the others get.
func StoreTest(r *web.Request) *web.Response {
	email, err := own(r)
	if err != nil {
		return web.Fail(err)
	}

	err = outbox.Publish(r, outbox.ReportDue, reports.Due{EmailID: email.ID, StaffID: email.UserID, At: date.Now(r)})

	return respond.Saved(r, err, "On its way to "+models.CurrentUser(r).Email+".")
}
