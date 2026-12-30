package feature_test

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/videos"
	"github.com/hudsonville-digital-foundry/slate-commerce/apikeys"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/ffmpeg"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// film makes a short file with ffmpeg. The arguments come before its name.
func film(t testing.TB, name string, args ...string) []byte {
	t.Helper()

	if !ffmpeg.Available() {
		if os.Getenv("CI") != "" {
			t.Fatal("CI needs ffmpeg")
		}
		t.Skip("this needs ffmpeg")
	}

	file := filepath.Join(t.TempDir(), name)
	if said, err := exec.Command("ffmpeg", append(append([]string{"-v", "error"}, args...), file)...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, said)
	}

	contents, err := os.ReadFile(file)
	must(t, err)

	return contents
}

const secretPlace = "+42.8703-085.8650/"

// clip is a video with sound that says where it was filmed.
func clip(t testing.TB, size string) []byte {
	return film(t, "clip.mov", "-f", "lavfi", "-i", "testsrc2=duration=1:rate=10:size="+size, "-f", "lavfi", "-i", "sine=duration=1",
		"-metadata", "location="+secretPlace, "-movflags", "use_metadata_tags", "-preset", "ultrafast", "-pix_fmt", "yuv420p")
}

func uploadVideo(client *laraveltest.Client, contents []byte) *webtest.Response {
	return client.Upload("/admin/videos", nil, webtest.File{Field: "video", Name: "clip.mov", Content: contents})
}

func showMug(t testing.TB, ctx context.Context, media ...catalog.Medium) models.Product {
	t.Helper()

	product, err := catalog.Save(ctx, catalog.Product{
		Title: "Mug", Status: models.ProductActive, Media: media, Variants: []catalog.Variant{{Price: 1000}},
	})
	must(t, err)

	return product
}

type shownMedium struct {
	Alt   string      `json:"alt"`
	Image *shownImage `json:"image"`
	Video *struct {
		Sources []videos.Source `json:"sources"`
		Width   int             `json:"width"`
		Height  int             `json:"height"`
		Seconds float64         `json:"seconds"`
		Loops   bool            `json:"loops"`
	} `json:"video"`
	Embed *struct {
		Provider string `json:"provider"`
		URL      string `json:"url"`
	} `json:"embed"`
}

type shownGallery struct {
	Images []shownImage  `json:"images"`
	Media  []shownMedium `json:"media"`
}

func gallery(client *laraveltest.Client) shownGallery {
	return client.GetJSON("/api/storefront/products/mug").AssertOK().JSON[shownGallery]()
}

func TestUploadedVideosAreConvertedInTheBackground(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("public", "local"))
	file := clip(t, "1600x900")
	if !bytes.Contains(file, []byte(secretPlace)) {
		t.Fatal("the test's video doesn't have a location")
	}

	sent := uploadVideo(signIn(client, models.RoleManager), file).AssertCreated().
		AssertJSONPath("video.status", "waiting").JSON[catalog.Medium]()
	product := showMug(t, client.Context(), catalog.Medium{URL: sent.URL, Alt: "Pouring", Loops: true})

	if got := gallery(client); len(got.Media) != 0 || len(got.Images) != 0 {
		t.Fatalf("shoppers see a video that isn't ready: %+v", got)
	}

	must(t, client.Tick("convert"))

	got := gallery(client)
	if len(got.Media) != 1 || got.Media[0].Video == nil {
		t.Fatalf("media: %+v", got.Media)
	}
	shown := got.Media[0].Video
	if shown.Width != 1600 || shown.Height != 900 || !shown.Loops || shown.Seconds < 0.9 || got.Media[0].Alt != "Pouring" {
		t.Fatalf("video: %+v", got.Media[0])
	}
	if len(shown.Sources) != 2 || shown.Sources[0].Width != 1280 || shown.Sources[0].Height != 720 || shown.Sources[1].URL != "http://localhost:8000"+sent.URL {
		t.Fatalf("sources: %+v", shown.Sources)
	}
	if cover := got.Media[0].Image; cover == nil || *cover.Width != 1600 || len(cover.Sources) == 0 {
		t.Fatalf("cover: %+v", cover)
	}
	if len(got.Images) != 1 {
		t.Fatal("the cover doesn't stand in for an image")
	}

	for _, source := range shown.Sources {
		answer := client.Get(strings.TrimPrefix(source.URL, "http://localhost:8000")).AssertOK().AssertHeader("Content-Type", "video/mp4")
		if strings.Contains(answer.Body, secretPlace) {
			t.Fatal("the video still says where it was filmed")
		}
	}
	client.WithHeader("Range", "bytes=0-99").Get(sent.URL).AssertStatus(http.StatusPartialContent)

	for file, err := range storage.Use("local").Files(client.Context(), "videos") {
		must(t, err)
		t.Errorf("the original %s is still there", file)
	}

	withKey(t, client, apikeys.ReadProducts).GetJSON("/api/admin/products/"+text(product.ID)).
		AssertJSONPath("media.0.url", "http://localhost:8000"+sent.URL).AssertJSONPath("media.0.video.status", "ready")
}

func TestUprightVideosStayUpright(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("public", "local"))

	folder := t.TempDir()
	lying := filepath.Join(folder, "lying.mp4")
	must(t, os.WriteFile(lying, clip(t, "640x360"), 0o600))
	turned := film(t, "phone.mov", "-display_rotation", "90", "-i", lying, "-c", "copy")

	showMug(t, client.Context(), catalog.Medium{URL: uploadVideo(signIn(client, models.RoleManager), turned).AssertCreated().JSON[catalog.Medium]().URL})
	must(t, client.Tick("convert"))

	video, err := ffmpeg.Probe(client.Context(), storedFile(t, client, gallery(client).Media[0].Video.Sources[0].URL))
	must(t, err)
	if video.Width != 360 || video.Height != 640 {
		t.Fatalf("size: %+v", video)
	}
}

func storedFile(t testing.TB, client *laraveltest.Client, address string) string {
	t.Helper()

	file, err := storage.Use("public").Path(client.Context(), strings.TrimPrefix(address, "http://localhost:8000/storage/"))
	must(t, err)

	return file
}

func TestFilesThatArentVideosAreRefused(t *testing.T) {
	client := signIn(tests.New(t, laraveltest.FakeDisk("public", "local")), models.RoleManager)
	film(t, "needs-ffmpeg.gif", "-f", "lavfi", "-i", "testsrc2=duration=0.1:size=16x16")

	uploadVideo(client, []byte("#EXTM3U\n#EXTINF:1,\nfile:///etc/passwd\n")).AssertInvalid("video")
	client.PostJSON("/admin/videos", obj{"link": "https://example.com/page"}).AssertInvalid("link")
	client.PostJSON("/admin/videos", obj{}).AssertInvalid("link")
}

func TestAFailedConversionCanBeTriedAgain(t *testing.T) {
	client := signIn(tests.New(t, laraveltest.FakeDisk("public", "local")), models.RoleManager)
	sent := uploadVideo(client, clip(t, "320x180")).AssertCreated().JSON[catalog.Medium]()
	path := "/admin/videos/" + text(sent.Video.ID)

	video, err := model.Find[models.Video](client.Context(), sent.Video.ID)
	must(t, err)
	original, err := storage.Use("local").Get(client.Context(), video.Original)
	must(t, err)
	must(t, storage.Use("local").Put(client.Context(), video.Original, original[:100]))

	must(t, client.Tick("convert"))
	client.GetJSON(path).AssertJSONPath("video.status", "failed")

	must(t, storage.Use("local").Put(client.Context(), video.Original, original))
	client.PostJSON(path+"/conversions", nil).AssertCreated().AssertJSONPath("video.status", "waiting")
	must(t, client.Tick("convert"))
	client.GetJSON(path).AssertJSONPath("video.status", "ready")
}

func TestAConversionThatWasInterruptedStartsOver(t *testing.T) {
	client := signIn(tests.New(t, laraveltest.FakeDisk("public", "local")), models.RoleManager)
	sent := uploadVideo(client, clip(t, "320x180")).AssertCreated().JSON[catalog.Medium]()
	path := "/admin/videos/" + text(sent.Video.ID)

	set := func(attempts int, seen time.Time) {
		_, err := model.Query[models.Conversion]().Update(client.Context(), obj{"status": models.ConversionRunning, "attempts": attempts, "seen_at": seen})
		must(t, err)
	}

	set(1, time.Now())
	must(t, client.Tick("convert"))
	client.GetJSON(path).AssertJSONPath("video.status", "running")

	set(3, time.Now().Add(-time.Hour))
	must(t, client.Tick("convert"))
	client.GetJSON(path).AssertJSONPath("video.status", "failed")

	set(1, time.Now().Add(-time.Hour))
	must(t, client.Tick("convert"))
	client.GetJSON(path).AssertJSONPath("video.status", "ready")
}

func TestLinkedVideosGetACover(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("public", "local"))
	httpclienttest.New(client).
		Respond("www.youtube.com/oembed*", httpclienttest.JSON(obj{"thumbnail_url": "https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg"})).
		Respond("i.ytimg.com/vi/dQw4w9WgXcQ/maxresdefault.jpg", httpclienttest.Status(404)).
		Respond("i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg", httpclienttest.Text(string(photo(t, 480, 360, 0)))).
		Respond("vimeo.com/api/oembed.json*", httpclienttest.Status(404))
	manager := signIn(client, models.RoleManager)

	sent := manager.PostJSON("/admin/videos", obj{"link": "https://youtu.be/dQw4w9WgXcQ?si=abc"}).AssertCreated().
		AssertJSONPath("url", "https://www.youtube.com/watch?v=dQw4w9WgXcQ").JSON[catalog.Medium]()
	// Every way to write the address is the same video, and an address in a product is enough to add one...
	showMug(t, client.Context(), catalog.Medium{URL: "https://www.youtube.com/shorts/dQw4w9WgXcQ"}, catalog.Medium{URL: "https://vimeo.com/76979871/8272103f6e"})

	must(t, client.Tick("convert"))
	must(t, client.Tick("convert"))
	manager.GetJSON("/admin/videos/"+text(sent.Video.ID)).AssertJSONPath("video.status", "ready")
	manager.GetJSON("/admin/videos/"+text(sent.Video.ID+1)).AssertJSONPath("video.status", "failed")

	got := gallery(client).Media
	if len(got) != 2 || got[0].Embed == nil || got[1].Embed == nil {
		t.Fatalf("media: %+v", got)
	}
	if got[0].Embed.URL != "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ?autoplay=1&rel=0" || *got[0].Image.Width != 480 {
		t.Fatalf("YouTube: %+v", got[0])
	}
	if got[1].Embed.URL != "https://player.vimeo.com/video/76979871?autoplay=1&dnt=1&h=8272103f6e" || got[1].Image != nil {
		t.Fatalf("Vimeo: %+v", got[1])
	}
}

func TestAVideoKeepsItsPlaceAndCover(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("public", "local"))
	cover, err := images.Keep(client.Context(), photo(t, 300, 300, 0), "jpg")
	must(t, err)

	first, second := catalog.Medium{URL: "https://img.example.com/a.jpg", Alt: "A"}, catalog.Medium{URL: "https://img.example.com/b.jpg", Alt: "B"}
	saved := showMug(t, client.Context(), first, catalog.Medium{URL: "https://vimeo.com/1", CoverURL: images.URL(cover)}, second)

	products := []models.Product{saved}
	must(t, catalog.Load(client.Context(), products, "collections"))
	described := catalog.Describe(products[0])
	described.SetPictures([]catalog.Medium{second})
	_, err = catalog.Save(client.Context(), described)
	must(t, err)

	got := gallery(client)
	if len(got.Media) != 2 || got.Media[0].Alt != "B" || got.Media[1].Embed == nil || *got.Media[1].Image.Width != 300 {
		t.Fatalf("media: %+v", got.Media)
	}
	if len(got.Images) != 1 {
		t.Fatalf("a video counts as an image: %+v", got.Images)
	}

	described.Variants[0].ImageURL = "https://vimeo.com/1"
	if _, err := catalog.Save(client.Context(), described); err == nil {
		t.Fatal("a variant can have a video as its image")
	}
}

func TestAnimationsGetSmallerSizes(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("public"))
	animation := film(t, "spin.gif", "-f", "lavfi", "-i", "testsrc2=duration=1:rate=10:size=500x250")

	sent := signIn(client, models.RoleManager).Upload("/admin/products/images", nil,
		webtest.File{Field: "image", Name: "spin.gif", Content: animation}).AssertCreated().JSON[catalog.Medium]()
	showMug(t, client.Context(), catalog.Medium{URL: sent.URL})

	if got := gallery(client).Images[0]; got.URL != "http://localhost:8000"+sent.URL || len(got.Sources) != 0 {
		t.Fatalf("before: %+v", got)
	}

	must(t, client.Tick("convert"))

	got := gallery(client).Images[0]
	if len(got.Sources) != 3 || got.Sources[0].Width != 200 || *got.Height != 250 {
		t.Fatalf("after: %+v", got)
	}
	small := client.Get(strings.TrimPrefix(got.Sources[0].URL, "http://localhost:8000")).AssertOK()
	if frames := strings.Count(small.Body, "ANMF"); frames != 10 {
		t.Fatalf("the smaller version has %d frames", frames)
	}

	// Emails show it too, standing still...
	name := strings.TrimSuffix(strings.TrimPrefix(got.Sources[0].URL, "http://localhost:8000/storage/products/"), ".webp")
	client.Get("/email-pictures/"+name).AssertOK().AssertHeader("Content-Type", "image/jpeg")
}

func TestUnusedVideosAreDeleted(t *testing.T) {
	client := signIn(tests.New(t, laraveltest.FakeDisk("public", "local")), models.RoleManager)
	kept := uploadVideo(client, clip(t, "64x64")).AssertCreated().JSON[catalog.Medium]()
	removed := uploadVideo(client, clip(t, "64x64")).AssertCreated().JSON[catalog.Medium]()
	must(t, client.Tick("convert"))
	must(t, client.Tick("convert"))
	showMug(t, client.Context(), kept)

	must(t, client.Tick("prune"))
	client.Get(removed.URL).AssertOK()

	_, err := model.Query[models.Video]().Update(client.Context(), obj{"used_at": time.Now().AddDate(0, 0, -31)})
	must(t, err)
	must(t, client.Tick("prune"))
	client.Get(kept.URL).AssertOK()
	client.Get(removed.URL).AssertNotFound()
}

func TestVideosFromBeforeMoveToTheBucket(t *testing.T) {
	bucket := newBucket(t)
	client := tests.New(t, laraveltest.FakeDisk("public", "local"), laraveltest.Env(bucket.settings()))
	ctx := client.Context()

	server := client.Disk("public")
	must(t, server.Put(ctx, "products/tour.mp4", []byte("large")))
	must(t, server.Put(ctx, "products/tour-720.mp4", []byte("small")))
	must(t, server.Put(ctx, "products/cover.jpg", photo(t, 300, 300, 0)))
	cover := models.StoredImage{Path: "products/cover.jpg", Disk: "public", Widths: db.NewJSON([]int{})}
	must(t, model.Create(ctx, &cover))
	must(t, model.Create(ctx, &models.Video{
		Path: "products/tour.mp4", Disk: "public", PosterID: &cover.ID, UsedAt: time.Now(),
		Sizes: db.NewJSON([]models.VideoSize{{Width: 1280, Height: 720}, {Width: 1920, Height: 1080}}),
	}))
	showMug(t, ctx, catalog.Medium{URL: "/storage/products/tour.mp4"})

	client.Command("images:process").AssertSuccessful()

	got := gallery(client).Media[0]
	if got.Video.Sources[0].URL != bucket.URL+"/cdn/products/tour-720.mp4" || got.Image.URL != bucket.URL+"/cdn/products/cover.jpg" {
		t.Fatalf("media: %+v", got)
	}
	if string(bucket.files["products/tour.mp4"]) != "large" || string(bucket.files["products/tour-720.mp4"]) != "small" {
		t.Fatalf("files: %v", bucket.names())
	}
}

func TestSyncBringsVideosFromShopify(t *testing.T) {
	s := newSync(t)
	s.shopify.add("Mug", "mug", "10.00", 5)
	s.shopify.products[0].images = []string{"https://cdn.shopify.com/mug.jpg"}
	s.shopify.products[0].videos = []obj{
		{"id": "video:1", "mediaContentType": "VIDEO", "status": "READY", "sources": []obj{
			{"url": "https://cdn.shopify.com/videos/mug.m3u8", "mimeType": "application/x-mpegURL", "height": 1080},
			{"url": "https://cdn.shopify.com/videos/mug-480.mp4", "mimeType": "video/mp4", "height": 480},
			{"url": "https://cdn.shopify.com/videos/mug-1080.mp4", "mimeType": "video/mp4", "height": 1080},
		}},
		{"id": "video:2", "mediaContentType": "EXTERNAL_VIDEO", "status": "READY", "originUrl": "https://youtu.be/dQw4w9WgXcQ"},
		{"id": "model:1", "mediaContentType": "MODEL_3D", "status": "READY"},
	}

	slate, shopify := s.connect("slate"), s.connect("shopify")
	s.run()
	must(t, syncing.SetAdding(s.ctx, s.reload(slate), syncing.Adding{Mode: syncing.AddsAll}))
	s.start(slate, shopify)
	s.run()
	s.healthy()

	media := func() []models.ProductMedium {
		found, err := model.Query[models.ProductMedium]().With("video").OrderBy("position").Get(s.ctx)
		must(t, err)

		return found
	}

	got := media()
	s.want("media", len(got), 3)
	s.want("uploaded video", got[1].Video.Source, "https://cdn.shopify.com/videos/mug-1080.mp4")
	s.want("linked video", got[2].URL, "https://www.youtube.com/watch?v=dQw4w9WgXcQ")

	// Sending other images leaves Shopify's videos alone...
	product, err := model.Query[models.Product]().First(s.ctx)
	must(t, err)
	products := []models.Product{product}
	must(t, catalog.Load(s.ctx, products, "collections"))
	input := catalog.Describe(products[0])
	input.SetPictures([]catalog.Medium{{URL: "https://img.example.com/new.jpg"}, {URL: "https://img.example.com/other.jpg"}})
	_, err = catalog.Save(s.ctx, input)
	must(t, err)
	s.rule(slate, models.SyncOneWay, connector.Images)
	s.run()
	s.run()
	s.healthy()

	s.want("images in Shopify", len(s.shopify.products[0].images), 2)
	s.want("videos and models in Shopify", len(s.shopify.products[0].videos), 3)
	s.want("media in Slate", len(media()), 4)
}

func TestTheMonitorCountsConversions(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	add := func(status string) models.Video {
		video := models.Video{Provider: "youtube", ExternalID: status}
		must(t, model.Create(ctx, &video))
		must(t, model.Create(ctx, &models.Conversion{VideoID: &video.ID, Status: status}))

		return video
	}
	count := func() monitor.Counts {
		counts, err := videos.Backlog(ctx)
		must(t, err)

		return counts
	}

	add(models.ConversionWaiting)
	failed := add(models.ConversionFailed)

	if got := count(); got.Waiting != 1 || got.Failed != 0 || got.Oldest == nil {
		t.Errorf("without a product: %+v", got)
	}

	product := showMug(t, ctx)
	must(t, model.Create(ctx, &models.ProductMedium{ProductID: product.ID, VideoID: &failed.ID}))
	add(models.ConversionRunning)

	if got := count(); got.Running != 1 || got.Failed != 1 || got.Oldest != nil {
		t.Errorf("while one is running: %+v", got)
	}
}
