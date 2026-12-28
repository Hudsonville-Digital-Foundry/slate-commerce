package images

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/str"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/pause"
)

// Check finds out whether browsers can see what Slate puts in the bucket. It
// has nothing to check when images are on the server.
func Check(ctx context.Context) error {
	if !load(ctx).UsesBucket {
		return nil
	}

	disk, err := Disk(ctx, bucket)
	if err != nil {
		return err
	}

	return check(ctx, disk)
}

func check(ctx context.Context, disk *storage.Disk) error {
	if pause.On(ctx) {
		return pause.Err
	}

	name, contents := folder+"check-"+strings.ToLower(str.Random(20))+".txt", []byte("Slate can use this bucket.")

	if err := disk.Put(ctx, name, contents); err != nil {
		return fmt.Errorf("Slate can't write to the bucket. Check its name, its address, and the two keys. The answer was: %w", err)
	}

	address, err := disk.URL(ctx, name)
	if err != nil {
		return err
	}
	res, seen := httpclient.Timeout(30*time.Second).Get(ctx, address)

	if err := disk.Delete(ctx, name); err != nil {
		return fmt.Errorf("Slate can't delete from the bucket: %w", err)
	}

	switch {
	case seen != nil:
		return fmt.Errorf("Slate can write to the bucket, but can't reach its public address. Check the public address: %w", seen)
	case res.Failed():
		return fmt.Errorf("Slate can write to the bucket, but %s answered with status %d. Check the public address, and that anyone may read the bucket's files", address, res.Status)
	case !sameContents(res.Body, contents):
		return fmt.Errorf("Slate can write to the bucket, but %s answered with something else. Check the public address", address)
	}

	return nil
}

// Process makes the smaller sizes of images that don't have them, and moves
// images to the bucket. The files that were on the server stay there, but
// lose what the camera wrote in them too. After each image it reports how
// many were done so far, and why this one wasn't.
func Process(ctx context.Context, report func(done int, address string, failure error) error) (int, error) {
	done := 0

	for name, err := range names(ctx) {
		if err != nil {
			return done, err
		}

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

		if err := report(done, mount+name, failure); err != nil {
			return done, err
		}
	}

	return done, nil
}

// names lists each image of a product once, and then the ones that aren't a
// product's own, such as the covers of videos.
func names(ctx context.Context) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		seen := map[string]bool{}

		for image, err := range model.Query[models.ProductMedium]().WhereNull("video_id").LazyByID(ctx, 100) {
			name, own := strings.CutPrefix(image.URL, mount)
			if err == nil && (!own || !strings.HasPrefix(name, folder) || seen[name]) {
				continue
			}
			seen[name] = true

			if !yield(name, err) || err != nil {
				return
			}
		}

		for stored, err := range model.Query[models.StoredImage]().LazyByID(ctx, 100) {
			if err == nil && seen[stored.Path] {
				continue
			}

			if !yield(stored.Path, err) || err != nil {
				return
			}
		}
	}
}

func process(ctx context.Context, name string) (changed bool, err error) {
	stored, err := model.Query[models.StoredImage]().WhereEq("path", name).First(ctx)
	if err != nil && !db.IsNotFound(err) {
		return false, err
	}
	if err == nil && stored.Disk == CurrentDisk(ctx) && stored.Cleaned {
		return retryAnimation(ctx, stored)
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
	if CurrentDisk(ctx) == server {
		return nil
	}

	there, err := storage.Use(server).Exists(ctx, name)
	if err != nil || !there {
		return err
	}

	return storage.Use(server).Put(ctx, name, cleaned)
}
