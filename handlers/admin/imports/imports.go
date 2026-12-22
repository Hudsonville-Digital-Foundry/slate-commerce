package imports

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

func Index(r *web.Request) *web.Response {
	found, err := model.Query[models.Import]().OrderByDesc("id").Limit(20).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Import", inertia.Props{"imports": found, "kinds": importer.Kinds})
}

type form struct {
	Kind string      `json:"kind"`
	File *web.Upload `json:"file"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Kind, rule.Required, rule.In(importer.Kinds...)), rule.Field(&f.File, rule.Required))
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	file, err := f.File.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer file.Close()

	_, err = importer.Run(r, f.Kind, f.File.Name, file)

	return respond.Saved(r, err, "Import finished. See below for what it did.")
}
