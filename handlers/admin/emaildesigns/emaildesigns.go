// Package emaildesigns covers how the emails to a store's customers look, and
// what they say.
package emaildesigns

import (
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/branding"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/mailers"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

func Edit(r *web.Request) *web.Response {
	ctx := store.Managing(r)

	design, err := branding.Design(ctx)
	if err != nil {
		return web.Fail(err)
	}
	look, err := branding.Load(ctx)
	if err != nil {
		return web.Fail(err)
	}

	var logo *branding.File
	if design.LogoID != nil {
		file, err := model.Query[models.BrandFile]().Select("id", "name", "variable").Find[models.BrandFile](ctx, *design.LogoID)
		if err != nil {
			return web.Fail(err)
		}
		described := branding.Describe(file)
		logo = &described
	}

	usual := look.Logo
	if look.LogoPNG != nil {
		usual = look.LogoPNG
	}

	return inertia.Render("Admin/Website/Emails", inertia.Props{
		"design": map[string]any{
			"logo": logo, "logo_size": design.LogoSize, "centered": design.Centered, "pictures": design.Pictures, "footer": design.Footer,
			"texts": map[string]models.EmailText{
				models.EmailOrderConfirmed: design.Texts.V[models.EmailOrderConfirmed],
				models.EmailOrderSent:      design.Texts.V[models.EmailOrderSent],
				models.EmailOrderRefunded:  design.Texts.V[models.EmailOrderRefunded],
			},
		},
		"usual_logo": usual,
		// Mail apps don't show every kind of image...
		"logo_missing": usual != nil && !branding.ShowsInMail(usual.URL),
	})
}

type form struct {
	LogoID   *int64                      `json:"logo_id"`
	LogoSize string                      `json:"logo_size"`
	Centered bool                        `json:"centered"`
	Pictures bool                        `json:"pictures"`
	Footer   string                      `json:"footer"`
	Texts    map[string]models.EmailText `json:"texts"`
	// Email is the one to show or send, which saving leaves out.
	Email string `json:"email"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.LogoSize, rule.Required, rule.In(models.LogoSmall, models.LogoMedium, models.LogoLarge)),
		rule.Field(&f.Footer, rule.Max(1000)),
		rule.Field(&f.Email, rule.In(models.EmailOrderConfirmed, models.EmailOrderSent, models.EmailOrderRefunded)),
	)
}

// read returns the design in a form, or what is wrong with it.
func read(r *web.Request) (form, models.EmailDesign, *web.Response) {
	f, err := r.Validate[form]()
	if err != nil {
		return f, models.EmailDesign{}, web.Fail(err)
	}

	texts := map[string]models.EmailText{}
	for _, email := range []string{models.EmailOrderConfirmed, models.EmailOrderSent, models.EmailOrderRefunded} {
		text := models.EmailText{Heading: strings.TrimSpace(f.Texts[email].Heading), Message: strings.TrimSpace(f.Texts[email].Message)}
		if len([]rune(text.Heading)) > 150 {
			return f, models.EmailDesign{}, web.Invalid(email+"_heading", "Keep the heading under 150 characters.")
		}
		if len([]rune(text.Message)) > 2000 {
			return f, models.EmailDesign{}, web.Invalid(email+"_message", "Keep the message under 2,000 characters.")
		}
		texts[email] = text
	}

	if f.LogoID != nil {
		ctx := store.Managing(r)
		file, err := model.Query[models.BrandFile]().Select("id", "name").WhereEq("id", *f.LogoID).WhereEq("store_id", store.From(ctx).ID).
			WhereEq("kind", models.BrandImage).First[models.BrandFile](ctx)
		if db.IsNotFound(err) {
			return f, models.EmailDesign{}, web.Invalid("logo_id", "Slate doesn't have this file anymore. Upload it again.")
		}
		if err != nil {
			return f, models.EmailDesign{}, web.Fail(err)
		}
		if !branding.ShowsInMail(file.Name) {
			return f, models.EmailDesign{}, web.Invalid("logo_id", "Mail apps can't show this kind of image. Choose a PNG or JPG file.")
		}
	}

	return f, models.EmailDesign{
		LogoID: f.LogoID, LogoSize: f.LogoSize, Centered: f.Centered, Pictures: f.Pictures, Footer: strings.TrimSpace(f.Footer),
		Texts: db.JSON[map[string]models.EmailText]{V: texts},
	}, nil
}

func Update(r *web.Request) *web.Response {
	_, design, problem := read(r)
	if problem != nil {
		return problem
	}

	return respond.Saved(r, branding.SaveDesign(store.Managing(r), design), "Saved. Your next emails look like this.")
}

// StorePreview shows an email in a design before it's saved.
func StorePreview(r *web.Request) *web.Response {
	f, design, problem := read(r)
	if problem != nil {
		return problem
	}

	ctx := branding.WithDesign(store.Managing(r), design)
	sample, err := mails.Sample(ctx, f.Email)
	if err != nil {
		return web.Fail(err)
	}
	email, err := mail.Render(ctx, sample)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]string{"subject": email.Subject, "html": email.HTML})
}

// StoreTest sends the email that the preview shows to whoever asks for it.
func StoreTest(r *web.Request) *web.Response {
	f, design, problem := read(r)
	if problem != nil {
		return problem
	}

	ctx, user := branding.WithDesign(store.Managing(r), design), models.CurrentUser(r)
	account, err := mailers.Main(ctx)
	if err != nil {
		return web.Fail(err)
	}
	if account.Service == mailers.Log {
		return web.Invalid("test", "Slate can't send emails yet. Set that up under Settings, then Email.")
	}

	sample, err := mails.Sample(ctx, f.Email)
	if err != nil {
		return web.Fail(err)
	}
	if err := mail.To(mail.Addr(user.Email)).Send(ctx, sample.AsTest()); err != nil {
		return web.Invalid("test", mailers.Explain(err))
	}

	return respond.Saved(r, nil, "Sent. Check the inbox of "+user.Email+".")
}
