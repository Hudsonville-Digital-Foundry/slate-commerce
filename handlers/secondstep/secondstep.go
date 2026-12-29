// Package secondstep is where staff enter a code after their password.
package secondstep

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/secondstep"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/whatsnew"
)

const (
	page = "/admin/login/code"
	// patience is how long someone has for the second step.
	patience   = 15 * time.Minute
	sessionKey = "second_step"
)

// waiting is someone who gave the right password, and isn't signed in yet.
type waiting struct {
	UserID   int64     `json:"user_id"`
	Remember bool      `json:"remember"`
	Until    time.Time `json:"until"`
	// Password changes with their password, which makes them start again.
	Password string `json:"password"`
}

// SignIn signs in someone who proved who they are with a password or an emailed
// link, or returns the page that asks for their code first.
func SignIn(r *web.Request, user *models.User, remember bool) (*web.Response, error) {
	step, err := secondstep.Of(r, user.ID)
	if err != nil {
		return nil, err
	}

	if !step.On() {
		return nil, enter(r, user, remember)
	}

	// A colleague may be signed in where someone opened their link...
	if auth.Check(r) {
		if err := auth.LogoutCurrentDevice(r); err != nil {
			return nil, err
		}
	}

	r.Session().Put(sessionKey, waiting{user.ID, remember, date.Now(r).Add(patience), digest(user.Password)})

	// With an app they have a code already, and a text costs money.
	if step.Secret == nil {
		if err := secondstep.Text(r, step); err != nil {
			problem, ok := errors.AsType[*secondstep.Problem](err)
			if !ok {
				return nil, err
			}

			// A backup code still works...
			return web.Redirect(page).WithError(problem.Field, problem.Message), nil
		}
	}

	return web.Redirect(page), nil
}

func enter(r *web.Request, user *models.User, remember bool) error {
	if err := whatsnew.Welcome(r, user); err != nil {
		return err
	}

	return auth.Login(r, user, remember)
}

// find returns who is signing in, or nil when they have to start again.
func find(r *web.Request) (*models.User, waiting, error) {
	who, ok := r.Session().Value[waiting](sessionKey)
	if !ok || !who.Until.After(date.Now(r)) {
		return nil, who, nil
	}

	user, err := model.Find[models.User](r, who.UserID)
	if db.IsNotFound(err) || err == nil && digest(user.Password) != who.Password {
		return nil, who, nil
	}

	return &user, who, err
}

func Create(r *web.Request) *web.Response {
	user, _, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.RedirectRoute("login")
	}

	step, err := secondstep.Of(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	canText, err := secondstep.CanText(r)
	if err != nil {
		return web.Fail(err)
	}

	phone := ""
	if step.Phone != "" {
		phone = step.Phone[max(0, len(step.Phone)-4):]
	}

	return inertia.Render("SecondStep", inertia.Props{"app": step.Secret != nil, "phone": phone, "can_text": canText})
}

type form struct {
	Code string `json:"code"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Code, rule.Required, rule.Max(40)))
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	user, who, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.RedirectRoute("login")
	}

	step, err := secondstep.Of(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	// Someone may have switched it off for them in the meantime...
	if step.On() {
		if err := secondstep.Check(r, step, f.Code); err != nil {
			return problems.Fail(err)
		}
	}

	r.Session().Forget(sessionKey)
	if err := enter(r, user, who.Remember); err != nil {
		return web.Fail(err)
	}

	return auth.RedirectIntendedRoute("admin.dashboard")
}

// StoreText texts a new code.
func StoreText(r *web.Request) *web.Response {
	user, _, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.RedirectRoute("login")
	}

	step, err := secondstep.Of(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, secondstep.Text(r, step), "We've texted you a code.")
}

func digest(password string) string {
	sum := sha256.Sum256([]byte(password))

	return hex.EncodeToString(sum[:8])
}
