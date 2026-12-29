package policies

import (
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/web"
)

// fromPractice are the only things that a page of the practice store may change.
var fromPractice = []string{"/admin/tour", "/admin/logout"}

// KeepPracticeOut refuses changes that come from a page of the practice store.
// That store lives in the browser and never sends any, so this only matters when
// a mistake there would let one through to the real store.
var KeepPracticeOut = web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
	from, err := url.Parse(r.Header.Get("Referer"))
	practicing := err == nil && strings.HasPrefix(from.Path, "/admin/practice")

	if practicing && r.Method != http.MethodGet && r.Method != http.MethodHead {
		for _, path := range fromPractice {
			if r.URL.Path == path {
				return next(r)
			}
		}

		return web.Abort(http.StatusForbidden)
	}

	return next(r)
})
