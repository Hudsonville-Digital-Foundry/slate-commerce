package account

import (
	"encoding/base64"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"rsc.io/qr"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/secondstep"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	byApp  = "app"
	byText = "text"
	// settingUp is what the session remembers until the first code is entered.
	settingUp = "second_step_setup"
)

type setup struct {
	Way string `json:"way"`
	// QR is a picture of the secret, and Secret is for typing it over.
	QR     string `json:"qr"`
	Secret string `json:"secret"`
}

type secondStep struct {
	App         bool   `json:"app"`
	Phone       string `json:"phone"`
	BackupCodes int    `json:"backup_codes"`
	CanText     bool   `json:"can_text"`
	Setup       *setup `json:"setup"`
	// Required is whether the shop asks everyone for one.
	Required bool `json:"required"`
}

func describe(r *web.Request, user models.User) (secondStep, error) {
	step, err := secondstep.Of(r, user.ID)
	if err != nil {
		return secondStep{}, err
	}

	left, err := secondstep.BackupCodesLeft(r, user.ID)
	if err != nil {
		return secondStep{}, err
	}

	canText, err := secondstep.CanText(r)
	if err != nil {
		return secondStep{}, err
	}

	required, err := secondstep.Required(r)
	if err != nil {
		return secondStep{}, err
	}

	shown := secondStep{App: step.Secret != nil, Phone: step.Phone, BackupCodes: left, CanText: canText, Required: required}

	switch way, _ := r.Session().Value[string](settingUp); {
	case way == byText:
		shown.Setup = &setup{Way: byText}
	case way == byApp && step.NewSecret != nil:
		code, err := qr.Encode(secondstep.AppURL(store.First(r).Name, user.Email, step.NewSecret.Value), qr.M)
		if err != nil {
			return secondStep{}, err
		}
		code.Scale = 6
		shown.Setup = &setup{Way: byApp, QR: "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG()), Secret: step.NewSecret.Value}
	}

	return shown, nil
}

// CreateSecondStep is the only page for someone who still has to set up the
// second step that everyone needs. It also shows them their backup codes.
func CreateSecondStep(r *web.Request) *web.Response {
	step, err := describe(r, *models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("SetUpSecondStep", inertia.Props{"second_step": step})
}

type setupForm struct {
	CurrentPassword string `json:"current_password"`
	Way             string `json:"way"`
	Phone           string `json:"phone"`
}

func (f *setupForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CurrentPassword, rule.Required, auth.CurrentPassword),
		rule.Field(&f.Way, rule.Required, rule.In(byApp, byText)),
		rule.Field(&f.Phone, rule.Max(30)),
	)
}

// StoreSecondStepSetup shows a QR code, or texts a code to a new phone.
func StoreSecondStepSetup(r *web.Request) *web.Response {
	f, err := r.Validate[setupForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	if f.Way == byApp {
		err = secondstep.StartApp(r, user.ID)
	} else {
		err = secondstep.StartPhone(r, user.ID, f.Phone)
	}
	if err != nil {
		return problems.Fail(err)
	}

	r.Session().Put(settingUp, f.Way)

	return web.Back()
}

func DestroySecondStepSetup(r *web.Request) *web.Response {
	r.Session().Forget(settingUp)

	return web.Back()
}

type codeForm struct {
	Code string `json:"code"`
}

func (f *codeForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Code, rule.Required, rule.Max(20)))
}

// UpdateSecondStep turns on what was set up, with the first code from it.
func UpdateSecondStep(r *web.Request) *web.Response {
	f, err := r.Validate[codeForm]()
	if err != nil {
		return web.Fail(err)
	}

	user := *models.CurrentUser(r)
	confirm := secondstep.ConfirmApp
	switch way, _ := r.Session().Value[string](settingUp); way {
	case byApp:
	case byText:
		confirm = secondstep.ConfirmPhone
	default:
		return web.Invalid("code", "Start again, because this took too long.")
	}

	codes, err := confirm(r, user.ID, f.Code)
	if err != nil {
		return problems.Fail(err)
	}
	r.Session().Forget(settingUp)

	if len(codes) == 0 {
		return respond.Saved(r, nil, "Saved. You can use this to sign in from now on.")
	}

	// Whoever else is signed in as them never gave a code...
	if _, err := model.Query[models.User]().WhereEq("id", user.ID).Update(r, db.Values{"remember_token": nil}); err != nil {
		return web.Fail(err)
	}
	r.Session().DestroyOtherSessions(user.AuthIdentifier())

	inertia.Flash(r, "backup_codes", codes)

	return respond.Saved(r, nil, "It's on, and you're signed out everywhere else. Save your backup codes before you leave this page.")
}

type passwordOnly struct {
	CurrentPassword string `json:"current_password"`
}

func (f *passwordOnly) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.CurrentPassword, rule.Required, auth.CurrentPassword))
}

func DestroySecondStep(r *web.Request) *web.Response {
	if _, err := r.Validate[passwordOnly](); err != nil {
		return web.Fail(err)
	}

	required, err := secondstep.Required(r)
	if err != nil {
		return web.Fail(err)
	}
	if required {
		return web.Invalid("current_password", "Your shop asks everyone for a second step, so you can't turn yours off. You can still switch to another app or phone.")
	}

	return respond.Saved(r, secondstep.TurnOff(r, models.CurrentUser(r).ID), "It's off. Your password is all you need to sign in now.")
}

func StoreBackupCodes(r *web.Request) *web.Response {
	if _, err := r.Validate[passwordOnly](); err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	step, err := secondstep.Of(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	if !step.On() {
		return web.Invalid("current_password", "Turn on the second step first.")
	}

	codes, err := secondstep.NewBackupCodes(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "backup_codes", codes)

	return respond.Saved(r, nil, "These are your new backup codes. The old ones don't work anymore.")
}
