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
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func Index(r *web.Request) *web.Response {
	found, err := model.Query[models.Import]().OrderByDesc("id").Limit(20).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Import", inertia.Props{"imports": found, "kinds": importer.Kinds, "parts": importer.WooCommerceParts})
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

	_, err = importer.Run(store.Managing(r), f.Kind, f.File.Name, file)

	return respond.Saved(r, err, "Import finished. See below for what it did.")
}

type wooCommerceForm struct {
	Site   string   `json:"site"`
	Key    string   `json:"key"`
	Secret string   `json:"secret"`
	Parts  []string `json:"parts"`
}

func (f *wooCommerceForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Site, rule.Required, rule.Max(255)),
		rule.Field(&f.Key, rule.Required, rule.Max(255)),
		rule.Field(&f.Secret, rule.Required, rule.Max(255)),
		rule.Field(&f.Parts, rule.Required, rule.Each(rule.In(importer.WooCommerceParts...))),
	)
}

func StoreWooCommerce(r *web.Request) *web.Response {
	f, err := r.Validate[wooCommerceForm]()
	if err != nil {
		return web.Fail(err)
	}

	_, err = importer.Queue(store.Managing(r), importer.Source{Site: f.Site, Key: f.Key, Secret: f.Secret, Parts: f.Parts})

	return respond.Saved(r, err, "The import has started. You can leave this page.")
}
