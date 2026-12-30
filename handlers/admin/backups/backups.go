// Package backups is where owners choose when backups are made and where copies go.
package backups

import (
	"errors"
	"log/slog"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/backups"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/updates"
)

const shown = 30

func Index(r *web.Request) *web.Response {
	props, err := Props(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Backups", props)
}

// Props has what the page shows, which is also a step of the setup.
func Props(r *web.Request) (inertia.Props, error) {
	server, err := updates.From(r).Server(r)
	if err != nil {
		return nil, err
	}

	plan, err := backups.Load(r)
	if err != nil {
		return nil, err
	}

	places, err := backups.Places(r)
	if err != nil {
		return nil, err
	}

	recent, err := backups.Recent(r, shown)
	if err != nil {
		return nil, err
	}

	state, err := backups.Look(r)

	return inertia.Props{
		"installed": server.Installed, "listens": server.Listens,
		"plan": plan, "places": places, "backups": recent, "state": state,
	}, err
}

// Store asks the server for a backup now.
func Store(r *web.Request) *web.Response {
	err := backups.Start(r)
	for _, expected := range []error{updates.ErrBusy, updates.ErrNoUpdater} {
		if errors.Is(err, expected) {
			return web.Invalid("backup", err.Error())
		}
	}
	if err == nil {
		slog.InfoContext(r, "An owner asked for a backup", "user", models.CurrentUser(r).ID)
	}

	return respond.Saved(r, err, "The server starts on it within a minute.")
}

// UpdatePlan changes when backups are made, and how many stay on the server.
func UpdatePlan(r *web.Request) *web.Response {
	plan, err := r.Validate[backups.Plan]()
	if err != nil {
		return web.Fail(err)
	}

	message := "Saved. Slate doesn't make backups by itself anymore."
	if plan.Enabled {
		message = "Saved. Slate makes your backups from now on."
	}

	return respond.Saved(r, backups.Save(r, plan), message)
}

type placeForm struct {
	images.Bucket
	SecretKey string `json:"secret_key"`
	Folder    string `json:"folder"`
	Keep      *int   `json:"keep"`
}

func (f *placeForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(255)),
		rule.Field(&f.Endpoint, rule.Max(255)),
		rule.Field(&f.Region, rule.Max(100)),
		rule.Field(&f.AccessKey, rule.Max(255)),
		rule.Field(&f.SecretKey, rule.Max(255)),
		rule.Field(&f.Folder, rule.Max(200)),
	)
}

// SavePlace adds or changes a bucket that gets copies.
func SavePlace(r *web.Request) *web.Response {
	f, err := r.Validate[placeForm]()
	if err != nil {
		return web.Fail(err)
	}

	row := models.BackupPlace{}
	if r.PathValue("place") != "" {
		if row, err = model.FromRoute[models.BackupPlace](r, "place"); err != nil {
			return web.Fail(err)
		}
	}

	bucket := f.Bucket
	bucket.SecretKey = f.SecretKey
	err = backups.SavePlace(r, &row, backups.Place{Bucket: bucket, Folder: f.Folder, Keep: f.Keep})

	return respond.Saved(r, err, "Slate tried the bucket and it works. Your next backup goes there too.")
}

// DestroyPlace stops copying to a bucket. What is in it stays.
func DestroyPlace(r *web.Request) *web.Response {
	place, err := model.FromRoute[models.BackupPlace](r, "place")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &place), "Removed. The copies in that bucket are still there.")
}
