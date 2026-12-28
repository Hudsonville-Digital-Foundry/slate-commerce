// Package videos keeps the videos of products, and converts them and animated
// images in the background.
package videos

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/str"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/ffmpeg"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const (
	// Largest is the size in bytes of the largest video that Slate takes.
	Largest = 500 << 20

	longest    = 10 * time.Minute
	mostPixels = 8192 * 4320

	// Files that are ready are next to the images, so that they have the same
	// addresses and CDN. Originals can say where they were filmed, so nobody
	// else can see them.
	readyFolder    = "products/"
	originalFolder = "videos/"

	// A site that was built earlier can still show a video that was removed...
	unusedAfter = 30 * 24 * time.Hour
)

// Problem is something about a video that staff have to correct.
type Problem struct {
	Message string
}

func (p *Problem) Error() string { return p.Message }

var extensions = []string{".mp4", ".webm", ".mov", ".m4v"}

// Is tells the address of a video from that of an image.
func Is(address string) bool {
	if _, ok := link(address); ok {
		return true
	}

	parsed, err := url.Parse(address)

	return err == nil && slices.Contains(extensions, strings.ToLower(path.Ext(parsed.Path)))
}

// Find looks up a video by its address. One on YouTube, Vimeo or another
// website is added when Slate doesn't have it yet.
func Find(ctx context.Context, address string) (*models.Video, error) {
	video, linked := link(address)
	query := model.Query[models.Video]()

	if linked {
		query = query.WhereEq("provider", video.Provider).WhereEq("external_id", video.ExternalID).WhereEq("key", video.Key)
	} else if name, own := images.Name(ctx, address); own {
		query = query.WhereEq("path", name)
	} else if strings.HasPrefix(address, "http") {
		query = query.WhereEq("source", address)
		video = models.Video{Path: newPath(), Source: address}
	}

	found, err := query.OrderBy("id").First(ctx)
	if err == nil {
		return &found, nil
	}
	if !db.IsNotFound(err) {
		return nil, err
	}
	if video.Path == "" && !linked {
		return nil, &Problem{"Upload the video again. Slate doesn't have it."}
	}

	return &video, add(ctx, &video)
}

func add(ctx context.Context, video *models.Video) error {
	video.UsedAt = date.Now(ctx)
	video.Sizes = db.NewJSON([]models.VideoSize{})

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, video); err != nil {
			return err
		}

		return Queue(ctx, *video)
	})
}

func newPath() string { return readyFolder + strings.ToLower(str.Random(40)) + ".mp4" }

// Keep takes a video file and converts it in the background. It copies the file.
func Keep(ctx context.Context, file, extension string) (*models.Video, error) {
	if !ffmpeg.Available() {
		return nil, &Problem{"This server can't convert videos, because it doesn't have ffmpeg. Install it, or add a YouTube or Vimeo link."}
	}

	if _, err := check(ctx, file); err != nil {
		return nil, err
	}

	contents, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer contents.Close()

	video := models.Video{Path: newPath(), Original: originalFolder + str.Random(40) + "." + extension}
	if err := originals().WriteStream(ctx, video.Original, contents); err != nil {
		return nil, err
	}

	return &video, add(ctx, &video)
}

func originals() *storage.Disk { return storage.Use("local") }

func check(ctx context.Context, file string) (ffmpeg.Info, error) {
	info, err := ffmpeg.Probe(ctx, file)

	switch {
	case errors.Is(err, ffmpeg.ErrUnreadable):
		return info, errors.Join(&Problem{"This isn't a video that Slate can read, or it's damaged."}, err)
	case err != nil:
		return info, err
	case info.Seconds > longest.Seconds():
		return info, &Problem{fmt.Sprintf("The video can be up to %d minutes long. Put a longer one on YouTube or Vimeo, and add the link.", int(longest.Minutes()))}
	case info.Width*info.Height > mostPixels:
		return info, &Problem{"The picture of the video is too large. Save it in 4K or smaller."}
	}

	return info, nil
}

// URL is what products name a video by.
func URL(v models.Video) string {
	if v.Provider != "" {
		return page(v)
	}

	return "/storage/" + v.Path
}

// Origin names a video by where it comes from, which stays the same when Slate
// copies it.
func Origin(v models.Video) string {
	if v.Source != "" {
		return v.Source
	}

	return URL(v)
}

// Describe says how far a video is, for staff.
func Describe(v models.Video) *models.VideoState {
	state := &models.VideoState{ID: v.ID, Status: "ready", Provider: v.Provider, Seconds: v.Seconds}
	if c := v.Conversion; c != nil {
		state.Status, state.Progress, state.Problem = c.Status, c.Progress, c.Problem
	}

	return state
}

// Source is one version of a video.
type Source struct {
	URL    string `json:"url"`
	Type   string `json:"type"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Sources are the versions that browsers can choose from, smallest first.
func Sources(ctx context.Context, v models.Video) []Source {
	sources := []Source{}
	for i, size := range v.Sizes.V {
		sources = append(sources, Source{images.FileAddress(ctx, v.Disk, versionPath(v, i)), "video/mp4", size.Width, size.Height})
	}

	return sources
}

// versionPath gives the largest version the path of the video itself.
func versionPath(v models.Video, i int) string {
	if i == len(v.Sizes.V)-1 {
		return v.Path
	}

	size := v.Sizes.V[i]

	return strings.TrimSuffix(v.Path, ".mp4") + "-" + strconv.Itoa(min(size.Width, size.Height)) + ".mp4"
}

// Move brings videos to the disk that new ones go to. After each it reports
// how many were moved so far, and why this one wasn't.
func Move(ctx context.Context, report func(moved int, address string, failure error) error) (int, error) {
	moved, disk := 0, images.CurrentDisk(ctx)

	for video, err := range model.Query[models.Video]().WhereNe("disk", "").WhereNe("disk", disk).LazyByID(ctx, 100) {
		if err != nil {
			return moved, err
		}

		failure := move(ctx, video)
		if ctx.Err() != nil {
			return moved, ctx.Err()
		}
		if failure == nil {
			moved++
		}

		if err := report(moved, URL(video), failure); err != nil {
			return moved, err
		}
	}

	return moved, nil
}

func move(ctx context.Context, video models.Video) error {
	from, err := images.Disk(ctx, video.Disk)
	if err != nil {
		return err
	}
	to, err := images.Current(ctx)
	if err != nil {
		return err
	}

	for i := range video.Sizes.V {
		name := versionPath(video, i)
		if err := from.CopyToDisk(ctx, name, to.Disk, name); err != nil {
			return err
		}
	}

	return to.Record(ctx, func(ctx context.Context) error {
		return model.Update(ctx, &video, db.Values{"disk": to.Name})
	})
}

// Prune deletes the videos that no product has had for a while.
func Prune(ctx context.Context) error {
	unused := model.Query[models.Video]().WhereLt("used_at", date.Now(ctx).Add(-unusedAfter)).
		WhereRaw("not exists (select 1 from product_media i where i.video_id = videos.id)")

	for video, err := range unused.LazyByID(ctx, 100) {
		if err != nil {
			return err
		}

		if err := model.Delete(ctx, &video); err != nil {
			return err
		}

		if video.Original != "" {
			if err := originals().Delete(ctx, video.Original); err != nil {
				return err
			}
		}

		if video.Disk == "" {
			continue
		}
		disk, err := images.Disk(ctx, video.Disk)
		if err != nil {
			return err
		}

		for i := range video.Sizes.V {
			if err := disk.Delete(ctx, versionPath(video, i)); err != nil {
				return err
			}
		}
	}

	return nil
}
