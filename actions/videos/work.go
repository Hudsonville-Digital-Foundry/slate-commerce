package videos

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/ffmpeg"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
)

const (
	maxAttempts = 3
	retryAfter  = time.Minute
	heartbeat   = 10 * time.Second
	// A server that is silent for this long has stopped...
	abandonedAfter = 2 * time.Minute
)

// Queue converts a video in the background, or gets the cover of a linked one.
func Queue(ctx context.Context, video models.Video) error {
	_, _, err := model.UpdateOrCreate[models.Conversion](ctx, db.Values{"video_id": video.ID}, db.Values{
		"status": models.ConversionWaiting, "progress": 0, "problem": "", "attempts": 0, "seen_at": nil,
	})

	return err
}

// Retry converts a video again after it failed.
func Retry(ctx context.Context, video models.Video) error {
	_, err := model.Query[models.Conversion]().WhereEq("video_id", video.ID).WhereEq("status", models.ConversionFailed).
		Update(ctx, db.Values{"status": models.ConversionWaiting, "progress": 0, "problem": "", "attempts": 0, "seen_at": nil})

	return err
}

// Work does the conversion that has waited longest. A server does one at a
// time, so that they don't slow down the store.
func Work(ctx context.Context) error {
	now := date.Now(ctx)

	query := model.Query[models.Conversion]().With("video", "stored_image").
		WhereRaw("(status = ? and (seen_at is null or seen_at < ?) or status = ? and seen_at < ?)",
			models.ConversionWaiting, now.Add(-retryAfter), models.ConversionRunning, now.Add(-abandonedAfter))
	if !ffmpeg.Available() {
		query = query.WhereRaw("exists (select 1 from videos v where v.id = video_id and v.provider <> '')")
	}

	conversion, err := query.OrderBy("id").First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	// Another server may have taken it in the meantime...
	taken, err := model.Query[models.Conversion]().WhereEq("id", conversion.ID).WhereEq("attempts", conversion.Attempts).
		Update(ctx, db.Values{"status": models.ConversionRunning, "attempts": conversion.Attempts + 1, "seen_at": now, "progress": 0})
	if err != nil || taken == 0 {
		return err
	}
	conversion.Attempts++

	return finish(ctx, conversion, perform(ctx, conversion))
}

// Backlog counts the conversions for the system monitor. A failed one needs a
// person when a product has the video.
func Backlog(ctx context.Context) (monitor.Counts, error) {
	counts, err := db.SelectOne[monitor.Counts](ctx, `
		select count(*) filter (where status = ?) as waiting, count(*) filter (where status = ?) as running,
			count(*) filter (where status = ? and exists (select 1 from product_images p where p.video_id = c.video_id)) as failed,
			min(updated_at) filter (where status = ?) as oldest
		from conversions c`,
		models.ConversionWaiting, models.ConversionRunning, models.ConversionFailed, models.ConversionWaiting)

	// They take turns, so waiting behind a long video isn't a delay...
	if counts.Running > 0 {
		counts.Oldest = nil
	}

	return counts, err
}

func perform(ctx context.Context, c models.Conversion) error {
	// It only gets this far if the server went down each time...
	if c.Attempts > maxAttempts {
		return &Problem{"The server stopped several times during this. It may not have enough memory."}
	}

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go keepAlive(ctx, c.ID)

	last := 0
	report := func(percent int) error {
		if percent < last+5 {
			return nil
		}
		last = percent

		_, err := model.Query[models.Conversion]().WhereEq("id", c.ID).Update(ctx, db.Values{"progress": percent, "seen_at": date.Now(ctx)})

		return err
	}

	switch {
	case c.StoredImage != nil:
		return images.Animate(ctx, *c.StoredImage, report)
	case c.Video.Provider != "":
		return copyCover(ctx, c.Video)
	default:
		return convert(ctx, c.Video, report)
	}
}

func keepAlive(ctx context.Context, id int64) {
	beat := time.NewTicker(heartbeat)
	defer beat.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-beat.C:
			_, err := model.Query[models.Conversion]().WhereEq("id", id).Update(ctx, db.Values{"seen_at": date.Now(ctx)})
			if err != nil && ctx.Err() == nil {
				slog.WarnContext(ctx, "a conversion could not say that it's still running", "error", err)
			}
		}
	}
}

func finish(ctx context.Context, c models.Conversion, failure error) error {
	stopped := ctx.Err() != nil
	ctx = context.WithoutCancel(ctx)
	mine := model.Query[models.Conversion]().WhereEq("id", c.ID).WhereEq("attempts", c.Attempts)

	if failure == nil {
		_, err := mine.Delete(ctx)

		return err
	}

	// Stopping the server isn't a failure: the next one starts over...
	if stopped {
		_, err := mine.Update(ctx, db.Values{"status": models.ConversionWaiting, "attempts": c.Attempts - 1, "seen_at": nil, "progress": 0})

		return err
	}

	problem, final := errors.AsType[*Problem](failure)
	if errors.Is(failure, ffmpeg.ErrUnreadable) && !final {
		problem, final = &Problem{"The file is damaged, or in a format that Slate can't convert."}, true
	}

	slog.WarnContext(ctx, "a conversion failed", "conversion", c.ID, "attempt", c.Attempts, "error", failure)

	if !final && c.Attempts < maxAttempts {
		_, err := mine.Update(ctx, db.Values{"status": models.ConversionWaiting, "seen_at": date.Now(ctx), "progress": 0})

		return err
	}
	if !final {
		problem = &Problem{"Something went wrong three times. The server's log says what."}
		if c.Video != nil && c.Video.Provider != "" {
			problem = &Problem{"Slate couldn't get the cover. Shoppers can play the video, so try again later or choose a cover."}
		}
	}

	_, err := mine.Update(ctx, db.Values{"status": models.ConversionFailed, "problem": problem.Message, "progress": 0})

	return err
}
