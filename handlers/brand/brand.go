// Package brand serves the logos and fonts of the pages that Slate hosts.
package brand

import (
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/branding"
)

func Show(r *web.Request) *web.Response {
	file, kind, err := branding.Find(r, r.PathValue("file"))
	if err != nil {
		return web.Fail(err)
	}

	// An SVG can have scripts in it. They never run in a page that shows it as an
	// image, and this stops them for someone who opens the file itself...
	return web.Text(string(file.Contents)).
		WithHeader("Content-Type", kind).
		WithHeader("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; sandbox").
		// Mail apps ask for a font from an address of their own...
		WithHeader("Access-Control-Allow-Origin", "*").
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Cache-Control", "public, max-age=31536000, immutable")
}
