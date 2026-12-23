package storefront

import (
	"net/http"

	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/redirects"
)

type redirectQuery struct {
	Path string `json:"path"`
}

// ShowRedirect says where an old address leads, for storefronts that Slate
// doesn't host.
func ShowRedirect(r *web.Request) *web.Response {
	q, err := r.Query[redirectQuery]()
	if err != nil {
		return web.Fail(err)
	}

	to, found, err := redirects.Find(r, q.Path)
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(http.StatusNotFound)
	}

	return web.JSON(map[string]string{"to": to})
}
