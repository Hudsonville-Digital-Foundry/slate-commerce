package images

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/str"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Check finds out whether browsers can see what Slate puts in the bucket. It
// has nothing to check when images are on the server.
func Check(ctx context.Context) error {
	if current(ctx) != bucket {
		return nil
	}

	disk, name, contents := storage.Use(bucket), folder+"check-"+strings.ToLower(str.Random(20))+".txt", []byte("Slate can use this bucket.")

	if err := disk.Put(ctx, name, contents); err != nil {
		return fmt.Errorf("Slate can't write to the bucket: %w", err)
	}

	address := fileAddress(ctx, bucket, name)
	res, seen := httpclient.Timeout(30*time.Second).Get(ctx, address)

	if err := disk.Delete(ctx, name); err != nil {
		return fmt.Errorf("Slate can't delete from the bucket: %w", err)
	}

	switch {
	case seen != nil:
		return fmt.Errorf("Slate can write to the bucket, but can't reach its public address. Check AWS_URL: %w", seen)
	case res.Failed():
		return fmt.Errorf("Slate can write to the bucket, but %s answered with status %d. Check AWS_URL, and that anyone may read the bucket's files", address, res.Status)
	case !sameContents(res.Body, contents):
		return fmt.Errorf("Slate can write to the bucket, but %s answered with something else. Check AWS_URL", address)
	}

	return nil
}

// Process makes the smaller sizes of images that don't have them, and moves
// images to the bucket. The files that were on the server stay there, but
// lose what the camera wrote in them too. After each image it reports how
// many were done so far, and why this one wasn't.
func Process(ctx context.Context, report func(done int, address string, failure error) error) (int, error) {
	done, seen := 0, map[string]bool{}

	for image, err := range model.Query[models.ProductImage]().LazyByID(ctx, 100) {
		if err != nil {
			return done, err
		}

		name, own := strings.CutPrefix(image.URL, mount)
		if !own || !strings.HasPrefix(name, folder) || seen[name] {
			continue
		}
		seen[name] = true

		changed, failure := process(ctx, name)
		if ctx.Err() != nil {
			return done, ctx.Err()
		}
		if !changed && failure == nil {
			continue
		}
		if failure == nil {
			done++
		}

		if err := report(done, image.URL, failure); err != nil {
			return done, err
		}
	}

	return done, nil
}

func process(ctx context.Context, name string) (changed bool, err error) {
	stored, err := model.Query[models.StoredImage]().WhereEq("path", name).First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return false, err
	}
	if err == nil && stored.Disk == current(ctx) && stored.Cleaned {
		return false, nil
	}

	contents, err := read(ctx, name, server, bucket)
	if err != nil {
		return false, errors.Join(errors.New("the file can't be read"), err)
	}

	if contents, err = clean(contents); err != nil {
		return false, err
	}

	if _, err := keep(ctx, name, contents); err != nil {
		return false, err
	}

	return true, cleanLeftover(ctx, name, contents)
}

// cleanLeftover replaces the file that stays on the server when an image moves
// to the bucket, because its address still works.
func cleanLeftover(ctx context.Context, name string, cleaned []byte) error {
	if current(ctx) == server {
		return nil
	}

	there, err := storage.Use(server).Exists(ctx, name)
	if err != nil || !there {
		return err
	}

	return storage.Use(server).Put(ctx, name, cleaned)
}
