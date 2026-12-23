package images

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"log/slog"

	"github.com/deepteams/webp"
	"github.com/kovidgoyal/imaging"
)

const (
	// Largest is the size in bytes of the largest image that Slate keeps.
	Largest = 25 << 20

	// A picture takes four bytes of memory for each pixel. This lets the
	// photos of 48 megapixel phones through...
	mostPixels = 50_000_000
	quality    = 80
)

var widths = []int{200, 400, 800, 1200, 2000}

// One at a time, so that a small server doesn't run out of memory.
var resizing = make(chan struct{}, 1)

type resized struct {
	// width and height are zero when they aren't known.
	width, height int
	files         []resizedFile
}

type resizedFile struct {
	width    int
	contents []byte
}

func (r resized) widths() []int {
	made := make([]int, len(r.files))
	for i, file := range r.files {
		made[i] = file.width
	}

	return made
}

// resize makes the smaller sizes. An image that this can't read, such as an
// AVIF file, is still a good image, so it gets none instead of an error.
func resize(ctx context.Context, contents []byte) resized {
	size, kind, err := image.DecodeConfig(bytes.NewReader(contents))
	if err != nil {
		return resized{}
	}

	if moves(contents, kind) {
		return resized{width: size.Width, height: size.Height}
	}

	if size.Width <= 0 || size.Height <= 0 || size.Width > mostPixels/size.Height {
		return resized{}
	}

	select {
	case resizing <- struct{}{}:
		defer func() { <-resizing }()
	case <-ctx.Done():
		return resized{}
	}

	made, err := makeSizes(contents)
	if err != nil {
		slog.WarnContext(ctx, "an image could not be resized", "error", err)
	}

	return made
}

// moves tells whether an image is an animation, which would stand still in
// other sizes. Every GIF counts as one.
func moves(contents []byte, kind string) bool {
	switch kind {
	case "gif":
		return true
	case "webp":
		return len(contents) > 20 && string(contents[12:16]) == "VP8X" && contents[20]&0x02 != 0
	case "png":
		beforePicture, _, _ := bytes.Cut(contents, []byte("IDAT"))

		return bytes.Contains(beforePicture, []byte("acTL"))
	}

	return false
}

// targets are the widths to make of an image that is this wide.
func targets(width int) []int {
	made := []int{}
	for _, smaller := range widths {
		if smaller < width {
			made = append(made, smaller)
		}
	}
	if width <= widths[len(widths)-1] {
		made = append(made, width)
	}

	return made
}

func makeSizes(contents []byte) (made resized, err error) {
	defer func() {
		if problem := recover(); problem != nil {
			made, err = resized{}, fmt.Errorf("reading the image: %v", problem)
		}
	}()

	// This turns photos upright and converts their colors to the ones of the
	// web. Without the backend, it would hand what it can't read to ImageMagick.
	picture, err := imaging.Decode(bytes.NewReader(contents), imaging.Backends(imaging.GO_IMAGE))
	if err != nil {
		return resized{}, err
	}

	made.width, made.height = picture.Bounds().Dx(), picture.Bounds().Dy()

	targets := targets(made.width)
	made.files = make([]resizedFile, len(targets))

	// Each size is made from the one above it, which is much faster...
	for i := len(targets) - 1; i >= 0; i-- {
		if targets[i] < picture.Bounds().Dx() {
			picture = imaging.Resize(picture, targets[i], 0, imaging.Lanczos)
		}

		var file bytes.Buffer
		if err := webp.Encode(&file, picture, &webp.EncoderOptions{Quality: quality, Method: 4}); err != nil {
			return resized{width: made.width, height: made.height}, err
		}

		made.files[i] = resizedFile{targets[i], file.Bytes()}
	}

	return made, nil
}
