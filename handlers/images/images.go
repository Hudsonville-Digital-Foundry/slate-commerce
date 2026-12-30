// Package images serves product images from the store's own address.
package images

import (
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
)

// Show also finds an image that is in a bucket. Sites that were built before
// it moved there, and systems that sync, still ask for it here.
func Show(r *web.Request) *web.Response {
	disk, file, err := images.Holder(r, r.PathValue("file"))
	if err != nil {
		return web.Fail(err)
	}

	// The name of a file belongs to its contents, so it never changes...
	return web.DiskFile(disk, file).WithHeader("Cache-Control", "public, max-age=31536000, immutable")
}

// ShowInMail serves the pictures in emails as a kind of file that every mail app
// shows.
func ShowInMail(r *web.Request) *web.Response {
	contents, kind, err := images.MailFile(r, r.PathValue("file"))
	if err != nil {
		return web.Fail(err)
	}

	return web.Text(string(contents)).
		WithHeader("Content-Type", kind).
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Cache-Control", "public, max-age=31536000, immutable")
}
