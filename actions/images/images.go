// Package images keeps the pictures of products, with smaller sizes of each.
// They are on the server, or in an S3-compatible bucket when there is one.
package images

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/pause"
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

// CurrentDisk is the name of the disk that new images and videos go to. A
// paused copy keeps them itself, because the bucket belongs to the real store.
func CurrentDisk(ctx context.Context) string {
	if load(ctx).UsesBucket && !pause.On(ctx) {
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
	if err == nil && stored.Disk == CurrentDisk(ctx) && stored.Cleaned {
		return stored, nil
	}
	if err != nil && !db.IsNotFound(err) {
		return stored, err
	}

	return keep(ctx, name, contents)
}

// keep stores an image that was cleaned.
func keep(ctx context.Context, name string, contents []byte) (models.StoredImage, error) {
	made := resize(ctx, contents)

	stored, err := put(ctx, name, contents, made)
	if errors.Is(err, ErrSwitched) {
		return put(ctx, name, contents, made)
	}

	return stored, err
}

func put(ctx context.Context, name string, contents []byte, made resized) (stored models.StoredImage, err error) {
	to, err := Current(ctx)
	if err != nil {
		return stored, err
	}

	if err := to.Put(ctx, name, contents); err != nil {
		return models.StoredImage{}, fmt.Errorf("storing an image: %w", err)
	}

	for _, file := range made.files {
		if err := to.Put(ctx, resizedPath(name, file.width), file.contents); err != nil {
			return models.StoredImage{}, fmt.Errorf("storing a smaller image: %w", err)
		}
	}

	err = to.Record(ctx, func(ctx context.Context) error {
		stored, _, err = model.UpdateOrCreate[models.StoredImage](ctx, db.Values{"path": name}, db.Values{
			"disk": to.Name, "width": made.width, "height": made.height, "widths": db.NewJSON(made.widths()), "cleaned": true,
		})
		if err != nil {
			return err
		}

		_, err = model.Query[models.ProductMedium]().WhereEq("url", URL(stored)).Update(ctx, db.Values{"stored_image_id": stored.ID})
		if err != nil {
			return err
		}

		return queueAnimation(ctx, stored)
	})

	return stored, err
}

func resizedPath(name string, width int) string {
	return strings.TrimSuffix(name, path.Ext(name)) + "-" + strconv.Itoa(width) + ".webp"
}

// URL is what products name a stored image by.
func URL(stored models.StoredImage) string { return mount + stored.Path }

// Name is what the disks call a file, by any address that Slate gives out for
// it.
func Name(ctx context.Context, address string) (string, bool) {
	name, ok := strings.CutPrefix(store.Relative(ctx, address), mount)
	if !ok && load(ctx).Bucket.Name != "" {
		name, ok = strings.CutPrefix(address, strings.TrimSuffix(FileAddress(ctx, bucket, folder+"x"), folder+"x"))
	}

	return name, ok
}

// Find looks up a stored image by any address that Slate gives out for it.
func Find(ctx context.Context, address string) (*models.StoredImage, error) {
	name, ok := Name(ctx, address)
	if !ok {
		return nil, nil
	}

	stored, err := model.Query[models.StoredImage]().WhereEq("path", name).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &stored, err
}

// FileAddress is where browsers get a file.
func FileAddress(ctx context.Context, disk, name string) string {
	if disk == bucket {
		if there, err := Disk(ctx, bucket); err == nil {
			if address, err := there.URL(ctx, name); err == nil {
				return address
			}
		}
	}

	// The address of a local disk follows the request, and a store has only one...
	return store.From(ctx).Absolute(mount + name)
}

// Address is where browsers get a product's image as it was uploaded. The
// image has to be loaded with its stored image.
func Address(ctx context.Context, image models.ProductMedium) string {
	if image.StoredImage == nil {
		return store.From(ctx).Absolute(image.URL)
	}

	return FileAddress(ctx, image.StoredImage.Disk, image.StoredImage.Path)
}

// Of returns the images of a product without its videos. When it only has
// videos, their covers take the place of images. The product has to be loaded
// with them.
func Of(p models.Product) []models.ProductMedium {
	pictures, covers := []models.ProductMedium{}, []models.ProductMedium{}

	for _, image := range p.Media {
		if image.VideoID == nil {
			pictures = append(pictures, image)
		} else if cover := Cover(image); cover != nil {
			covers = append(covers, *cover)
		}
	}

	if len(pictures) == 0 {
		return covers
	}

	return pictures
}

// PhotosOf returns the photos of a variant's own copy, like images of a product.
// The variant has to be loaded with them.
func PhotosOf(v models.Variant) []models.ProductMedium {
	photos := make([]models.ProductMedium, 0, len(v.Photos))
	for _, photo := range v.Photos {
		if photo.StoredImage != nil {
			photos = append(photos, models.ProductMedium{
				ProductID: v.ProductID, URL: URL(*photo.StoredImage), Alt: photo.Alt, Position: photo.Position,
				StoredImageID: &photo.StoredImageID, StoredImage: photo.StoredImage,
			})
		}
	}

	slices.SortStableFunc(photos, func(a, b models.ProductMedium) int { return cmp.Compare(a.Position, b.Position) })

	return photos
}

// Showing returns the image that shows a variant best: a photo of it, or the one
// of the product's images that staff chose. It is nil when it has neither.
func Showing(p models.Product, v models.Variant) *models.ProductMedium {
	if photos := PhotosOf(v); len(photos) > 0 {
		return &photos[0]
	}

	return p.ImageOf(v)
}

// Cover is the image that stands for a video until it plays: the one that
// staff chose, or else one from the video. It is nil when there is none yet.
func Cover(video models.ProductMedium) *models.ProductMedium {
	stored := video.StoredImage
	if stored == nil && video.Video != nil {
		stored = video.Video.Poster
	}
	if stored == nil {
		return nil
	}

	return &models.ProductMedium{
		ID: video.ID, ProductID: video.ProductID, URL: URL(*stored), Alt: video.Alt, Position: video.Position,
		StoredImageID: &stored.ID, StoredImage: stored,
	}
}

// Source is one size of an image.
type Source struct {
	URL   string `json:"url"`
	Width int    `json:"width"`
}

// Sources are the sizes that browsers can choose from, smallest first. An
// image on another website, or one that can't be resized, has none.
func Sources(ctx context.Context, image models.ProductMedium) []Source {
	sources := []Source{}

	if stored := image.StoredImage; stored != nil {
		for _, width := range stored.Widths.V {
			sources = append(sources, Source{FileAddress(ctx, stored.Disk, resizedPath(stored.Path, width)), width})
		}
	}

	return sources
}

// AtLeast is the address of the smallest size that is this wide, or of the
// largest one when none is.
func AtLeast(ctx context.Context, image models.ProductMedium, width int) string {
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
func Thumbnail(ctx context.Context, image models.ProductMedium) string {
	return AtLeast(ctx, image, 200)
}

// Holder is the disk that has a file whose address starts with the store's own.
func Holder(ctx context.Context, name string) (disk *storage.Disk, file string, err error) {
	file = folder + name

	if load(ctx).Bucket.Name != "" {
		there, err := storage.Use(server).Exists(ctx, file)
		if err != nil {
			return nil, "", err
		}
		if !there {
			disk, err := Disk(ctx, bucket)

			return disk, file, err
		}
	}

	return storage.Use(server), file, nil
}

func read(ctx context.Context, file string, disks ...string) ([]byte, error) {
	var problem error

	for _, name := range disks {
		disk, err := Disk(ctx, name)
		if err == nil {
			var contents []byte
			if contents, err = disk.GetWithLimit(ctx, file, Largest); err == nil {
				return contents, nil
			}
		}
		problem = errors.Join(problem, err)
	}

	return nil, problem
}

func sameContents(a, b []byte) bool { return bytes.Equal(bytes.TrimSpace(a), b) }
