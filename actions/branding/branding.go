// Package branding covers how the pages that Slate hosts for customers look,
// such as the checkout, so that they fit the store's own site.
package branding

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// File is a logo, an icon, or a font.
type File struct {
	ID       int64  `json:"id"`
	URL      string `json:"url"`
	Variable bool   `json:"variable"`
}

// Look is what pages get to know. resources/js/lib/branding.ts makes the rest of
// the colors from the ones that staff chose.
type Look struct {
	Logo         *File  `json:"logo"`
	Icon         *File  `json:"icon"`
	HeadingFont  *File  `json:"heading_font"`
	BodyFont     *File  `json:"body_font"`
	PageColor    string `json:"page_color"`
	TextColor    string `json:"text_color"`
	ButtonColor  string `json:"button_color"`
	HeaderColor  string `json:"header_color"`
	Corners      string `json:"corners"`
	CreditsSlate bool   `json:"credits_slate"`
}

func Describe(file models.BrandFile) File {
	return File{ID: file.ID, URL: "/brand-files/" + file.Name, Variable: file.Variable}
}

// Load returns how the pages of the store that ctx is about look.
func Load(ctx context.Context) (Look, error) {
	row, err := model.Query[models.Branding]().WhereEq("store_id", store.From(ctx).ID).First(ctx)
	if db.IsNotFound(err) {
		return Look{Corners: models.CornersSoft, CreditsSlate: true}, nil
	}
	if err != nil {
		return Look{}, err
	}

	look := Look{
		PageColor: row.PageColor, TextColor: row.TextColor, ButtonColor: row.ButtonColor, HeaderColor: row.HeaderColor,
		Corners: row.Corners, CreditsSlate: row.CreditsSlate,
	}

	uses := map[int64][]**File{}
	ids := []int64{}
	for _, use := range []struct {
		id *int64
		to **File
	}{{row.LogoID, &look.Logo}, {row.IconID, &look.Icon}, {row.HeadingFontID, &look.HeadingFont}, {row.BodyFontID, &look.BodyFont}} {
		if use.id != nil {
			uses[*use.id] = append(uses[*use.id], use.to)
			ids = append(ids, *use.id)
		}
	}
	if len(ids) == 0 {
		return look, nil
	}

	files, err := model.Query[models.BrandFile]().Select("id", "name", "variable").WhereIn("id", ids).Get[models.BrandFile](ctx)
	for _, file := range files {
		described := Describe(file)
		for _, to := range uses[file.ID] {
			*to = &described
		}
	}

	return look, err
}

// Save changes the branding of the store that ctx is about, and forgets the
// files that it no longer uses. Those from the last day may belong to a form
// that someone else still has open.
func Save(ctx context.Context, b models.Branding) error {
	storeID := store.From(ctx).ID

	return db.Transaction(ctx, func(ctx context.Context) error {
		_, _, err := model.UpdateOrCreate[models.Branding](ctx, db.Values{"store_id": storeID}, db.Values{
			"logo_id": b.LogoID, "icon_id": b.IconID, "heading_font_id": b.HeadingFontID, "body_font_id": b.BodyFontID,
			"page_color": b.PageColor, "text_color": b.TextColor, "button_color": b.ButtonColor, "header_color": b.HeaderColor,
			"corners": b.Corners, "credits_slate": b.CreditsSlate,
		})
		if err != nil {
			return err
		}

		_, err = model.Query[models.BrandFile]().WhereEq("store_id", storeID).Where("updated_at", "<", date.Now(ctx).AddDate(0, 0, -1)).
			WhereRaw("not exists (select 1 from brandings b where brand_files.id in (b.logo_id, b.icon_id, b.heading_font_id, b.body_font_id))").
			Delete(ctx)

		return err
	})
}
