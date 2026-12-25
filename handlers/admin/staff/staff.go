package staff

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/staff"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

func Index(r *web.Request) *web.Response {
	users, err := model.Query[models.User]().OrderBy("name").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Staff", inertia.Props{"users": users, "only_logged": marketing.OnlyLogged(r)})
}

type form struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Role     string `json:"role"`
	Password string `json:"password"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Role, rule.Required, rule.In(models.RoleOwner, models.RoleManager, models.RoleFulfillment)),
		rule.Field(&f.Password, rule.Min(12), hash.Password),
	)
}

func Store(r *web.Request) *web.Response { return save(r, models.User{}) }

func Update(r *web.Request) *web.Response {
	user, err := model.FromRoute[models.User](r)
	if err != nil {
		return web.Fail(err)
	}

	return save(r, user)
}

func save(r *web.Request, user models.User) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	if user.ID == 0 && f.Password == "" && marketing.OnlyLogged(r) {
		return web.Invalid("password", "Slate can't send emails yet, so choose a password for this person.")
	}

	if user.ID == models.CurrentUser(r).ID && f.Role != models.RoleOwner {
		return web.Invalid("role", "You can't take away your own access. Ask another owner.")
	}

	email := strings.ToLower(f.Email)
	moved := user.Email != email
	user.Name, user.Email, user.Role = f.Name, email, f.Role

	if f.Password != "" {
		if user.Password, err = hash.Make(r, f.Password); err != nil {
			return web.Fail(err)
		}
		user.InvitedAt = nil
	}

	// Without a password nobody can sign in, so a new account has to be invited...
	invite := f.Password == "" && moved && (user.ID == 0 || user.InvitedAt != nil)

	err = db.Transaction(r, func(ctx context.Context) error {
		if err := models.Save(ctx, user.ID, &user); err != nil {
			return err
		}

		if invite {
			return staff.Invite(ctx, &user, models.CurrentUser(r).Name)
		}

		if moved || f.Password != "" {
			return staff.Forget(ctx, user.ID)
		}

		return nil
	})
	if db.IsUniqueViolation(err) {
		return web.Invalid("email", "Someone already uses this email address.")
	}

	if invite {
		return respond.Saved(r, err, "We're emailing "+user.Name+" an invitation.")
	}

	return respond.Saved(r, err, "Staff member saved.")
}

// StoreInvitation sends someone a new link, for when the last one ran out or got
// lost.
func StoreInvitation(r *web.Request) *web.Response {
	user, err := model.FromRoute[models.User](r)
	if err != nil {
		return web.Fail(err)
	}

	if user.InvitedAt == nil {
		return web.Invalid("user", user.Name+" has a password already.")
	}

	return respond.Saved(r, staff.Invite(r, &user, models.CurrentUser(r).Name), "We're emailing "+user.Name+" a new invitation.")
}

func Destroy(r *web.Request) *web.Response {
	user, err := model.FromRoute[models.User](r)
	if err != nil {
		return web.Fail(err)
	}

	if user.ID == models.CurrentUser(r).ID {
		return web.Invalid("user", "You can't remove yourself.")
	}

	return respond.Saved(r, model.Delete(r, &user), "Staff member removed.")
}
