// Package site serves the store's static site.
package site

import (
	"net/http"
	"path/filepath"
	"strings"

	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/sites"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Show answers every path that nothing else in Slate answers.
func Show(r *web.Request) *web.Response {
	file, found, err := sites.Find(r, r.URL.Path)
	if err != nil {
		return web.Fail(err)
	}

	if !found {
		if r.URL.Path == "/" {
			return web.View("welcome", map[string]string{"Store": store.From(r).Name})
		}

		return web.Abort(http.StatusNotFound)
	}

	res := web.File(file.Path).WithHeader("Cache-Control", cacheFor(r.URL.Path, file.Path))
	if file.NotFound {
		res.Status = http.StatusNotFound
	}

	return res
}

func cacheFor(urlPath, file string) string {
	switch {
	case filepath.Ext(file) == ".html":
		return "public, max-age=0, must-revalidate"
	case strings.HasPrefix(urlPath, "/_astro/"), strings.HasPrefix(urlPath, "/_next/static/"):
		// These names contain a hash of the file, so they never change...
		return "public, max-age=31536000, immutable"
	}

	return "public, max-age=3600"
}
