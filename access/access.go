// Package access says what each member of staff may do. Everyone has one role:
// owner, manager or fulfillment, which every installation has, or one that
// someone put together from the permissions in Groups.
package access

import (
	"cmp"
	"context"
	"slices"
	"strconv"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Access is what one person may do.
type Access struct {
	// Role is the name of their role.
	Role string

	granted map[Permission]bool
	// stores are the only ones that they work on, or nil for all.
	stores []int64
}

// Can reports whether someone has every one of the permissions.
func (a *Access) Can(permissions ...Permission) bool {
	return !slices.ContainsFunc(permissions, func(p Permission) bool { return !a.granted[p] })
}

// CanAny reports whether someone has at least one of the permissions.
func (a *Access) CanAny(permissions ...Permission) bool {
	return slices.ContainsFunc(permissions, func(p Permission) bool { return a.granted[p] })
}

// Covers reports whether someone may do everything that another person may, so
// that nobody can use a colleague's account to get further than their own.
func (a *Access) Covers(other *Access) bool { return a.Can(other.List()...) }

// List names the permissions in the order of Groups.
func (a *Access) List() []Permission {
	list := []Permission{}
	for info := range All() {
		if a.granted[info.ID] {
			list = append(list, info.ID)
		}
	}

	return list
}

// IDs is List the way that a role keeps it.
func (a *Access) IDs() []string {
	ids := []string{}
	for _, permission := range a.List() {
		ids = append(ids, string(permission))
	}

	return ids
}

// Grant returns the access that some permissions give, with those that they need.
// It leaves out what this version of Slate doesn't know.
func Grant(permissions ...Permission) *Access {
	a := &Access{granted: map[Permission]bool{}}
	for info := range All() {
		if slices.Contains(permissions, info.ID) {
			a.granted[info.ID] = true
			for _, needed := range info.Needs {
				a.granted[needed] = true
			}
		}
	}

	return a
}

// All goes through every permission.
func All() func(yield func(Info) bool) {
	return func(yield func(Info) bool) {
		for _, group := range Groups {
			for _, info := range group.Permissions {
				if !yield(info) {
					return
				}
			}
		}
	}
}

// BuiltInRole describes a role that every installation has.
type BuiltInRole struct {
	ID   string
	Name string
	Help string
}

var BuiltIns = []BuiltInRole{
	{models.RoleOwner, "Owner", "Does everything."},
	{models.RoleManager, "Manager", "Runs the store, but can't change staff, modules, API keys, or the site."},
	{models.RoleFulfillment, "Fulfillment", "Sends orders, counts stock, and helps people at the counter."},
}

func IsBuiltIn(role string) bool {
	return slices.ContainsFunc(BuiltIns, func(b BuiltInRole) bool { return b.ID == role })
}

// RoleOf returns the ID of a person's role: the name of a built-in one, or the
// number of one that someone made.
//
// Versions of Slate without roles of your own know everyone with one as
// fulfillment staff, and may have made them something else since. That counts.
func RoleOf(user models.User) string {
	if user.RoleID != nil && user.Role == models.RoleFulfillment {
		return strconv.FormatInt(*user.RoleID, 10)
	}

	return user.Role
}

// BuiltIn returns what one of the roles that every installation has may do.
func BuiltIn(role string) *Access {
	rank := []string{models.RoleFulfillment, models.RoleManager, models.RoleOwner}

	a := &Access{granted: map[Permission]bool{}}
	if at := slices.IndexFunc(BuiltIns, func(b BuiltInRole) bool { return b.ID == role }); at >= 0 {
		a.Role = BuiltIns[at].Name
	}

	for info := range All() {
		a.granted[info.ID] = slices.Index(rank, info.least) <= slices.Index(rank, role)
	}

	return a
}

// OfRole returns what a role that someone made may do.
func OfRole(role models.Role) *Access {
	permissions := make([]Permission, len(role.Permissions.V))
	for i, id := range role.Permissions.V {
		permissions[i] = Permission(id)
	}

	a := Grant(permissions...)
	a.Role = role.Name

	return a
}

// Of returns what a member of staff may do right now. Work in the background
// asks again each time, because their role may have changed since.
func Of(ctx context.Context, user models.User) (*Access, error) {
	a, err := ofRole(ctx, user)
	if err == nil && user.StoreIDs != nil && user.Role != models.RoleOwner {
		a.keepTo(user.StoreIDs.V)
	}

	return a, err
}

func ofRole(ctx context.Context, user models.User) (*Access, error) {
	if IsBuiltIn(RoleOf(user)) {
		return BuiltIn(user.Role), nil
	}

	role, err := model.Find[models.Role](ctx, *user.RoleID)
	if err != nil {
		return nil, err
	}

	return OfRole(role), nil
}

type currentKey struct{}

// From returns what the person who is signed in may do. That is nothing when
// nobody is.
func From(ctx context.Context) *Access {
	a, _ := ctx.Value(currentKey{}).(*Access)

	return cmp.Or(a, &Access{})
}

// Load finds out what the person who is signed in may do, once for a request.
type Load struct{}

func (Load) Handle(r *web.Request, next web.Next) *web.Response {
	user := models.CurrentUser(r)
	if user == nil || !r.Is("admin", "admin/*") {
		return next(r)
	}

	a, err := Of(r, *user)
	if err != nil {
		return web.Fail(err)
	}

	return next(r.WithContext(context.WithValue(r.Context(), currentKey{}, a)))
}
