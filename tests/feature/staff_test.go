package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/database/factories"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const strongPassword = "correct horse battery"

// withMail is a store that can send emails.
var withMail = laraveltest.Env(map[string]string{"MAIL_MAILER": "resend", "RESEND_API_KEY": "re_test"})

// lastLink delivers what waits and returns the path of the last link that staff
// were emailed.
func lastLink(t testing.TB, client *laraveltest.Client, sent *mailtest.Fake) string {
	t.Helper()
	deliverEvents(t, client)

	links := sent.Sent[mails.StaffLink]()
	if len(links) == 0 {
		t.Fatal("no link was sent")
	}

	return strings.TrimPrefix(links[len(links)-1].Mailable.URL, "http://localhost:8000")
}

func assertSignsIn(t testing.TB, client *laraveltest.Client, email string) {
	t.Helper()
	browser := client.WithoutRedirects()
	browser.PostJSON("/admin/logout", obj{})
	browser.PostJSON("/login", obj{"email": email, "password": strongPassword}).AssertRedirect("/admin")
	browser.PostJSON("/admin/logout", obj{})
}

func staffByEmail(t testing.TB, client *laraveltest.Client, email string) models.User {
	t.Helper()
	user, err := model.Query[models.User]().WhereEq("email", email).First(client.Context())
	must(t, err)

	return user
}

func TestAnOwnerInvitesSomeone(t *testing.T) {
	client := tests.New(t, withMail)
	sent := mailtest.New(client)
	owner := client.Create(factories.User)
	asOwner := client.ActingAs(&owner).WithoutRedirects()

	form := obj{"name": "Robin", "email": "Robin@example.com", "role": models.RoleFulfillment}
	asOwner.PostJSON("/admin/staff", form).AssertFound()
	asOwner.PostJSON("/admin/staff", form).AssertInvalid("email")
	robin := staffByEmail(t, client, "robin@example.com")
	client.PostJSON("/login", obj{"email": robin.Email, "password": strongPassword}).AssertInvalid("email")

	link := lastLink(t, client, sent)
	sent.AssertSent(func(m mails.StaffLink, e *mail.Email) bool {
		return e.HasTo("robin@example.com") && m.Invited && strings.Contains(e.HTML, owner.Name+" added you")
	})

	client.Get(link).AssertOK().AssertInertia("ChoosePassword").AssertProp("person.invited", true)
	client.PostJSON(link, obj{"password": "short"}).AssertInvalid("password")
	client.WithoutRedirects().PostJSON(link, obj{"password": strongPassword}).AssertRedirect("/admin")
	if robin = staffByEmail(t, client, robin.Email); robin.InvitedAt != nil {
		t.Fatal("still invited")
	}

	// It works once...
	client.Get(link).AssertProp("person", nil)
	client.PostJSON(link, obj{"password": "another good password"}).AssertInvalid("password")
	assertSignsIn(t, client, robin.Email)
	asOwner.PostJSON("/admin/staff/"+text(robin.ID)+"/invitations", obj{}).AssertInvalid("user")

	manager := signIn(client, models.RoleManager)
	manager.PostJSON("/admin/staff/"+text(robin.ID)+"/invitations", obj{}).AssertForbidden()
}

func TestInvitationsRunOutAndAreSentAgain(t *testing.T) {
	client := tests.New(t, withMail)
	sent := mailtest.New(client)
	owner := signIn(client, models.RoleOwner).WithoutRedirects()
	form := obj{"name": "Robin", "email": "robin@example.com", "role": models.RoleManager}
	owner.PostJSON("/admin/staff", form).AssertFound()
	robin := staffByEmail(t, client, "robin@example.com")
	path := "/admin/staff/" + text(robin.ID)
	first := lastLink(t, client, sent)

	owner.PostJSON(path+"/invitations", obj{}).AssertFound()
	second := lastLink(t, client, sent)
	client.Get(first).AssertProp("person", nil)
	client.Get(second).AssertProp("person.email", robin.Email)

	// A new address gets an invitation of its own, and the old one loses its link...
	form["email"] = "robin@example.org"
	owner.PutJSON(path, form).AssertFound()
	third := lastLink(t, client, sent)
	client.Get(second).AssertProp("person", nil)
	client.Get(third).AssertProp("person.email", "robin@example.org")

	client.Travel(8 * 24 * time.Hour)
	client.Get(third).AssertProp("person", nil)

	// Choosing a password for them ends it too.
	owner = signIn(client, models.RoleOwner).WithoutRedirects()
	form["password"] = strongPassword
	owner.PutJSON(path, form).AssertFound()
	assertSignsIn(t, client, "robin@example.org")
}

func TestStaffAreOnlyInvitedWhenSlateCanSendEmail(t *testing.T) {
	client := tests.New(t)
	owner := signIn(client, models.RoleOwner).WithoutRedirects()
	form := obj{"name": "Robin", "email": "robin@example.com", "role": models.RoleManager}
	owner.PostJSON("/admin/staff", form).AssertInvalid("password")
	form["password"] = strongPassword
	owner.PostJSON("/admin/staff", form).AssertFound()
	assertSignsIn(t, client, "robin@example.com")
}

func TestStaffChooseANewPassword(t *testing.T) {
	client := tests.New(t, withMail)
	sent := mailtest.New(client)
	robin := client.Create(factories.User)
	browser := client.WithoutRedirects()

	client.Get("/admin/forgot-password").AssertOK().AssertInertia("ForgotPassword")
	browser.PostJSON("/admin/forgot-password", obj{"email": "nobody@example.com"}).AssertFound()
	deliverEvents(t, client)
	sent.AssertNothingSent()

	browser.PostJSON("/admin/forgot-password", obj{"email": strings.ToUpper(robin.Email)}).AssertFound()
	link := lastLink(t, client, sent)
	client.Get(link).AssertProp("person.invited", false)
	browser.PostJSON(link, obj{"password": strongPassword}).AssertRedirect("/admin")
	assertSignsIn(t, client, robin.Email)

	// A link that comes too late isn't sent at all...
	browser.PostJSON("/admin/forgot-password", obj{"email": robin.Email}).AssertFound()
	client.Travel(2 * time.Hour)
	deliverEvents(t, client)
	sent.AssertSentTimes[mails.StaffLink](1)
}

func TestStaffChangeTheirOwnPassword(t *testing.T) {
	client := tests.New(t)
	client.Get("/admin/account").AssertRedirect("/admin/login")
	robin := client.Create(factories.User, func(u *models.User) { u.Role = models.RoleFulfillment })
	client.ActingAs(&robin).PutJSON("/admin/account/password", obj{"current_password": "wrong", "password": strongPassword}).AssertInvalid("current_password")
	client.ActingAs(&robin).WithoutRedirects().PutJSON("/admin/account/password", obj{"current_password": "password", "password": strongPassword}).AssertFound()
	assertSignsIn(t, client, robin.Email)
}
