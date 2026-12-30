package branding

import (
	"cmp"
	"context"
	"fmt"
	"html/template"
	"regexp"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Email is what the views of emails know about how the store's look.
type Email struct {
	Palette

	Store      string
	Home       string
	LogoURL    string
	LogoHeight int
	Centered   bool
	Pictures   bool
	Footer     string
	// Night has the colors for mail apps that are set to dark. It is nil for a
	// store with colors of its own, which looks the same to everyone.
	Night *Palette

	Radius       int
	ButtonRadius int
	// FontFaces loads the store's fonts, in the mail apps that can do that.
	FontFaces   template.CSS
	BodyFont    template.CSS
	HeadingFont template.CSS
}

// Color is how staff write a color of their own.
var Color = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Area has the colors for a part of an email.
func (e Email) Area(tone, color string) Palette {
	area := e.Palette
	switch {
	case tone == models.ToneSoft:
		area = e.On(e.Around)
	case tone == models.ToneButton:
		area = e.On(e.Button)
	case tone == models.ToneHeader:
		area = e.On(e.Header)
	case tone == models.ToneOwn && Color.MatchString(color):
		area = e.On(color)
	}
	area.fixed = tone != "" && tone != models.ToneSoft

	return area
}

// Heights are how tall a logo is, in pixels.
var Heights = map[string]int{models.LogoSmall: 32, models.LogoMedium: 48, models.LogoLarge: 72}

type designKey struct{}

// WithDesign shows emails in a design that nobody saved yet.
func WithDesign(ctx context.Context, design models.EmailDesign) context.Context {
	return context.WithValue(ctx, designKey{}, design)
}

// Design is how the emails of the store that ctx is about look.
func Design(ctx context.Context) (models.EmailDesign, error) {
	if design, ok := ctx.Value(designKey{}).(models.EmailDesign); ok {
		return design, nil
	}

	design, err := model.Query[models.EmailDesign]().WhereEq("store_id", store.From(ctx).ID).First(ctx)
	if db.IsNotFound(err) {
		return models.EmailDesign{LogoSize: models.LogoMedium, Pictures: true}, nil
	}

	return design, err
}

// SaveDesign changes how the emails of the store that ctx is about look.
func SaveDesign(ctx context.Context, d models.EmailDesign) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		_, _, err := model.UpdateOrCreate[models.EmailDesign](ctx, db.Values{"store_id": store.From(ctx).ID}, db.Values{
			"logo_id": d.LogoID, "logo_size": d.LogoSize, "centered": d.Centered, "pictures": d.Pictures, "footer": d.Footer, "texts": d.Texts,
		})
		if err != nil {
			return err
		}

		return forget(ctx)
	})
}

// forget deletes the files that the store no longer uses. Those from the last
// day may belong to a form that someone else still has open.
func forget(ctx context.Context) error {
	_, err := model.Query[models.BrandFile]().WhereEq("store_id", store.From(ctx).ID).Where("updated_at", "<", date.Now(ctx).AddDate(0, 0, -1)).
		WhereRaw("not exists (select 1 from brandings b where brand_files.id in (b.logo_id, b.logo_png_id, b.icon_id, b.heading_font_id, b.body_font_id))").
		WhereRaw("not exists (select 1 from email_designs d where brand_files.id = d.logo_id)").
		Delete(ctx)

	return err
}

// ForEmail returns how the emails of the store that ctx is about look.
func ForEmail(ctx context.Context) (Email, error) {
	shop := store.From(ctx)

	look, err := Load(ctx)
	if err != nil {
		return Email{}, err
	}
	design, err := Design(ctx)
	if err != nil {
		return Email{}, err
	}

	email := Email{
		Palette: PaletteOf(models.Branding{PageColor: look.PageColor, TextColor: look.TextColor, ButtonColor: look.ButtonColor, HeaderColor: look.HeaderColor}),
		Store:   shop.Name, Home: shop.SiteURL, LogoHeight: Heights[design.LogoSize], Centered: design.Centered, Pictures: design.Pictures,
		Footer: design.Footer,
	}
	email.Radius = map[string]int{models.CornersSoft: 10, models.CornersRound: 20}[look.Corners]
	email.ButtonRadius = map[string]int{models.CornersSoft: 8, models.CornersRound: 24}[look.Corners]

	logo := look.Logo
	if look.LogoPNG != nil {
		logo = look.LogoPNG
	}
	if design.LogoID != nil {
		file, err := model.Query[models.BrandFile]().Select("id", "name", "variable").WhereEq("store_id", shop.ID).WhereEq("id", *design.LogoID).First[models.BrandFile](ctx)
		if err != nil && !db.IsNotFound(err) {
			return Email{}, err
		}
		if err == nil {
			own := Describe(file)
			logo = &own
		}
	}
	if logo != nil && ShowsInMail(logo.URL) {
		email.LogoURL = shop.Absolute(logo.URL)
	}

	if logo == nil && look.PageColor+look.TextColor+look.ButtonColor+look.HeaderColor == "" {
		night := PaletteOf(models.Branding{PageColor: "#1a2023", ButtonColor: "#c9d6da"})
		email.Night = &night
	}

	body, heading := look.BodyFont, cmp.Or(look.HeadingFont, look.BodyFont)
	if body != nil {
		email.BodyFont = family(body)
		email.FontFaces = face(shop, body)
	}
	if heading != nil {
		email.HeadingFont = family(heading)
		if body == nil || heading.ID != body.ID {
			email.FontFaces += face(shop, heading)
		}
	}

	return email, nil
}

// ShowsInMail reports whether mail apps show an image. Gmail and Outlook leave
// out SVG, and some versions of Outlook WebP too.
func ShowsInMail(address string) bool {
	return strings.HasSuffix(address, ".png") || strings.HasSuffix(address, ".jpg")
}

func family(font *File) template.CSS {
	return template.CSS(fmt.Sprintf("'brand-%d', -apple-system, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif", font.ID))
}

func face(shop *store.Store, font *File) template.CSS {
	weight := "400"
	if font.Variable {
		weight = "100 900"
	}

	return template.CSS(fmt.Sprintf("@font-face { font-family: 'brand-%d'; src: url('%s'); font-weight: %s; }\n", font.ID, shop.Absolute(font.URL), weight))
}
