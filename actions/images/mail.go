package images

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"path"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// mailMount is where mail apps get images. The smaller sizes are WebP files,
// which Outlook on Windows doesn't show.
const mailMount = "/email-pictures/"

// Two at a time, so that a popular newsletter leaves room for everything else.
var converting = make(chan struct{}, 2)

// ForMail is the address of an image for an email, at least this wide if it can
// be. It is empty for an image that mail apps don't show.
func ForMail(ctx context.Context, image models.ProductMedium, width int) string {
	stored := image.StoredImage
	if stored == nil || len(stored.Widths.V) == 0 {
		address := Address(ctx, image)
		file, _, _ := strings.Cut(address, "?")
		if slices.Contains([]string{".svg", ".avif", ".webp"}, strings.ToLower(path.Ext(file))) {
			return ""
		}

		return address
	}

	made := stored.Widths.V
	at := slices.IndexFunc(made, func(w int) bool { return w >= width })
	if at < 0 {
		at = len(made) - 1
	}

	name := strings.TrimSuffix(strings.TrimPrefix(resizedPath(stored.Path, made[at]), folder), ".webp")

	return store.From(ctx).Absolute(mailMount + name)
}

// MailFile makes the file at an address of ForMail: a JPEG, or a PNG for an
// image that you can partly see through. An animation stands still in it.
func MailFile(ctx context.Context, name string) (contents []byte, kind string, err error) {
	at := strings.LastIndex(name, "-")
	if at < 0 {
		return nil, "", &db.NotFoundError{}
	}

	original := folder + name[:at]
	stored, err := model.Query[models.StoredImage]().WhereIn("path", []string{original + ".jpg", original + ".png", original + ".webp", original + ".gif"}).First(ctx)
	if err != nil {
		return nil, "", err
	}

	file := folder + name + ".webp"
	if !slices.ContainsFunc(stored.Widths.V, func(width int) bool { return resizedPath(stored.Path, width) == file }) {
		return nil, "", &db.NotFoundError{}
	}

	select {
	case converting <- struct{}{}:
		defer func() { <-converting }()
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}

	small, err := read(ctx, file, stored.Disk)
	if err != nil {
		return nil, "", fmt.Errorf("reading an image: %w", err)
	}

	picture, _, err := image.Decode(bytes.NewReader(small))
	if err != nil {
		return nil, "", fmt.Errorf("converting an image: %w", err)
	}

	var made bytes.Buffer
	if p, ok := picture.(interface{ Opaque() bool }); ok && !p.Opaque() {
		err = png.Encode(&made, picture)

		return made.Bytes(), "image/png", err
	}
	err = jpeg.Encode(&made, picture, &jpeg.Options{Quality: photoQuality})

	return made.Bytes(), "image/jpeg", err
}
