package feature_test

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/alerts"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/branding"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

func pngLogo(t testing.TB, width int) string {
	t.Helper()
	var contents bytes.Buffer
	must(t, png.Encode(&contents, image.NewGray(image.Rect(0, 0, width, 10))))

	return contents.String()
}

func design(changes obj) obj {
	all := obj{"logo_size": "medium", "centered": false, "pictures": true, "footer": "", "texts": obj{}}
	for name, value := range changes {
		all[name] = value
	}

	return all
}

func has(t testing.TB, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("%q is missing", part)
		}
	}
}

func TestAnOrderConfirmationSaysWhatSomeoneBought(t *testing.T) {
	client := tests.New(t)
	sent := mailtest.New(client)
	order, _ := paidOrder(t, client, 5, 2)
	must(t, client.Tick("deliver-events"))

	sent.AssertSentTimes[mails.Order](1)
	sent.AssertSent(func(m mails.Order, e *mail.Email) bool {
		has(t, e.HTML, "Thank you for your order", "Quantity: 2", "Subtotal", "Delivery", "Total", m.Money(order.Total), "Delivery address", order.ShippingAddress.V.Address1, "United States")
		has(t, e.Text, "2 × ", "View your order: http", "Total: "+m.Money(order.Total))
		if strings.Contains(e.HTML, " USD") {
			t.Error("prices have a sign")
		}

		return true
	})
}

func TestEmailsHaveTheLookOfTheStore(t *testing.T) {
	client := tests.New(t)
	sent := mailtest.New(client)
	manager := signIn(client, models.RoleManager).WithoutRedirects()

	svg := sendBrandFile(manager, "image", "logo.svg", drawing).AssertCreated().JSON[branding.File]()
	usual := sendBrandFile(manager, "image", "logo.png", pngLogo(t, 10)).AssertCreated().JSON[branding.File]()
	own := sendBrandFile(manager, "image", "logo.png", pngLogo(t, 20)).AssertCreated().JSON[branding.File]()

	// Gmail doesn't show an SVG, so without a PNG the email has the store's name...
	manager.PutJSON("/admin/website/branding", look(obj{"logo_id": svg.ID, "page_color": "#ffefce", "button_color": "#f25a1c"})).AssertFound()
	manager.Get("/admin/website/emails").AssertOK().AssertProp("logo_missing", true)
	askForCode(t, client, sent, "a@example.com")
	manager.PutJSON("/admin/website/branding", look(obj{"logo_id": svg.ID, "logo_png_id": usual.ID, "page_color": "#ffefce", "button_color": "#f25a1c"})).AssertFound()
	manager.Get("/admin/website/emails").AssertProp("logo_missing", false)
	askForCode(t, client, sent, "b@example.com")
	manager.PutJSON("/admin/website/emails", design(obj{"logo_id": own.ID, "logo_size": "large", "footer": "Open on Saturdays"})).AssertFound()
	askForCode(t, client, sent, "c@example.com")

	emails := sent.Emails()
	if len(emails) != 3 {
		t.Fatalf("%d emails went out", len(emails))
	}
	if strings.Contains(emails[0].HTML, "/brand-files/") {
		t.Error("the first email has a logo that mail apps can't show")
	}
	has(t, emails[0].HTML, "#ffefce")
	has(t, emails[1].HTML, usual.URL, `height="48"`)
	has(t, emails[2].HTML, own.URL, `height="72"`, "Open on Saturdays")
}

func TestStaffSeeAnEmailBeforeTheySaveIt(t *testing.T) {
	client := tests.New(t)
	order, _ := paidOrder(t, client, 5, 1)
	sent := mailtest.New(client)
	manager := signIn(client, models.RoleManager).WithoutRedirects()
	words := obj{"order_confirmed": obj{"heading": "You're the best", "message": "We print <b>every</b> kit.\nGive us a day."}}

	type preview struct {
		Subject string `json:"subject"`
		HTML    string `json:"html"`
	}
	shown := manager.PostJSON("/admin/website/emails/previews", design(obj{"email": "order_confirmed", "texts": words})).AssertOK().JSON[preview]()
	has(t, shown.HTML, "You&#39;re the best", "&lt;b&gt;every&lt;/b&gt; kit.<br>Give us a day.", "Robin Baker")
	has(t, shown.Subject, "is confirmed")
	manager.Get("/admin/website/emails").AssertProp("design.texts.order_confirmed.heading", "")

	for _, email := range []string{"order_sent", "order_refunded"} {
		manager.PostJSON("/admin/website/emails/previews", design(obj{"email": email})).AssertOK()
	}

	manager.PutJSON("/admin/website/emails", design(obj{"texts": words})).AssertFound()
	must(t, client.Tick("deliver-events"))
	sent.AssertSent(func(m mails.Order, e *mail.Email) bool {
		return m.Order.ID == order.ID && strings.Contains(e.Text, "You're the best")
	})
}

func TestStaffSendThemselvesAnEmail(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"MAIL_MAILER": "resend", "RESEND_API_KEY": "re_1"}))
	sent := mailtest.New(client)
	manager := signIn(client, models.RoleManager).WithoutRedirects()

	manager.PostJSON("/admin/website/emails/tests", design(obj{"email": "order_sent"})).AssertFound()
	sent.AssertSent(func(_ mails.Order, e *mail.Email) bool { return strings.HasPrefix(e.Subject, "Test: ") })
}

func TestEmailDesignsAreChecked(t *testing.T) {
	client := tests.New(t)
	manager := signIn(client, models.RoleManager)
	path := "/admin/website/emails"

	svg := sendBrandFile(manager, "image", "logo.svg", drawing).JSON[branding.File]()
	manager.PutJSON(path, design(obj{"logo_id": svg.ID})).AssertInvalid("logo_id")
	manager.PutJSON(path, design(obj{"logo_size": "huge"})).AssertInvalid("logo_size")
	manager.PutJSON(path, design(obj{"texts": obj{"order_sent": obj{"heading": strings.Repeat("a", 151)}}})).AssertInvalid("order_sent_heading")
	manager.PostJSON(path+"/tests", design(nil)).AssertInvalid("test")
	signIn(client, models.RoleFulfillment).Get(path).AssertForbidden()

	_, there := secondStore(t, client)
	theirs, err := branding.Keep(there, models.BrandImage, []byte(pngLogo(t, 30)))
	must(t, err)
	manager.PutJSON(path, design(obj{"logo_id": theirs.ID})).AssertInvalid("logo_id")
}

func TestPicturesInEmailsAreNotWebP(t *testing.T) {
	client := tests.New(t)
	sellWithImage(t, client, photo(t, 900, 600, 0))
	variant, err := model.Query[models.Variant]().With("product.media.stored_image").First(client.Context())
	must(t, err)

	address := images.ForMail(client.Context(), variant.Product.Media[0], 200)
	small := client.Get(strings.TrimPrefix(address, store.From(client.Context()).URL)).AssertOK().AssertHeader("Content-Type", "image/jpeg")
	size, kind, err := image.DecodeConfig(strings.NewReader(small.Body))
	must(t, err)
	if kind != "jpeg" || size.Width != 200 {
		t.Errorf("got a %s of %d wide", kind, size.Width)
	}

	// Someone cut out the background of this one...
	var cutout bytes.Buffer
	must(t, png.Encode(&cutout, image.NewNRGBA(image.Rect(0, 0, 300, 300))))
	stored, err := images.Keep(client.Context(), cutout.Bytes(), "png")
	must(t, err)
	address = images.ForMail(client.Context(), models.ProductMedium{StoredImage: &stored}, 200)
	small = client.Get(strings.TrimPrefix(address, store.From(client.Context()).URL)).AssertOK().AssertHeader("Content-Type", "image/png")
	_, err = png.Decode(strings.NewReader(small.Body))
	must(t, err)

	client.Get("/email-pictures/unknown-200").AssertNotFound()
	client.Get("/email-pictures/unknown").AssertNotFound()
}

func TestAlertsLookLikeTheStoreTheyAreAbout(t *testing.T) {
	client := tests.New(t)
	sent := mailtest.New(client)
	colleague(client, models.RoleOwner, alerts.Orders)
	second, there := secondStore(t, client)
	order, _ := paidOrder(t, client, 5, 1)
	_, err := model.Query[models.Order]().WhereEq("id", order.ID).Update(there, db.Values{"store_id": second.ID})
	must(t, err)
	deliverEvents(t, client)

	sent.AssertSent(func(_ mails.Alert, e *mail.Email) bool {
		return strings.Contains(e.HTML, second.Name) && !strings.Contains(e.HTML, store.First(client.Context()).Name)
	})
}
