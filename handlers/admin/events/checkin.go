package events

import (
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/resources"
)

// CheckIn is the page that staff scan tickets with on their phone.
func CheckIn(r *web.Request) *web.Response {
	found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	rows, err := describe(r, []models.EventDate{found})
	if err != nil {
		return web.Fail(err)
	}

	guests, err := events.Guests(r, found.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("CheckIn", inertia.Props{"date": rows[0], "guests": guests, "at": date.Now(r)}).WithHeader("Cache-Control", "private, no-store")
}

type scansForm struct {
	Scans []events.Scan `json:"scans"`
}

// StoreScans takes what a phone scanned, which may have been a while ago, and
// answers with the list as it is now, and when that was.
func StoreScans(r *web.Request) *web.Response {
	found, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Bind[scansForm]()
	if err != nil {
		return web.Fail(err)
	}

	results, err := events.Record(r, found.ID, f.Scans, &models.CurrentUser(r).ID)
	if err != nil {
		return problems.Fail(err)
	}

	guests, err := events.Guests(r, found.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"results": results, "guests": guests, "at": date.Now(r)})
}

// ShowWorker is the script that opens the check-in page without internet.
func ShowWorker(*web.Request) *web.Response {
	return web.Text(resources.CheckInWorker).WithHeader("Content-Type", "text/javascript; charset=utf-8").WithHeader("Cache-Control", "no-cache")
}
