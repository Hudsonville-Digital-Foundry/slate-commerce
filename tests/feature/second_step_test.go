package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/secondstep"
	"github.com/hudsonville-digital-foundry/slate-commerce/database/factories"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// These come from RFC 6238, which says what an app shows at these moments.
const appSecret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

var (
	firstMoment, firstCode   = time.Unix(1111111109, 0), "081804"
	secondMoment, secondCode = time.Unix(1111111111, 0), "050471"
	laterMoment, laterCode   = time.Unix(1234567890, 0), "005924"
)

const stepPath = "/admin/account/second-step"

// withApp is someone who set up an authenticator app, and their backup codes.
func withApp(t testing.TB, client *laraveltest.Client) (models.User, []string) {
	t.Helper()
	ctx := client.Context()
	user := client.Create(factories.User)
	must(t, secondstep.StartApp(ctx, user.ID))

	_, err := model.Query[models.SecondStep]().WhereEq("user_id", user.ID).Update(ctx, db.Values{"new_secret": crypt.NewEncrypted(appSecret)})
	must(t, err)

	client.TravelTo(firstMoment)
	codes, err := secondstep.ConfirmApp(ctx, user.ID, firstCode)
	must(t, err)

	return user, codes
}

func TestStaffSetUpAnAuthenticatorApp(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(firstMoment)
	user := client.Create(factories.User)
	browser := client.ActingAs(&user).WithoutRedirects()

	browser.PostJSON(stepPath+"/setup", obj{"way": "app", "current_password": "something else"}).AssertInvalid("current_password")
	browser.PostJSON(stepPath+"/setup", obj{"way": "app", "current_password": "password"}).AssertFound()
	browser.Get("/admin/account").AssertProp("second_step.setup.way", "app").AssertProp("second_step.app", false)

	_, err := model.Query[models.SecondStep]().WhereEq("user_id", user.ID).Update(client.Context(), db.Values{"new_secret": crypt.NewEncrypted(appSecret)})
	must(t, err)

	browser.PutJSON(stepPath, obj{"code": "123456"}).AssertInvalid("code")
	browser.PutJSON(stepPath, obj{"code": firstCode}).AssertFound()
	browser.Get("/admin/account").AssertProp("second_step.app", true).AssertProp("second_step.backup_codes", 10).AssertProp("second_step.setup", nil)

	browser.DeleteJSON(stepPath, obj{"current_password": "something else"}).AssertInvalid("current_password")
	browser.DeleteJSON(stepPath, obj{"current_password": "password"}).AssertFound()
	client.AssertDatabaseCount("second_steps", 0)
	client.AssertDatabaseCount("backup_codes", 0)
}

func TestAPasswordIsNotEnoughWithASecondStep(t *testing.T) {
	client := tests.New(t)
	user, backups := withApp(t, client)
	browser := client.WithoutRedirects()
	password := obj{"email": user.Email, "password": "password"}

	browser.Get("/login/code").AssertRedirect("/admin/login")
	browser.PostJSON("/login/code", obj{"code": secondCode}).AssertRedirect("/admin/login")

	client.TravelTo(secondMoment)
	browser.PostJSON("/login", password).AssertRedirect("/admin/login/code")
	browser.Get("/admin").AssertRedirect("/admin/login")
	browser.Get("/login/code").AssertProp("app", true).AssertProp("phone", "")

	// The code that turned it on was used already...
	browser.PostJSON("/login/code", obj{"code": firstCode}).AssertInvalid("code")
	browser.PostJSON("/login/code", obj{"code": secondCode[:3] + " " + secondCode[3:]}).AssertRedirect("/admin")
	browser.Get("/admin").AssertOK()
	browser.PostJSON("/admin/logout", obj{})

	// A backup code works once, in capitals too...
	client.TravelTo(laterMoment)
	browser.PostJSON("/login", password).AssertRedirect("/admin/login/code")
	browser.PostJSON("/login/code", obj{"code": backups[0]}).AssertRedirect("/admin")
	browser.PostJSON("/admin/logout", obj{})
	browser.PostJSON("/login", password).AssertRedirect("/admin/login/code")
	browser.PostJSON("/login/code", obj{"code": backups[0]}).AssertInvalid("code")

	// Someone who waits too long starts again...
	client.TravelTo(laterMoment.Add(16 * time.Minute))
	browser.PostJSON("/login/code", obj{"code": backups[1]}).AssertRedirect("/admin/login")
}

func TestNobodyKeepsGuessingCodes(t *testing.T) {
	client := tests.New(t)
	user, _ := withApp(t, client)
	browser := client.WithoutRedirects()

	client.TravelTo(laterMoment)
	browser.PostJSON("/login", obj{"email": user.Email, "password": "password"})
	for range 10 {
		browser.PostJSON("/login/code", obj{"code": "123456"}).AssertInvalid("code")
	}

	step, err := secondstep.Of(client.Context(), user.ID)
	must(t, err)
	if err := secondstep.Check(client.Context(), step, laterCode); err == nil {
		t.Fatal("the right code worked after too many wrong ones")
	}
}

func TestANewPasswordStillNeedsTheSecondStep(t *testing.T) {
	client := tests.New(t, withMail)
	sent := mailtest.New(client)
	user, _ := withApp(t, client)
	browser := client.WithoutRedirects()

	client.TravelTo(laterMoment)
	browser.PostJSON("/admin/forgot-password", obj{"email": user.Email})
	browser.PostJSON(lastLink(t, client, sent), obj{"password": strongPassword}).AssertRedirect("/admin/login/code")
	browser.Get("/admin").AssertRedirect("/admin/login")
	browser.PostJSON("/login/code", obj{"code": laterCode}).AssertRedirect("/admin")
}

func TestStaffGetCodesByText(t *testing.T) {
	client := tests.New(t)
	twilio := newTwilio(t, client)
	user := client.Create(factories.User)
	asUser := client.ActingAs(&user).WithoutRedirects()

	asUser.PostJSON(stepPath+"/setup", obj{"way": "text", "current_password": "password", "phone": "12"}).AssertInvalid("phone")
	asUser.PostJSON(stepPath+"/setup", obj{"way": "text", "current_password": "password", "phone": samsPhone}).AssertFound()
	asUser.PutJSON(stepPath, obj{"code": twilio.code(t)}).AssertFound()
	asUser.Get("/admin/account").AssertProp("second_step.phone", samsPhone).AssertProp("second_step.backup_codes", 10)
	asUser.PostJSON("/admin/logout", obj{})

	browser := client.WithoutRedirects()
	password := obj{"email": user.Email, "password": "password"}
	browser.PostJSON("/login", password).AssertRedirect("/admin/login/code")
	browser.PostJSON("/login/code", obj{"code": twilio.code(t)}).AssertRedirect("/admin")
	browser.PostJSON("/admin/logout", obj{})

	// When the text can't go out, the page says so and still takes a backup code...
	twilio.status, twilio.refusal = 400, 21610
	backups, err := secondstep.NewBackupCodes(client.Context(), user.ID)
	must(t, err)
	browser.PostJSON("/login", password).AssertRedirect("/admin/login/code")
	browser.PostJSON("/login/texts", obj{}).AssertInvalid("code")
	browser.PostJSON("/login/code", obj{"code": backups[0]}).AssertRedirect("/admin")
}

func TestSomeoneWhoLostTheirPhoneGetsBackIn(t *testing.T) {
	client := tests.New(t)
	user, _ := withApp(t, client)
	path := "/admin/staff/" + text(user.ID) + "/second-step-resets"

	client.ActingAs(&user).WithoutRedirects().PostJSON(path, obj{}).AssertInvalid("user")
	signIn(client, models.RoleManager).PostJSON(path, obj{}).AssertForbidden()
	client.AssertDatabaseCount("second_steps", 1)

	owner := signIn(client, models.RoleOwner).WithoutRedirects()
	owner.PostJSON(path, obj{}).AssertFound()
	client.AssertDatabaseCount("second_steps", 0)

	other, _ := withApp(t, client)
	client.Command("staff:reset-second-step --email " + other.Email).AssertSuccessful()
	client.AssertDatabaseCount("second_steps", 0)
	client.AssertDatabaseCount("backup_codes", 0)
}

const rulePath = "/admin/staff/second-step"

func TestOnlyAnOwnerWithASecondStepAsksEveryoneForOne(t *testing.T) {
	client := tests.New(t)
	on := obj{"required": true, "current_password": "password"}

	signIn(client, models.RoleManager).PutJSON(rulePath, on).AssertForbidden()
	signInAllowed(t, client, access.ManageStaff).PutJSON(rulePath, on).AssertForbidden()
	signIn(client, models.RoleOwner).PutJSON(rulePath, on).AssertInvalid("current_password")

	user, _ := withApp(t, client)
	owner := client.ActingAs(&user).WithoutRedirects()
	owner.PutJSON(rulePath, obj{"required": true, "current_password": "something else"}).AssertInvalid("current_password")
	owner.Get("/admin/staff").AssertProp("second_step_required", false)

	owner.PutJSON(rulePath, on).AssertFound()
	owner.Get("/admin/staff").AssertProp("second_step_required", true)
	owner.DeleteJSON(stepPath, obj{"current_password": "password"}).AssertInvalid("current_password")
	client.AssertDatabaseCount("second_steps", 1)

	owner.PutJSON(rulePath, obj{"required": false, "current_password": "password"}).AssertFound()
	owner.DeleteJSON(stepPath, obj{"current_password": "password"}).AssertFound()
	client.AssertDatabaseCount("second_steps", 0)
}

func TestStaffWithoutASecondStepSetItUpFirst(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(firstMoment)
	user := client.Create(factories.User)
	browser := client.WithoutRedirects()

	browser.PostJSON("/admin/login", obj{"email": user.Email, "password": "password"}).AssertRedirect("/admin")
	browser.Get("/admin").AssertOK()

	// It counts right away for someone who is signed in already...
	must(t, secondstep.Require(client.Context(), true))
	browser.Get("/admin").AssertRedirect("/admin/second-step")
	browser.Get("/admin/account").AssertRedirect("/admin/second-step")
	browser.PutJSON("/admin/account/password", obj{"current_password": "password", "password": strongPassword}).AssertForbidden()
	browser.PostJSON("/admin/account/backup-codes", obj{"current_password": "password"}).AssertForbidden()

	browser.PostJSON("/admin/logout", obj{}).AssertRedirect("/admin/login")
	browser.PostJSON("/admin/login", obj{"email": user.Email, "password": "password"}).AssertRedirect("/admin")
	browser.Get("/admin").AssertRedirect("/admin/second-step")
	browser.Get("/admin/second-step").AssertProp("second_step.app", false).AssertProp("second_step.required", true)

	browser.PostJSON(stepPath+"/setup", obj{"way": "app", "current_password": "password"}).AssertFound()
	browser.Get("/admin").AssertRedirect("/admin/second-step")

	_, err := model.Query[models.SecondStep]().WhereEq("user_id", user.ID).Update(client.Context(), db.Values{"new_secret": crypt.NewEncrypted(appSecret)})
	must(t, err)
	browser.PutJSON(stepPath, obj{"code": firstCode}).AssertFound()

	if codes := browser.Get("/admin/second-step").AssertProp("second_step.app", true).Flash[[]string]("backup_codes"); len(codes) != 10 {
		t.Fatalf("the page shows %d backup codes", len(codes))
	}
	browser.Get("/admin").AssertOK()

	// Whoever lost their phone sets up a new one...
	client.Command("staff:reset-second-step --email " + user.Email).AssertSuccessful()
	browser.Get("/admin").AssertRedirect("/admin/second-step")
}
