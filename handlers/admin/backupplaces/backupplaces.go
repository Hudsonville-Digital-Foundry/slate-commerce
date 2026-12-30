// Package backupplaces is where owners choose the buckets that get copies of backups.
package backupplaces

import (
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/backups"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type form struct {
	images.Bucket
	SecretKey string `json:"secret_key"`
	Folder    string `json:"folder"`
	Keep      *int   `json:"keep"`
	// Whether copies are encrypted with the recovery key.
	Encrypted bool `json:"encrypted"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(255)),
		rule.Field(&f.Endpoint, rule.Max(255)),
		rule.Field(&f.Region, rule.Max(100)),
		rule.Field(&f.AccessKey, rule.Max(255)),
		rule.Field(&f.SecretKey, rule.Max(255)),
		rule.Field(&f.Folder, rule.Max(200)),
	)
}

func Store(r *web.Request) *web.Response {
	return save(r, models.BackupPlace{})
}

func Update(r *web.Request) *web.Response {
	place, err := model.FromRoute[models.BackupPlace](r, "place")
	if err != nil {
		return web.Fail(err)
	}

	return save(r, place)
}

func save(r *web.Request, place models.BackupPlace) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	bucket := f.Bucket
	bucket.SecretKey = f.SecretKey
	err = backups.SavePlace(r, &place, backups.Place{Bucket: bucket, Folder: f.Folder, Keep: f.Keep, Encrypted: f.Encrypted})

	return respond.Saved(r, err, "Slate tried the bucket and it works. Your next backup goes there too.")
}

// Destroy stops copying to a bucket. What is in it stays.
func Destroy(r *web.Request) *web.Response {
	place, err := model.FromRoute[models.BackupPlace](r, "place")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &place), "Removed. The copies in that bucket are still there.")
}
