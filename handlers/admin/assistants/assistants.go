// Package assistants is where staff connect their AI assistants.
package assistants

import (
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/assistants"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/mcp"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type connection struct {
	models.AssistantConnection
	Person string `json:"person"`
	Mine   bool   `json:"mine"`
}

// Index lists someone's assistants. Whoever manages staff sees everyone's.
func Index(r *web.Request) *web.Response {
	user, whose := models.CurrentUser(r), int64(0)
	if !access.From(r).Can(access.ManageStaff) {
		whose = user.ID
	}

	found, err := assistants.Active(r, whose)
	if err != nil {
		return web.Fail(err)
	}

	connections := make([]connection, len(found))
	for i, c := range found {
		connections[i] = connection{AssistantConnection: c, Person: c.User.Name, Mine: c.UserID == user.ID}
	}

	return inertia.Render("Admin/Assistants", inertia.Props{"connections": connections, "address": mcp.Resource(r)})
}

type tokenForm struct {
	Name      string `json:"name"`
	CanChange bool   `json:"can_change"`
}

func (f *tokenForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(60)))
}

// Store makes a token for an app that can't sign in by itself.
func Store(r *web.Request) *web.Response {
	f, err := r.Validate[tokenForm]()
	if err != nil {
		return web.Fail(err)
	}

	token, err := assistants.Personal(r, models.CurrentUser(r).ID, f.Name, mcp.Resource(r), f.CanChange)
	if err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "secret", token)

	return respond.Saved(r, nil, "Token created. Copy it now, because it won't be shown again.")
}

// Destroy disconnects an assistant.
func Destroy(r *web.Request) *web.Response {
	c, err := model.FromRoute[models.AssistantConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}
	if c.UserID != models.CurrentUser(r).ID && !access.From(r).Can(access.ManageStaff) {
		return web.Abort(http.StatusNotFound)
	}

	return respond.Saved(r, model.Delete(r, &c), c.Name+" is disconnected.")
}
