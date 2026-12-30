// Package brandfiles takes the logos, icons, and fonts that staff upload for
// their store's branding.
package brandfiles

import (
	"errors"
	"os"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/branding"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type upload struct {
	Kind string      `json:"kind"`
	File *web.Upload `json:"file"`
}

func (u *upload) Rules() validation.Rules {
	return validation.For(u,
		rule.Field(&u.Kind, rule.Required, rule.In(models.BrandImage, models.BrandFont)),
		rule.Field(&u.File, rule.Required, rule.Max(2*1024)),
	)
}

// Store keeps a logo, an icon, or a font, for the form to save with the rest.
func Store(r *web.Request) *web.Response {
	f, err := r.Validate[upload]()
	if err != nil {
		return web.Fail(err)
	}

	contents, err := os.ReadFile(f.File.Path())
	if err != nil {
		return web.Fail(err)
	}

	file, err := branding.Keep(store.Managing(r), f.Kind, contents)
	if errors.Is(err, branding.ErrUnusable) {
		if f.Kind == models.BrandFont {
			return web.Invalid("file", "Slate can't use this as a font. Choose a WOFF2, WOFF, TTF, or OTF file.")
		}

		return web.Invalid("file", "Slate can't use this as an image. Choose an SVG, PNG, JPG, or WebP file.")
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Created(branding.Describe(file))
}
