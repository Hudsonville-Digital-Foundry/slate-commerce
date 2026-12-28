package images

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"
	"path"
	"strings"

	"github.com/kovidgoyal/imaging"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const (
	photoWidth   = 1440
	photoQuality = 85
	// Some networks take no larger files than this.
	largestPhoto = 2_000_000
)

// Photo is a JPEG of an image, for social networks. They don't take every kind
// of file.
type Photo struct {
	URL           string
	Contents      []byte
	Width, Height int
}

// PhotoOf makes a JPEG of an image. If its width divided by its height is less
// than narrowest or more than widest, it gets white edges. Zero means any.
func PhotoOf(ctx context.Context, stored models.StoredImage, narrowest, widest float64) (Photo, error) {
	contents, err := read(ctx, stored.Path, stored.Disk)
	if err != nil {
		return Photo{}, fmt.Errorf("reading an image: %w", err)
	}

	select {
	case resizing <- struct{}{}:
		defer func() { <-resizing }()
	case <-ctx.Done():
		return Photo{}, ctx.Err()
	}

	photo, err := makePhoto(contents, narrowest, widest)
	if err != nil {
		return photo, err
	}

	name := fmt.Sprintf("%s-photo-%dx%d.jpg", strings.TrimSuffix(stored.Path, path.Ext(stored.Path)), photo.Width, photo.Height)
	to := CurrentDisk(ctx)
	disk, err := Disk(ctx, to)
	if err != nil {
		return photo, err
	}

	if err := disk.Put(ctx, name, photo.Contents); err != nil {
		return photo, fmt.Errorf("storing a photo: %w", err)
	}

	photo.URL = FileAddress(ctx, to, name)

	return photo, nil
}

// ErrUnreadable means that an image is of a kind that can't be converted.
var ErrUnreadable = errors.New("this kind of image can't be converted")

func makePhoto(contents []byte, narrowest, widest float64) (photo Photo, err error) {
	defer func() {
		if recover() != nil {
			photo, err = Photo{}, ErrUnreadable
		}
	}()

	size, _, err := image.DecodeConfig(bytes.NewReader(contents))
	if err != nil || size.Width <= 0 || size.Height <= 0 || size.Width > mostPixels/size.Height {
		return Photo{}, ErrUnreadable
	}

	picture, err := imaging.Decode(bytes.NewReader(contents), imaging.Backends(imaging.GO_IMAGE))
	if err != nil {
		return Photo{}, ErrUnreadable
	}

	width, height := picture.Bounds().Dx(), picture.Bounds().Dy()
	ratio := float64(width) / float64(height)

	switch {
	case narrowest > 0 && ratio < narrowest:
		width = int(math.Ceil(float64(height) * narrowest))
	case widest > 0 && ratio > widest:
		height = int(math.Ceil(float64(width) / widest))
	}

	scale := min(1, photoWidth/float64(width))
	if scale < 1 {
		picture = imaging.Resize(picture, max(1, int(float64(picture.Bounds().Dx())*scale)), 0, imaging.Lanczos)
		width, height = photoWidth, max(1, int(math.Round(float64(height)*scale)))
	}

	// Rounding may have pushed it just over a limit...
	if narrowest > 0 {
		height = min(height, int(float64(width)/narrowest))
	}
	if widest > 0 {
		height = max(height, int(math.Ceil(float64(width)/widest)))
	}

	// JPEG has no transparency, which would turn black...
	sheet := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(sheet, sheet.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)

	left, top := (width-picture.Bounds().Dx())/2, (height-picture.Bounds().Dy())/2
	at := picture.Bounds().Sub(picture.Bounds().Min).Add(image.Pt(left, top))
	draw.Draw(sheet, at, picture, picture.Bounds().Min, draw.Over)

	for quality := photoQuality; ; quality -= 15 {
		var file bytes.Buffer
		if err := jpeg.Encode(&file, sheet, &jpeg.Options{Quality: quality}); err != nil {
			return Photo{}, err
		}

		if file.Len() <= largestPhoto || quality <= 40 {
			return Photo{Contents: file.Bytes(), Width: width, Height: height}, nil
		}
	}
}
