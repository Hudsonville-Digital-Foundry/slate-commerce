package feature_test

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/deepteams/webp"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/apikeys"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// photo is a JPEG whose left half is red and whose right half is blue. With
// an orientation, it says that it has to be turned.
func photo(t testing.TB, width, height int, orientation byte) []byte {
	t.Helper()

	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			c := color.RGBA{R: 220, A: 255}
			if x >= width/2 {
				c = color.RGBA{B: 220, A: 255}
			}
			picture.SetRGBA(x, y, c)
		}
	}

	var file bytes.Buffer
	must(t, jpeg.Encode(&file, picture, nil))

	if orientation == 0 {
		return file.Bytes()
	}

	exif := []byte("\xff\xe1\x00\x22Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00" + string(orientation) + "\x00\x00\x00\x00\x00\x00")

	return slices.Concat(file.Bytes()[:2], exif, file.Bytes()[2:])
}

func upload(client *laraveltest.Client, contents []byte) *webtest.Response {
	return client.Upload("/admin/products/images", nil, webtest.File{Field: "image", Name: "photo.jpg", Content: contents})
}

// sellWithImage uploads an image and gives it to a new product called Mug.
func sellWithImage(t testing.TB, client *laraveltest.Client, contents []byte) string {
	t.Helper()

	stored := upload(signIn(client, models.RoleManager), contents).AssertCreated().JSON[catalog.Medium]()

	_, err := catalog.Save(client.Context(), catalog.Product{
		Title: "Mug", Status: models.ProductActive, Media: []catalog.Medium{{URL: stored.URL, Alt: "A mug"}},
		Variants: []catalog.Variant{{Price: 1000}},
	})
	must(t, err)

	return stored.URL
}

type shownImage struct {
	URL     string          `json:"url"`
	Width   *int            `json:"width"`
	Height  *int            `json:"height"`
	Sources []images.Source `json:"sources"`
}

func shown(client *laraveltest.Client) shownImage {
	return client.GetJSON("/api/storefront/products/mug").AssertOK().JSON[struct {
		Images []shownImage `json:"images"`
	}]().Images[0]
}

func TestUploadsGetSmallerSizes(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("public"))

	address := sellWithImage(t, client, photo(t, 1000, 500, 0))
	stem := strings.TrimSuffix(address, ".jpg")

	got := shown(client)
	if got.URL != "http://localhost:8000"+address || *got.Width != 1000 || *got.Height != 500 {
		t.Fatalf("image: %+v", got)
	}

	want := []images.Source{
		{URL: "http://localhost:8000" + stem + "-200.webp", Width: 200}, {URL: "http://localhost:8000" + stem + "-400.webp", Width: 400},
		{URL: "http://localhost:8000" + stem + "-800.webp", Width: 800}, {URL: "http://localhost:8000" + stem + "-1000.webp", Width: 1000},
	}
	if !slices.Equal(got.Sources, want) {
		t.Fatalf("sources: %+v", got.Sources)
	}

	small := client.Get(stem+"-200.webp").AssertOK().AssertHeader("Content-Type", "image/webp").
		AssertHeader("Cache-Control", "public, max-age=31536000, immutable").AssertHeaderMissing("Set-Cookie")
	size, err := webp.DecodeConfig(strings.NewReader(small.Body))
	must(t, err)
	if size.Width != 200 || size.Height != 100 {
		t.Fatalf("size: %+v", size)
	}

	variant, err := model.Query[models.Variant]().First(client.Context())
	must(t, err)
	client.GetJSON("/api/storefront/carts/"+newCart(t, client, variant.ID, 1)).AssertJSONPath("lines.0.image_url", want[1].URL)
	withKey(t, client, apikeys.ReadProducts).GetJSON("/api/admin/products/"+text(variant.ProductID)).
		AssertJSONPath("media.0.url", got.URL).AssertJSONPath("media.0.thumbnail_url", want[0].URL)
	client.Get("/storage/products/missing.jpg").AssertNotFound()
}

func TestPhotosAreTurnedUpright(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("public"))

	// Six says that the top of the photo is on its right...
	address := sellWithImage(t, client, photo(t, 400, 200, 6))

	if got := shown(client); *got.Width != 200 || *got.Height != 400 {
		t.Fatalf("image: %+v", got)
	}

	small, err := webp.Decode(strings.NewReader(client.Get(strings.TrimSuffix(address, ".jpg") + "-200.webp").AssertOK().Body))
	must(t, err)
	if r, _, b, _ := small.At(100, 20).RGBA(); r < b {
		t.Fatal("the top isn't red")
	}
}

func TestOriginalsLoseWhatTheCameraWrote(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("public"))
	ctx := client.Context()

	// The comment stands in for a location...
	plain := photo(t, 400, 200, 6)
	taken := slices.Concat(plain[:2], []byte("\xff\xfe\x00\x0cin Holland"), plain[2:])

	address := sellWithImage(t, client, taken)
	if strings.Contains(client.Get(address).AssertOK().Body, "Holland") {
		t.Fatal("an upload still says where it was made")
	}

	// An image that an earlier version of Slate processed is done again...
	name := strings.TrimPrefix(address, "/storage/")
	must(t, client.Disk("public").Put(ctx, name, taken))
	_, err := model.Query[models.StoredImage]().Update(ctx, db.Values{"cleaned": false})
	must(t, err)

	client.Command("images:process").AssertSuccessful().AssertErrorOutputContains("Processed 1 images. 0 could not be processed.")
	if strings.Contains(client.Get(address).AssertOK().Body, "Holland") {
		t.Fatal("an old image still says where it was made")
	}
	if got := shown(client); *got.Width != 200 || *got.Height != 400 {
		t.Fatalf("image: %+v", got)
	}

	upload(signIn(client, models.RoleManager), []byte("\xff\xd8\xff\xe1\xff\xffExif\x00\x00")).AssertInvalid("image")
}

func TestImagesThatCantBeResizedAreKept(t *testing.T) {
	client := tests.New(t, laraveltest.FakeDisk("public"))

	stored, err := images.Keep(client.Context(), []byte("not really a picture"), "avif")
	must(t, err)

	picture := models.ProductMedium{URL: images.URL(stored), StoredImage: &stored}
	if got := images.Sources(client.Context(), picture); len(got) != 0 {
		t.Fatalf("sources: %+v", got)
	}
	if got := images.Thumbnail(client.Context(), picture); got != "http://localhost:8000"+images.URL(stored) {
		t.Fatalf("thumbnail: %s", got)
	}
}

// fakeBucket stands in for S3 at /shop, and for a CDN in front of it at /cdn.
type fakeBucket struct {
	*httptest.Server

	mu      sync.Mutex
	files   map[string][]byte
	kinds   map[string]string
	private bool
	// open lets anyone read the files without a key.
	open bool
	// refuse is a method that the key may not use.
	refuse string
	// locked is a file that nobody can delete.
	locked string
	// arrived runs once, when the next file is there.
	arrived func()
}

func newBucket(t testing.TB) *fakeBucket {
	b := &fakeBucket{files: map[string][]byte{}, kinds: map[string]string{}}
	b.Server = httptest.NewServer(b)
	t.Cleanup(b.Close)

	return b
}

func (b *fakeBucket) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()

	name, public := strings.CutPrefix(r.URL.Path, "/cdn/")
	if !public {
		name = strings.TrimPrefix(r.URL.Path, "/shop/")
	}

	stranger := b.open && r.Method == http.MethodGet
	if public && b.private || r.Method == b.refuse || !public && !stranger && !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=key/") {
		w.WriteHeader(http.StatusForbidden)

		return
	}

	switch r.Method {
	case http.MethodPut:
		b.files[name], _ = io.ReadAll(r.Body)
		b.kinds[name] = r.Header.Get("Content-Type")
		if arrived := b.arrived; arrived != nil {
			b.arrived = nil
			arrived()
		}
	case http.MethodDelete:
		if name == b.locked {
			w.WriteHeader(http.StatusForbidden)

			return
		}
		delete(b.files, name)
		w.WriteHeader(http.StatusNoContent)
	default:
		file, ok := b.files[name]
		if !ok {
			w.WriteHeader(http.StatusNotFound)

			return
		}
		w.Header().Set("Content-Type", b.kinds[name])
		w.Header().Set("Content-Length", strconv.Itoa(len(file)))
		w.Header().Set("Last-Modified", "Wed, 23 Dec 2026 05:00:00 GMT")
		_, _ = w.Write(file)
	}
}

func (b *fakeBucket) names() []string {
	b.mu.Lock()
	defer b.mu.Unlock()

	names := []string{}
	for name := range b.files {
		names = append(names, name)
	}
	slices.Sort(names)

	return names
}

// settings are what a merchant writes in .env.
func (b *fakeBucket) settings() map[string]string {
	return map[string]string{
		"AWS_BUCKET": "shop", "AWS_ENDPOINT": b.URL, "AWS_USE_PATH_STYLE_ENDPOINT": "true", "AWS_URL": b.URL + "/cdn",
		"AWS_ACCESS_KEY_ID": "key", "AWS_SECRET_ACCESS_KEY": "secret", "AWS_DEFAULT_REGION": "auto",
	}
}

func TestImagesGoToTheBucket(t *testing.T) {
	bucket := newBucket(t)
	client := tests.New(t, laraveltest.FakeDisk("public", "local"), laraveltest.Env(bucket.settings()))

	address := sellWithImage(t, client, photo(t, 500, 500, 0))
	name := strings.TrimPrefix(address, "/storage/")
	stem := strings.TrimSuffix(name, ".jpg")

	if got := bucket.names(); !slices.Equal(got, []string{stem + "-200.webp", stem + "-400.webp", stem + "-500.webp", name}) {
		t.Fatalf("files: %v", got)
	}
	if bucket.kinds[stem+"-200.webp"] != "image/webp" || bucket.kinds[name] != "image/jpeg" {
		t.Fatalf("types: %v", bucket.kinds)
	}
	client.Disk("public").AssertMissing(name)

	got := shown(client)
	if got.URL != bucket.URL+"/cdn/"+name || got.Sources[0].URL != bucket.URL+"/cdn/"+stem+"-200.webp" {
		t.Fatalf("image: %+v", got)
	}

	// The address that products use for it keeps working...
	client.Get(address).AssertOK().AssertHeader("Content-Type", "image/jpeg")

	// Saving a product with the addresses that the API gave out changes nothing...
	product := productByHandle(t, client.Context(), "mug")
	withKey(t, client, apikeys.WriteProducts).PutJSON("/api/admin/products/"+text(product.ID), obj{
		"title": "Mug", "status": "active", "media": []obj{{"url": got.URL}}, "variants": []obj{{"price": 1000, "image_url": got.URL}},
	}).AssertOK()

	product = productByHandle(t, client.Context(), "mug")
	if product.Media[0].URL != address || product.Media[0].StoredImageID == nil || product.Variants[0].ImageID == nil {
		t.Fatalf("product: %+v", product)
	}

	// Files that shoppers pay for never go where anyone can get them...
	uploadBook(client, t, "First edition")
	if got := bucket.names(); len(got) != 4 {
		t.Fatalf("files: %v", got)
	}
}

func TestAnUploadSaysThatTheBucketRefusedIt(t *testing.T) {
	bucket := newBucket(t)
	settings := bucket.settings()
	settings["AWS_ACCESS_KEY_ID"] = "wrong"
	client := tests.New(t, laraveltest.Env(settings))

	upload(signIn(client, models.RoleManager), photo(t, 10, 10, 0)).AssertInvalid("image")
	client.AssertDatabaseCount("stored_images", 0)
}

func TestImagesFromBeforeMoveToTheBucket(t *testing.T) {
	bucket := newBucket(t)
	client := tests.New(t, laraveltest.FakeDisk("public"), laraveltest.Env(bucket.settings()))
	ctx := client.Context()

	old := photo(t, 300, 300, 0)
	must(t, client.Disk("public").Put(ctx, "products/old.jpg", slices.Concat(old[:2], []byte("\xff\xfe\x00\x0cin Holland"), old[2:])))
	product, err := catalog.Save(ctx, catalog.Product{
		Title: "Mug", Status: models.ProductActive, Variants: []catalog.Variant{{Price: 1000}},
		Media: []catalog.Medium{{URL: "/storage/products/old.jpg"}, {URL: "/storage/products/gone.jpg"}, {URL: "https://example.com/a.jpg"}},
	})
	must(t, err)

	client.Get("/storage/products/old.jpg").AssertOK()
	if got := shown(client); got.URL != "http://localhost:8000/storage/products/old.jpg" || got.Width != nil || len(got.Sources) != 0 {
		t.Fatalf("before: %+v", got)
	}

	bucket.private = true
	client.Command("images:process").AssertFailed()
	if got := bucket.names(); len(got) != 0 {
		t.Fatalf("files: %v", got)
	}

	bucket.private = false
	client.Command("images:process").AssertSuccessful().AssertErrorOutputContains("Processed 1 images. 1 could not be processed.")

	if got := bucket.names(); !slices.Equal(got, []string{"products/old-200.webp", "products/old-300.webp", "products/old.jpg"}) {
		t.Fatalf("files: %v", got)
	}
	if got := shown(client); got.URL != bucket.URL+"/cdn/products/old.jpg" || *got.Width != 300 || len(got.Sources) != 2 {
		t.Fatalf("after: %+v", got)
	}

	// The file that stays on the server is cleaned like the one in the bucket...
	client.Disk("public").AssertContents("products/old.jpg", string(old))
	if !bytes.Equal(bucket.files["products/old.jpg"], old) {
		t.Fatal("the bucket has another file")
	}

	client.Command("images:process").AssertSuccessful().AssertErrorOutputContains("Processed 0 images.")
	client.AssertDatabaseHas("product_media", db.Values{"product_id": product.ID, "url": "https://example.com/a.jpg"})
}

func TestPicturesInDescriptions(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	address := upload(signIn(client, models.RoleManager), photo(t, 1200, 600, 0)).AssertCreated().JSON[obj]()["url"].(string)

	const elsewhere = `<div class="tabs"><IMG style="float:left" src='https://elsewhere.example/a.png'></div>`
	written := `<h2>Sizes</h2><img src="http://localhost:8000` + address + `" alt="Size chart">` + elsewhere
	short := `<h2>Sizes</h2><img src="` + address + `" alt="Size chart">` + elsewhere
	const shownElsewhere = `<div class="tabs"><img style="float:left" src="https://elsewhere.example/a.png"></div>`

	product, err := catalog.Save(ctx, catalog.Product{
		Title: "Tee", Description: written, Status: models.ProductActive, Variants: []catalog.Variant{{SKU: "TEE", Price: 1000}},
	})
	must(t, err)
	collection, err := catalog.SaveCollection(ctx, models.Collection{Title: "Tees", Description: written})
	must(t, err)

	if product.Description != short || collection.Description != short {
		t.Errorf("the descriptions are kept as %s and %s", product.Description, collection.Description)
	}

	for _, path := range []string{"/products/tee", "/collections/tees"} {
		shown := client.Get("/api/storefront" + path).AssertOK().JSON[obj]()["description_html"].(string)
		for _, part := range []string{`src="http://localhost:8000` + address, `srcset="`, `width="1200"`, `alt="Size chart"`, shownElsewhere} {
			if !strings.Contains(shown, part) {
				t.Errorf("%s: %s isn't in %s", path, part, shown)
			}
		}
	}
}
