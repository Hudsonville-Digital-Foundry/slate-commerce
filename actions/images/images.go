// Package images keeps the pictures of products, with smaller sizes of each.
// They are on the server, or in an S3-compatible bucket when there is one.
package images

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	server = "public"
	bucket = "s3"

	folder = "products/"
	// Products name their image by this address wherever the file is, so that
	// it can move to a bucket, or to another one, without changing products.
	mount = "/storage/"
)

func configured(ctx context.Context, disk string) bool {
	_, ok := config.From(ctx).Filesystems.Disks[disk]

	return ok
}

// current is the name of the disk that new images go to.
func current(ctx context.Context) string {
	if configured(ctx, bucket) {
		return bucket
	}

	return server
}

// Keep stores an image and its smaller sizes, without what the camera wrote in
// it. An image that is already there isn't stored twice.
func Keep(ctx context.Context, contents []byte, extension string) (models.StoredImage, error) {
	if extension == "jpeg" {
		extension = "jpg"
	}

	contents, err := clean(contents)
	if err != nil {
		return models.StoredImage{}, err
	}

	name := fmt.Sprintf("%s%x.%s", folder, sha256.Sum256(contents), extension)

	stored, err := model.Query[models.StoredImage]().WhereEq("path", name).First(ctx)
	if err == nil && stored.Disk == current(ctx) && stored.Cleaned {
		return stored, nil
	}
	if err != nil && !db.IsNotFound(err) {
		return stored, err
	}

	return keep(ctx, name, contents)
}

// keep stores an image that was cleaned.
func keep(ctx context.Context, name string, contents []byte) (models.StoredImage, error) {
	disk := current(ctx)
	made := resize(ctx, contents)

	if err := storage.Use(disk).Put(ctx, name, contents); err != nil {
		return models.StoredImage{}, fmt.Errorf("storing an image: %w", err)
	}

	for _, file := range made.files {
		if err := storage.Use(disk).Put(ctx, resizedPath(name, file.width), file.contents); err != nil {
			return models.StoredImage{}, fmt.Errorf("storing a smaller image: %w", err)
		}
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.StoredImage, error) {
		stored, _, err := model.UpdateOrCreate[models.StoredImage](ctx, db.Values{"path": name}, db.Values{
			"disk": disk, "width": made.width, "height": made.height, "widths": db.NewJSON(made.widths()), "cleaned": true,
		})
		if err != nil {
			return stored, err
		}

		_, err = model.Query[models.ProductImage]().WhereEq("url", URL(stored)).Update(ctx, db.Values{"stored_image_id": stored.ID})

		return stored, err
	})
}

func resizedPath(name string, width int) string {
	return strings.TrimSuffix(name, path.Ext(name)) + "-" + strconv.Itoa(width) + ".webp"
}

// URL is what products name a stored image by.
func URL(stored models.StoredImage) string { return mount + stored.Path }

// Find looks up a stored image by any address that Slate gives out for it.
func Find(ctx context.Context, address string) (*models.StoredImage, error) {
	name, ok := strings.CutPrefix(store.From(ctx).Relative(address), mount)
	if !ok && configured(ctx, bucket) {
		name, ok = strings.CutPrefix(address, strings.TrimSuffix(fileAddress(ctx, bucket, folder+"x"), folder+"x"))
	}
	if !ok {
		return nil, nil
	}

	stored, err := model.Query[models.StoredImage]().WhereEq("path", name).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &stored, err
}

// fileAddress is where browsers get a file.
func fileAddress(ctx context.Context, disk, name string) string {
	// The address of a local disk follows the request, and a store has only one...
	if _, local := config.From(ctx).Filesystems.Disks[disk].(config.LocalDisk); !local && configured(ctx, disk) {
		if address, err := storage.Use(disk).URL(ctx, name); err == nil {
			return address
		}
	}

	return store.From(ctx).Absolute(mount + name)
}

// Address is where browsers get a product's image as it was uploaded. The
// image has to be loaded with its stored image.
func Address(ctx context.Context, image models.ProductImage) string {
	if image.StoredImage == nil {
		return store.From(ctx).Absolute(image.URL)
	}

	return fileAddress(ctx, image.StoredImage.Disk, image.StoredImage.Path)
}

// Source is one size of an image.
type Source struct {
	URL   string `json:"url"`
	Width int    `json:"width"`
}

// Sources are the sizes that browsers can choose from, smallest first. An
// image on another website, or one that can't be resized, has none.
func Sources(ctx context.Context, image models.ProductImage) []Source {
	sources := []Source{}

	if stored := image.StoredImage; stored != nil {
		for _, width := range stored.Widths.V {
			sources = append(sources, Source{fileAddress(ctx, stored.Disk, resizedPath(stored.Path, width)), width})
		}
	}

	return sources
}

// AtLeast is the address of the smallest size that is this wide, or of the
// largest one when none is.
func AtLeast(ctx context.Context, image models.ProductImage, width int) string {
	sources := Sources(ctx, image)
	if len(sources) == 0 {
		return Address(ctx, image)
	}

	at := slices.IndexFunc(sources, func(s Source) bool { return s.Width >= width })
	if at < 0 {
		at = len(sources) - 1
	}

	return sources[at].URL
}

// Thumbnail is an address for the small pictures in lists.
func Thumbnail(ctx context.Context, image models.ProductImage) string {
	return AtLeast(ctx, image, 200)
}

// Holder is the disk that has a file whose address starts with the store's own.
func Holder(ctx context.Context, name string) (disk *storage.Disk, file string, err error) {
	file = folder + name

	if current(ctx) == bucket {
		there, err := storage.Use(server).Exists(ctx, file)
		if err != nil {
			return nil, "", err
		}
		if !there {
			return storage.Use(bucket), file, nil
		}
	}

	return storage.Use(server), file, nil
}

func read(ctx context.Context, name string, disks ...string) ([]byte, error) {
	var problem error

	for _, disk := range disks {
		if !configured(ctx, disk) {
			continue
		}

		contents, err := storage.Use(disk).GetWithLimit(ctx, name, Largest)
		if err == nil {
			return contents, nil
		}
		problem = err
	}

	return nil, problem
}

func sameContents(a, b []byte) bool { return bytes.Equal(bytes.TrimSpace(a), b) }
