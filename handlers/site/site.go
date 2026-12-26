// Package site serves the store's static site.
package site

import (
	"net/http"
	"net/url"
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
			if address, elsewhere := shopElsewhere(r); elsewhere {
				return web.Redirect(address).WithHeader("Cache-Control", cacheRedirect)
			}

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

// shopElsewhere finds the address of a shop that Slate doesn't host. A shop at
// the address that was asked for isn't elsewhere, or it would redirect to
// itself forever.
func shopElsewhere(r *web.Request) (string, bool) {
	shop := store.From(r)
	if shop.SiteURL == shop.URL {
		return "", false
	}

	site, err := url.Parse(shop.SiteURL)
	asked := &url.URL{Host: r.Host}

	return shop.SiteURL, err == nil && site.Host != "" && !strings.EqualFold(site.Hostname(), asked.Hostname())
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
