// Package branding covers how the checkout and the other pages that Slate hosts
// for customers look.
package branding

import (
	"regexp"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/branding"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func Edit(r *web.Request) *web.Response {
	look, err := branding.Load(store.Managing(r))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Website/Branding", inertia.Props{"look": look})
}

var color = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type form struct {
	LogoID        *int64 `json:"logo_id"`
	LogoPNGID     *int64 `json:"logo_png_id"`
	IconID        *int64 `json:"icon_id"`
	HeadingFontID *int64 `json:"heading_font_id"`
	BodyFontID    *int64 `json:"body_font_id"`
	PageColor     string `json:"page_color"`
	TextColor     string `json:"text_color"`
	ButtonColor   string `json:"button_color"`
	HeaderColor   string `json:"header_color"`
	Corners       string `json:"corners"`
	CreditsSlate  bool   `json:"credits_slate"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.PageColor, rule.Regex(color.String())),
		rule.Field(&f.TextColor, rule.Regex(color.String())),
		rule.Field(&f.ButtonColor, rule.Regex(color.String())),
		rule.Field(&f.HeaderColor, rule.Regex(color.String())),
		rule.Field(&f.Corners, rule.Required, rule.In(models.CornersSquare, models.CornersSoft, models.CornersRound)),
	)
}

func Update(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	ctx := store.Managing(r)

	for _, chosen := range []struct {
		field, kind string
		id          *int64
	}{
		{"logo_id", models.BrandImage, f.LogoID}, {"logo_id", models.BrandImage, f.LogoPNGID}, {"icon_id", models.BrandImage, f.IconID},
		{"heading_font_id", models.BrandFont, f.HeadingFontID}, {"body_font_id", models.BrandFont, f.BodyFontID},
	} {
		if chosen.id == nil {
			continue
		}

		found, err := model.Query[models.BrandFile]().WhereEq("id", *chosen.id).WhereEq("store_id", store.From(ctx).ID).WhereEq("kind", chosen.kind).Exists(ctx)
		if err != nil {
			return web.Fail(err)
		}
		if !found {
			return web.Invalid(chosen.field, "Slate doesn't have this file anymore. Upload it again.")
		}
	}

	err = branding.Save(ctx, models.Branding{
		LogoID: f.LogoID, LogoPNGID: f.LogoPNGID, IconID: f.IconID, HeadingFontID: f.HeadingFontID, BodyFontID: f.BodyFontID,
		PageColor: f.PageColor, TextColor: f.TextColor, ButtonColor: f.ButtonColor, HeaderColor: f.HeaderColor,
		Corners: f.Corners, CreditsSlate: f.CreditsSlate,
	})

	return respond.Saved(r, err, "Branding saved. Your customers see it right away.")
}
