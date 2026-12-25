// Package site serves the store's static site.
package site

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/redirects"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/sites"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Browsers would otherwise remember a redirect for good, also after it is
// corrected.
const cacheRedirect = "public, max-age=3600"

// Show answers every path that nothing else in Slate answers.
func Show(r *web.Request) *web.Response {
	if server := store.From(r).SiteServer; server != nil {
		return passOn(r, server)
	}

	file, found, err := sites.Find(r, r.URL.Path)
	if err != nil {
		return web.Fail(err)
	}

	if !found || file.NotFound {
		to, moved, err := redirects.Find(r, r.URL.RequestURI())
		if err != nil {
			return web.Fail(err)
		}

		if moved {
			return web.Redirect(to).WithStatus(http.StatusMovedPermanently).WithHeader("Cache-Control", cacheRedirect)
		}
	}

	if !found {
		if r.URL.Path == "/" {
			return web.View("welcome", map[string]string{"Store": store.From(r).Name})
		}

		return web.Abort(http.StatusNotFound)
	}

	if file.NotFound {
		// web.File always answers with 200...
		page, err := os.ReadFile(file.Path)
		if err != nil {
			return web.Fail(err)
		}

		return web.HTML(string(page)).WithStatus(http.StatusNotFound)
	}

	return web.File(file.Path).WithHeader("Cache-Control", cacheFor(r.URL.Path, file.Path))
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
