// Package tours welcomes staff and keeps track of their tour of the admin.
package tours

import (
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tour"
)

// Show lists the lessons. Every address of the practice store leads here too,
// because that store is gone once the page loads again.
func Show(*web.Request) *web.Response { return inertia.Render("Admin/Practice", inertia.Props{}) }

type form struct {
	Action string `json:"action"`
	Lesson string `json:"lesson"`
	// Version is the news that was on the screen, if any.
	Version string `json:"version"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Action, rule.Required, rule.In("skip", "dismiss", "start", "finish")),
		rule.Field(&f.Lesson, rule.Regex(tour.Lesson)),
	)
}

func Update(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	if f.Lesson == "" && (f.Action == "start" || f.Action == "finish") {
		return web.Invalid("lesson", "Say which lesson it is.")
	}

	user := models.CurrentUser(r)
	switch f.Action {
	case "skip":
		tour.Skip(r)
	case "dismiss":
		err = tour.Dismiss(r, user, f.Version)
	case "start":
		err = tour.Start(r, user, f.Version, f.Lesson)
	case "finish":
		err = tour.Finish(r, user, f.Lesson)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(tour.Of(r, *user))
}
