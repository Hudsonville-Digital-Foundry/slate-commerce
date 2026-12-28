// Package filemoves brings the images and videos that are somewhere else to
// where new ones go.
package filemoves

import (
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/videos"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
)

func Store(r *web.Request) *web.Response {
	return respond.Saved(r, videos.StartMove(r), "Slate is moving your images and videos.")
}
