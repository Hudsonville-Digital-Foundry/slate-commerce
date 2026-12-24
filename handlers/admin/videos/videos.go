// Package videos takes the videos of products, and says how far they are.
package videos

import (
	"errors"
	"log/slog"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/videos"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type form struct {
	Video *web.Upload `json:"video"`
	Link  string      `json:"link"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Video, rule.Max(videos.Largest/1024)),
		rule.Field(&f.Link, rule.Max(500)),
	)
}

// Store takes a file, or a link to YouTube or Vimeo, and answers with what to
// save among the images of a product. A file is converted after this.
func Store(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	field, video := "link", (*models.Video)(nil)

	switch {
	case f.Video != nil:
		field = "video"
		video, err = videos.Keep(r, f.Video.Path(), f.Video.Extension())
	case videos.IsLink(f.Link):
		video, err = videos.Find(r, f.Link)
	default:
		return web.Invalid("link", "Enter the address of a video on YouTube or Vimeo.")
	}

	if refused, ok := errors.AsType[*videos.Problem](err); ok {
		return web.Invalid(field, refused.Message)
	}
	if err != nil {
		slog.ErrorContext(r, "a video could not be stored", "error", err)

		return web.Invalid(field, "Slate couldn't store the video. The log says why.")
	}

	described, err := describe(r, video)
	if err != nil {
		return web.Fail(err)
	}

	return web.Created(described)
}

func Show(r *web.Request) *web.Response {
	video, err := model.FromRoute[models.Video](r)
	if err != nil {
		return web.Fail(err)
	}

	described, err := describe(r, &video)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(described)
}

// StoreConversion tries again after a conversion failed.
func StoreConversion(r *web.Request) *web.Response {
	video, err := model.FromRoute[models.Video](r)
	if err != nil {
		return web.Fail(err)
	}

	if err := videos.Retry(r, video); err != nil {
		return web.Fail(err)
	}

	described, err := describe(r, &video)
	if err != nil {
		return web.Fail(err)
	}

	return web.Created(described)
}

func describe(r *web.Request, video *models.Video) (catalog.Medium, error) {
	if err := model.Load(r, video, "poster", "conversion"); err != nil {
		return catalog.Medium{}, err
	}

	return catalog.DescribeVideo(r, *video), nil
}
