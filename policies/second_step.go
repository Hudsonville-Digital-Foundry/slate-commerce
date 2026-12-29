package policies

import (
	"net/http"
	"strings"

	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/secondstep"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const setUpSecondStep = "/admin/second-step"

// withoutSecondStep is all that someone can reach while they still have to set
// theirs up.
var withoutSecondStep = []string{setUpSecondStep, "/admin/account/second-step", "/admin/account/second-step/setup", "/admin/logout"}

// SecondStep sends staff without a second step to the page where they set it up,
// when the shop asks everyone for one. It also counts for whoever was signed in
// already, and for someone whose second step was turned off since.
var SecondStep = web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
	path := strings.TrimRight(r.URL.Path, "/")
	for _, open := range withoutSecondStep {
		if path == open {
			return next(r)
		}
	}

	missing, err := secondstep.Missing(r, models.CurrentUser(r).ID)
	if err != nil {
		return web.Fail(err)
	}
	if !missing {
		return next(r)
	}

	if r.ExpectsJSON() {
		return web.Abortf(http.StatusForbidden, "Set up your second step first.")
	}

	return web.Redirect(setUpSecondStep)
})
