package images

import (
	"context"
	"os"
	"path"
	"path/filepath"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/ffmpeg"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Resizing a GIF takes long, so that is left to the background. Until then,
// shoppers get the GIF itself.
func queueAnimation(ctx context.Context, stored models.StoredImage) error {
	if path.Ext(stored.Path) != ".gif" || !ffmpeg.Available() {
		return nil
	}

	_, _, err := model.UpdateOrCreate[models.Conversion](ctx, db.Values{"stored_image_id": stored.ID}, db.Values{
		"status": models.ConversionWaiting, "progress": 0, "problem": "", "attempts": 0, "seen_at": nil,
	})

	return err
}

// retryAnimation queues a GIF that has no other sizes, unless it's queued already.
func retryAnimation(ctx context.Context, stored models.StoredImage) (queued bool, err error) {
	if path.Ext(stored.Path) != ".gif" || len(stored.Widths.V) > 0 || !ffmpeg.Available() {
		return false, nil
	}

	busy, err := model.Query[models.Conversion]().WhereEq("stored_image_id", stored.ID).WhereNe("status", models.ConversionFailed).Exists(ctx)
	if err != nil || busy {
		return false, err
	}

	return true, queueAnimation(ctx, stored)
}

// Animate makes the smaller sizes of a GIF, as animated WebP files.
func Animate(ctx context.Context, stored models.StoredImage, report func(percent int) error) error {
	disk, err := place(ctx, stored.Disk)
	if err != nil {
		return err
	}

	contents, err := disk.GetWithLimit(ctx, stored.Path, Largest)
	if err != nil {
		return err
	}

	work, err := os.MkdirTemp("", "slate-animation-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	original := filepath.Join(work, "original.gif")
	if err := os.WriteFile(original, contents, 0o600); err != nil {
		return err
	}

	info, err := ffmpeg.Probe(ctx, original)
	if err != nil {
		return err
	}

	outputs := []ffmpeg.Output{}
	for _, width := range targets(info.Width) {
		name := path.Base(resizedPath(stored.Path, width))
		outputs = append(outputs, ffmpeg.Output{File: filepath.Join(work, name), Width: width, Height: max(1, info.Height*width/info.Width)})
	}

	if err := ffmpeg.ConvertAnimation(ctx, original, info, outputs, report); err != nil {
		return err
	}

	made := []int{}
	for _, output := range outputs {
		file, err := os.ReadFile(output.File)
		if err != nil {
			return err
		}
		// A simple drawing can be smaller as a GIF...
		if len(file) >= len(contents) {
			continue
		}

		if err := disk.Put(ctx, resizedPath(stored.Path, output.Width), file); err != nil {
			return err
		}
		made = append(made, output.Width)
	}

	return disk.Record(ctx, func(ctx context.Context) error {
		return model.Update(ctx, &stored, db.Values{"width": info.Width, "height": info.Height, "widths": db.NewJSON(made)})
	})
}
