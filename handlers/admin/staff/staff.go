package staff

import (
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

func Index(r *web.Request) *web.Response {
	users, err := model.Query[models.User]().OrderBy("name").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Staff", inertia.Props{"users": users})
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
		rule.Field(&f.Password, rule.Min(12)),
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

	if user.ID == 0 && f.Password == "" {
		return web.Invalid("password", "Choose a password for this person.")
	}

	if user.ID == models.CurrentUser(r).ID && f.Role != models.RoleOwner {
		return web.Invalid("role", "You can't take away your own access. Ask another owner.")
	}

	user.Name, user.Email, user.Role = f.Name, strings.ToLower(f.Email), f.Role

	if f.Password != "" {
		if user.Password, err = hash.Make(r, f.Password); err != nil {
			return web.Fail(err)
		}
	}

	err = models.Save(r, user.ID, &user)
	if db.IsUniqueViolation(err) {
		return web.Invalid("email", "Someone already uses this email address.")
	}

	return respond.Saved(r, err, "Staff member saved.")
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
