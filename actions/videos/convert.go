package videos

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/str"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/ffmpeg"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/webhooks"
)

// heights are those of a video that lies on its side. An upright one has them
// as its width.
var heights = []int{720, 1080}

func convert(ctx context.Context, video *models.Video, report func(percent int) error) error {
	if video.Original == "" {
		if err := copyOriginal(ctx, video); err != nil {
			return err
		}
	}

	original, err := originals().Path(ctx, video.Original)
	if err != nil {
		return err
	}

	info, err := check(ctx, original)
	if err != nil {
		return err
	}

	work, err := os.MkdirTemp("", "slate-video-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	made := *video
	made.Seconds, made.Sizes = info.Seconds, db.NewJSON(sizes(info.Width, info.Height))

	outputs := make([]ffmpeg.Output, len(made.Sizes.V))
	for i, size := range made.Sizes.V {
		outputs[i] = ffmpeg.Output{File: filepath.Join(work, strconv.Itoa(i)+".mp4"), Width: size.Width, Height: size.Height}
	}

	if err := ffmpeg.ConvertVideo(ctx, original, info, outputs, report); err != nil {
		return err
	}

	poster, err := makePoster(ctx, outputs[len(outputs)-1].File, filepath.Join(work, "poster.jpg"))
	if err != nil {
		return err
	}

	to, err := images.Current(ctx)
	if err != nil {
		return err
	}
	for i, output := range outputs {
		if err := put(ctx, output.File, to, versionPath(made, i)); err != nil {
			return err
		}
	}

	err = to.Record(ctx, func(ctx context.Context) error {
		return model.Update(ctx, video, db.Values{
			"disk": to.Name, "seconds": made.Seconds, "sizes": made.Sizes, "poster_id": poster.ID, "original": "",
		})
	})
	if err != nil {
		return err
	}

	return originals().Delete(ctx, filepath.ToSlash(made.Original))
}

// sizes are the versions to make of a video, smallest first. H.264 needs even
// numbers.
func sizes(width, height int) []models.VideoSize {
	short := min(width, height)
	at := func(target int) models.VideoSize {
		even := func(side int) int { return max(2, (side*target/short+1)/2*2) }

		return models.VideoSize{Width: even(width), Height: even(height)}
	}

	made := []models.VideoSize{}
	for _, target := range heights {
		if target < short {
			made = append(made, at(target))
		}
	}
	if short <= heights[len(heights)-1] {
		made = append(made, at(short))
	}

	return made
}

func makePoster(ctx context.Context, video, file string) (models.StoredImage, error) {
	if err := ffmpeg.SavePoster(ctx, video, file); err != nil {
		return models.StoredImage{}, err
	}

	picture, err := os.ReadFile(file)
	if err != nil {
		return models.StoredImage{}, err
	}

	return images.Keep(ctx, picture, "jpg")
}

func put(ctx context.Context, file string, to images.Place, name string) error {
	contents, err := os.Open(file)
	if err != nil {
		return err
	}
	defer contents.Close()

	return to.WriteStream(ctx, name, contents)
}

func client(ctx context.Context, timeout time.Duration) *httpclient.Client {
	request := httpclient.Timeout(timeout)
	if store.From(ctx).Production {
		request = request.Transport(webhooks.PublicOnly)
	}

	return request
}

func copyOriginal(ctx context.Context, video *models.Video) error {
	res, err := client(ctx, 30*time.Minute).Stream(ctx, http.MethodGet, video.Source)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	if gone(res.StatusCode) {
		return &Problem{fmt.Sprintf("The website that has the video answered with status %d.", res.StatusCode)}
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", res.StatusCode)
	}

	source, err := url.Parse(video.Source)
	if err != nil {
		return err
	}

	file := originalFolder + str.Random(40) + strings.ToLower(path.Ext(source.Path))
	limited := &io.LimitedReader{R: res.Body, N: Largest + 1}

	err = originals().WriteStream(ctx, file, limited)
	if err == nil && limited.N <= 0 {
		err = &Problem{fmt.Sprintf("The video can be up to %d MB.", Largest>>20)}
	}
	if err != nil {
		return errors.Join(err, originals().Delete(context.WithoutCancel(ctx), file))
	}

	return model.Update(ctx, video, db.Values{"original": file})
}

// gone tells answers that won't change from those that may be better later.
func gone(status int) bool {
	return status >= 400 && status < 500 && status != http.StatusRequestTimeout && status != http.StatusTooManyRequests
}

// copyCover gets the cover of a linked video, so that shoppers' browsers don't
// talk to YouTube or Vimeo before they play it.
func copyCover(ctx context.Context, video *models.Video) error {
	name, ask := "YouTube", "https://www.youtube.com/oembed?format=json&url="
	if video.Provider == models.Vimeo {
		name, ask = "Vimeo", "https://vimeo.com/api/oembed.json?width=1280&url="
	}

	res, err := client(ctx, 30*time.Second).Get(ctx, ask+url.QueryEscape(page(*video)))
	if err != nil {
		return err
	}
	if gone(res.Status) {
		return &Problem{name + " doesn't have this video, or doesn't let other websites show it."}
	}
	if res.Failed() {
		return fmt.Errorf("%s answered with status %d", name, res.Status)
	}

	found, err := res.JSON[struct {
		Thumbnail string `json:"thumbnail_url"`
	}]()
	if err != nil || found.Thumbnail == "" {
		return err
	}

	// YouTube names a small cover with black bars, though most videos have a
	// large one too...
	addresses := []string{strings.Replace(found.Thumbnail, "/hqdefault.", "/maxresdefault.", 1), found.Thumbnail}
	for _, address := range addresses {
		if res, err = client(ctx, time.Minute).Get(ctx, address); err == nil && !res.Failed() {
			break
		}
	}
	if err != nil {
		return err
	}
	if res.Failed() {
		return fmt.Errorf("the cover answered with status %d", res.Status)
	}

	extension, ok := strings.CutPrefix(http.DetectContentType(res.Body), "image/")
	if !ok || len(res.Body) > images.Largest {
		return errors.New("the cover isn't an image that Slate can keep")
	}

	cover, err := images.Keep(ctx, res.Body, extension)
	if err != nil {
		return err
	}

	return model.Update(ctx, video, db.Values{"poster_id": cover.ID})
}
