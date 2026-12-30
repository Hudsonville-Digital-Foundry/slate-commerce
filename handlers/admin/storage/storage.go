// Package storage is where owners choose where images and videos are kept.
package storage

import (
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/videos"
	"github.com/hudsonville-digital-foundry/slate-commerce/backups"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
)

func Show(r *web.Request) *web.Response {
	settings, err := images.Load(r)
	if err != nil {
		return web.Fail(err)
	}

	files, err := images.Count(r)
	if err != nil {
		return web.Fail(err)
	}

	move, err := videos.LoadMove(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Storage", inertia.Props{
		"uses_bucket": settings.UsesBucket, "in_env": settings.InEnv, "bucket": settings.Bucket, "has_secret_key": settings.Bucket.SecretKey != "",
		"files": files, "move": move,
	})
}

type form struct {
	UsesBucket bool `json:"uses_bucket"`
	images.Bucket
	SecretKey string `json:"secret_key"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(255)),
		rule.Field(&f.URL, rule.Max(255)),
		rule.Field(&f.Endpoint, rule.Max(255)),
		rule.Field(&f.Region, rule.Max(100)),
		rule.Field(&f.AccessKey, rule.Max(255)),
		rule.Field(&f.SecretKey, rule.Max(255)),
	)
}

func Update(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	bucket := f.Bucket
	bucket.SecretKey = f.SecretKey

	if f.UsesBucket {
		taken, err := backups.Holds(r, bucket)
		if err != nil {
			return web.Fail(err)
		}
		if taken {
			return web.Invalid("name", "Your backups go to this bucket, and anyone can open what's in a bucket for images. Use another one.")
		}
	}

	message := "Saved. New images and videos stay on your server."
	if f.UsesBucket {
		message = "Slate tried the bucket and it works. New images and videos go there."
	}

	return respond.Saved(r, images.Save(r, f.UsesBucket, bucket), message)
}
