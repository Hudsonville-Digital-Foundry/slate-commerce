// Package roles is where owners put together what their staff may do.
package roles

import (
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const path = "/admin/staff/roles"

type row struct {
	// ID is the name of a built-in role, or the ID of one that someone made.
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Help        string              `json:"help"`
	BuiltIn     bool                `json:"built_in"`
	Permissions []access.Permission `json:"permissions"`
	People      []string            `json:"people"`
}

func Index(r *web.Request) *web.Response {
	roles, err := model.Query[models.Role]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	users, err := model.Query[models.User]().OrderBy("name").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	rows := []row{}
	for _, role := range access.BuiltIns {
		rows = append(rows, row{ID: role.ID, Name: role.Name, Help: role.Help, BuiltIn: true, Permissions: access.BuiltIn(role.ID).List()})
	}
	for _, role := range roles {
		rows = append(rows, row{ID: strconv.FormatInt(role.ID, 10), Name: role.Name, Permissions: access.OfRole(role).List()})
	}

	for i := range rows {
		rows[i].People = []string{}
		for _, user := range users {
			if access.RoleOf(user) == rows[i].ID {
				rows[i].People = append(rows[i].People, user.Name)
			}
		}
	}

	return inertia.Render("Admin/Staff/Roles", inertia.Props{"roles": rows, "groups": access.Groups})
}

type template struct {
	// From is the role to start from, or empty.
	From string `json:"from"`
}

func Create(r *web.Request) *web.Response {
	t, err := r.Query[template]()
	if err != nil {
		return web.Fail(err)
	}

	start := access.Grant()

	switch {
	case access.IsBuiltIn(t.From):
		start = access.BuiltIn(t.From)
	case t.From != "":
		id, _ := strconv.ParseInt(t.From, 10, 64)

		role, err := model.Find[models.Role](r, id)
		if err != nil {
			return web.Fail(err)
		}
		start = access.OfRole(role)
	}

	return inertia.Render("Admin/Staff/Role", inertia.Props{"role": nil, "permissions": onlyMine(r, start.List()), "groups": access.Groups})
}

// onlyMine leaves out what whoever is signed in can't hand out.
func onlyMine(r *web.Request, permissions []access.Permission) []access.Permission {
	return slices.DeleteFunc(permissions, func(p access.Permission) bool { return !access.From(r).Can(p) })
}

func Edit(r *web.Request) *web.Response {
	role, err := model.FromRoute[models.Role](r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Staff/Role", inertia.Props{"role": role, "permissions": access.OfRole(role).List(), "groups": access.Groups})
}

type form struct {
	Name        string              `json:"name"`
	Permissions []access.Permission `json:"permissions"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Permissions, rule.Required.Message("Tick at least one thing that this role may do.")),
	)
}

func Store(r *web.Request) *web.Response { return save(r, models.Role{}) }

func Update(r *web.Request) *web.Response {
	role, refusal := find(r)
	if refusal != nil {
		return refusal
	}

	return save(r, role)
}

// find returns the role in the address, if whoever is signed in may change it.
func find(r *web.Request) (models.Role, *web.Response) {
	role, err := model.FromRoute[models.Role](r)
	if err != nil {
		return role, web.Fail(err)
	}

	if access.RoleOf(*models.CurrentUser(r)) == strconv.FormatInt(role.ID, 10) {
		return role, web.Invalid("role", "This is your own role, so someone else has to change it.")
	}

	if !access.From(r).Covers(access.OfRole(role)) {
		return role, web.Invalid("role", "This role can do more than you can, so you can't change it. Ask an owner.")
	}

	return role, nil
}

func save(r *web.Request, role models.Role) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	granted := access.Grant(f.Permissions...)
	if !access.From(r).Covers(granted) {
		return web.Invalid("permissions", "You can only give a role what you can do yourself.")
	}

	role.Name = strings.TrimSpace(f.Name)
	if slices.ContainsFunc(access.BuiltIns, func(b access.BuiltInRole) bool { return strings.EqualFold(b.Name, role.Name) }) {
		return web.Invalid("name", "Slate has a role with this name already.")
	}

	role.Permissions = db.NewJSON(granted.IDs())

	err = models.Save(r, role.ID, &role)
	if db.IsUniqueViolation(err) {
		return web.Invalid("name", "You have a role with this name already.")
	}

	return respond.Moved(r, err, path, "Role saved.")
}

func Destroy(r *web.Request) *web.Response {
	role, refusal := find(r)
	if refusal != nil {
		return refusal
	}

	used, err := model.Query[models.User]().WhereEq("role_id", role.ID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if used {
		return web.Invalid("role", "Someone still has this role. Give them another one first.")
	}

	return respond.Moved(r, model.Delete(r, &role), path, "Role deleted.")
}
