package feature_test

import (
	"encoding/binary"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/branding"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const drawing = `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><path d="M0 0h1v1z"/></svg>`

// fontWith is the start of a TTF file, with only the names of its tables.
func fontWith(tables ...string) string {
	font := append([]byte{0, 1, 0, 0}, make([]byte, 8)...)
	binary.BigEndian.PutUint16(font[4:], uint16(len(tables)))
	for _, table := range tables {
		font = append(append(font, table...), make([]byte, 12)...)
	}

	return string(append(font, make([]byte, 64)...))
}

func sendBrandFile(client *laraveltest.Client, kind, name, contents string) *webtest.Response {
	return client.Upload("/admin/website/branding/files", url.Values{"kind": {kind}}, webtest.File{Field: "file", Name: name, Content: []byte(contents)})
}

func look(changes obj) obj {
	all := obj{"page_color": "", "text_color": "", "button_color": "", "header_color": "", "corners": "soft", "credits_slate": true}
	for name, value := range changes {
		all[name] = value
	}

	return all
}

func TestCustomersSeeTheBrandingOfTheStore(t *testing.T) {
	client := tests.New(t)
	order, _ := paidOrder(t, client, 5, 1)
	client.Get("/checkout/orders/"+order.Token).AssertOK().AssertProp("branding.page_color", "").AssertProp("branding.credits_slate", true).
		AssertSee("/slate-icon.svg")

	manager := signIn(client, models.RoleManager).WithoutRedirects()
	logo := sendBrandFile(manager, "image", "logo.svg", drawing).AssertCreated().JSON[branding.File]()
	font := sendBrandFile(manager, "font", "font.ttf", fontWith("cmap", "fvar")).AssertCreated().JSON[branding.File]()
	if !font.Variable {
		t.Error("the font has every weight")
	}

	manager.PutJSON("/admin/website/branding", look(obj{
		"logo_id": logo.ID, "icon_id": logo.ID, "body_font_id": font.ID, "page_color": "#ffefce", "corners": "square", "credits_slate": false,
	})).AssertFound()
	manager.Get("/admin/website/branding").AssertProp("look.logo.url", logo.URL).AssertProp("look.corners", "square")

	client.Get("/checkout/orders/"+order.Token).AssertOK().
		AssertProp("branding.logo.url", logo.URL).AssertProp("branding.body_font.variable", true).AssertProp("branding.heading_font", nil).
		AssertProp("branding.page_color", "#ffefce").AssertProp("branding.credits_slate", false).
		AssertSee(`<link rel="icon" href="` + logo.URL + `">`).AssertSee("background: #ffefce").AssertDontSee("/slate-icon.svg")

	client.Get(logo.URL).AssertOK().AssertHeader("Content-Type", "image/svg+xml").AssertSee("viewBox")
	if policy := client.Get(logo.URL).Header.Get("Content-Security-Policy"); !strings.Contains(policy, "sandbox") || !strings.Contains(policy, "default-src 'none'") {
		t.Errorf("a script in a logo could run: %q", policy)
	}
	client.Get("/brand-files/other.svg").AssertNotFound()
}

func TestBrandFilesAreWhatTheyClaim(t *testing.T) {
	client := tests.New(t)
	manager := signIn(client, models.RoleManager)

	for name, contents := range map[string]string{"logo.svg": "<html><script>alert(1)</script></html>", "logo.png": "not an image", "logo.jpg": fontWith("cmap")} {
		sendBrandFile(manager, "image", name, contents).AssertInvalid("file")
	}
	sendBrandFile(manager, "font", "font.woff2", drawing).AssertInvalid("file")
	sendBrandFile(manager, "page", "logo.svg", drawing).AssertInvalid("kind")

	logo := sendBrandFile(manager, "image", "logo.svg", drawing).AssertCreated().JSON[branding.File]()
	if single := sendBrandFile(manager, "font", "font.ttf", fontWith("cmap", "glyf")).JSON[branding.File](); single.Variable {
		t.Error("the font has one weight")
	}

	manager.PutJSON("/admin/website/branding", look(obj{"body_font_id": logo.ID})).AssertInvalid("body_font_id")
	manager.PutJSON("/admin/website/branding", look(obj{"page_color": "red;}"})).AssertInvalid("page_color")
	manager.PutJSON("/admin/website/branding", look(obj{"corners": "wavy"})).AssertInvalid("corners")
	signIn(client, models.RoleFulfillment).Get("/admin/website/branding").AssertForbidden()
}

func TestEveryStoreHasItsOwnBranding(t *testing.T) {
	client := tests.New(t)
	second, ctx := secondStore(t, client)
	first := client.Context()

	must(t, branding.Save(first, models.Branding{PageColor: "#111111", Corners: models.CornersRound, CreditsSlate: true}))
	theirs, err := branding.Load(ctx)
	must(t, err)
	if theirs.PageColor != "" || theirs.Corners != models.CornersSoft {
		t.Errorf("the second store has the look of the first: %+v", theirs)
	}

	logo, err := branding.Keep(ctx, models.BrandImage, []byte(drawing))
	must(t, err)
	manager := signIn(client, models.RoleManager)
	manager.PutJSON("/admin/website/branding?store=1", look(obj{"logo_id": logo.ID})).AssertInvalid("logo_id")

	must(t, branding.Save(ctx, models.Branding{LogoID: &logo.ID, Corners: models.CornersSoft}))
	client.Get(sodas+"/checkout/orders/no-such-order").AssertNotFound().AssertProp("branding.logo.id", logo.ID).AssertProp("store.id", second.ID)
	mine, err := branding.Load(first)
	must(t, err)
	if mine.PageColor != "#111111" || mine.Logo != nil {
		t.Errorf("the first store changed too: %+v", mine)
	}
	if store.From(ctx).ID != second.ID {
		t.Fatal("the context is about the wrong store")
	}
}

func TestFilesThatNoLookUsesAreForgotten(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	logo, err := branding.Keep(ctx, models.BrandImage, []byte(drawing))
	must(t, err)
	must(t, branding.Save(ctx, models.Branding{LogoID: &logo.ID, Corners: models.CornersSoft}))

	// The form of someone else may still use a new one...
	must(t, branding.Save(ctx, models.Branding{Corners: models.CornersSoft}))
	client.AssertDatabaseCount("brand_files", 1)

	client.Travel(48 * time.Hour)
	must(t, branding.Save(ctx, models.Branding{LogoID: &logo.ID, Corners: models.CornersSoft}))
	client.AssertDatabaseCount("brand_files", 1)
	must(t, branding.Save(ctx, models.Branding{Corners: models.CornersSoft}))
	client.AssertDatabaseCount("brand_files", 0)
}
