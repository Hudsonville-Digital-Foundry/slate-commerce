package feature_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/pause"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const storagePath = "/admin/storage"

// form is what an owner fills in to use the bucket.
func (b *fakeBucket) form(changes obj) obj {
	form := obj{
		"uses_bucket": true, "name": "shop", "endpoint": b.URL, "path_style": true, "url": b.URL + "/cdn/", "region": "auto",
		"access_key": "key", "secret_key": "secret",
	}
	maps.Copy(form, changes)

	return form
}

func TestOwnersChooseABucket(t *testing.T) {
	bucket := newBucket(t)
	client := tests.New(t, laraveltest.FakeDisk("public"))
	owner := signIn(client, models.RoleOwner)

	owner.Get(storagePath).AssertOK().AssertProp("uses_bucket", false).AssertProp("in_env", true)
	signIn(client, models.RoleManager).Get(storagePath).AssertForbidden()

	for field, value := range map[string]any{"name": "", "url": "images.example.com", "endpoint": "nowhere", "secret_key": "", "access_key": ""} {
		owner.PutJSON(storagePath, bucket.form(obj{field: value})).AssertInvalid(field)
	}
	owner.PutJSON(storagePath, bucket.form(obj{"access_key": "wrong"})).AssertInvalid("storage")
	bucket.private = true
	owner.PutJSON(storagePath, bucket.form(nil)).AssertInvalid("storage")
	bucket.private = false
	client.AssertDatabaseMissing("module_installs", db.Values{"module": "storage"})

	// It works from the next image on, without a restart...
	before := sellWithImage(t, client, photo(t, 300, 300, 0))
	owner.PutJSON(storagePath, bucket.form(nil)).AssertOK().AssertProp("uses_bucket", true).AssertProp("has_secret_key", true).
		AssertProp("bucket.url", bucket.URL+"/cdn").AssertDontSee("secret\"")
	if got := bucket.names(); len(got) != 0 {
		t.Fatalf("the check left %v", got)
	}
	upload(owner, photo(t, 200, 200, 1)).AssertCreated()
	if got := bucket.names(); len(got) != 2 {
		t.Fatalf("files: %v", got)
	}
	client.AssertDatabaseMissing("module_installs", db.Values{"module": "storage", "enabled": false})
	if row, err := db.SelectOne[struct{ Settings string }](client.Context(), "select settings from module_installs where module = 'storage'"); err != nil || strings.Contains(row.Settings, "shop") {
		t.Fatalf("the settings aren't encrypted: %v %v", row, err)
	}

	// An empty secret keeps the one that Slate has, but not for another key...
	owner.PutJSON(storagePath, bucket.form(obj{"secret_key": ""})).AssertOK()
	owner.PutJSON(storagePath, bucket.form(obj{"secret_key": "", "access_key": "other"})).AssertInvalid("secret_key")

	// The one from before is still on the server, until someone moves it...
	if got := shown(client); got.URL != "http://localhost:8000"+before {
		t.Fatalf("image: %+v", got)
	}
	owner.Get(storagePath).AssertProp("files.server", 1).AssertProp("files.bucket", 1)
	owner.PostJSON(storagePath+"/moves", nil).AssertOK().AssertProp("move.status", "waiting")
	must(t, client.Tick("move-files"))
	owner.Get(storagePath).AssertProp("move.status", "done").AssertProp("move.moved", 1).AssertProp("move.failed", 0).AssertProp("files.server", 0)
	if got := shown(client); got.URL != bucket.URL+"/cdn"+strings.TrimPrefix(before, "/storage") {
		t.Fatalf("image after the move: %+v", got)
	}

	// Another bucket needs the files first...
	empty := newBucket(t)
	owner.PutJSON(storagePath, empty.form(nil)).AssertInvalid("name")
	maps.Copy(empty.files, bucket.files)
	owner.PutJSON(storagePath, empty.form(nil)).AssertOK()

	// And everything can come back...
	must(t, client.Disk("public").Delete(client.Context(), strings.TrimPrefix(before, "/storage/")))
	owner.PutJSON(storagePath, obj{"uses_bucket": false}).AssertOK().AssertProp("uses_bucket", false).AssertProp("bucket.name", "shop")
	client.Get(before).AssertOK()
	owner.PostJSON(storagePath+"/moves", nil).AssertOK()
	must(t, client.Tick("move-files"))
	owner.Get(storagePath).AssertProp("files.bucket", 0).AssertProp("files.server", 2).AssertProp("move.moved", 2)
	client.Disk("public").AssertExists(strings.TrimPrefix(before, "/storage/"))
	if got := shown(client); got.URL != "http://localhost:8000"+before {
		t.Fatalf("image on the server again: %+v", got)
	}
}

func TestAnUploadFollowsASwitchToAnotherBucket(t *testing.T) {
	before, after := newBucket(t), newBucket(t)
	client := tests.New(t, laraveltest.FakeDisk("public", "local"), laraveltest.Env(before.settings()))
	ctx := client.Context()

	var problem error
	before.arrived = func() {
		problem = images.Save(ctx, true, images.Bucket{
			Name: "shop", Endpoint: after.URL, PathStyle: true, URL: after.URL + "/cdn", AccessKey: "key", SecretKey: "secret",
		})
	}
	sellWithImage(t, client, photo(t, 300, 300, 0))
	must(t, problem)

	got := shown(client)
	if name, there := strings.CutPrefix(got.URL, after.URL+"/cdn/"); !there || !slices.Contains(after.names(), name) {
		t.Fatalf("image: %+v, files: %v", got, after.names())
	}

	// A copy from before that upload misses it...
	copied := newBucket(t)
	maps.Copy(copied.files, before.files)
	for name := range copied.files {
		delete(copied.files, name)

		break
	}
	signIn(client, models.RoleOwner).PutJSON(storagePath, copied.form(nil)).AssertInvalid("name")
}

func TestABucketInEnvKeepsWorkingUntilTheAdminSaysOtherwise(t *testing.T) {
	const another = "in .env are for another bucket"
	bucket := newBucket(t)
	client := tests.New(t, laraveltest.FakeDisk("public"), laraveltest.Env(bucket.settings()))
	owner := signIn(client, models.RoleOwner)

	owner.Get(storagePath).AssertProp("uses_bucket", true).AssertProp("in_env", true).AssertProp("bucket.name", "shop").AssertProp("has_secret_key", true)
	address := sellWithImage(t, client, photo(t, 300, 300, 0))
	client.Command("storage:show").AssertSuccessful().AssertOutputMissing(another)

	// The secret in .env goes along, so nobody has to look it up...
	owner.PutJSON(storagePath, bucket.form(obj{"secret_key": ""})).AssertOK().AssertProp("in_env", false).AssertProp("uses_bucket", true)
	client.Command("storage:show").AssertSuccessful().AssertOutputMissing(another)

	// An older version would look in the wrong one, so ./slate rollback asks...
	second := newBucket(t)
	maps.Copy(second.files, bucket.files)
	owner.PutJSON(storagePath, second.form(nil)).AssertOK()
	client.Command("storage:show").AssertSuccessful().AssertOutputContains(another)
	owner.PutJSON(storagePath, bucket.form(nil)).AssertOK()

	owner.PutJSON(storagePath, obj{"uses_bucket": false}).AssertOK()
	files := bucket.names()
	upload(owner, photo(t, 200, 200, 1)).AssertCreated()
	if got := bucket.names(); !slices.Equal(got, files) {
		t.Fatalf("files: %v", got)
	}
	if got := shown(client); got.URL != bucket.URL+"/cdn"+strings.TrimPrefix(address, "/storage") {
		t.Fatalf("image: %+v", got)
	}
}

func TestAMoveSaysWhatWentWrong(t *testing.T) {
	bucket := newBucket(t)
	client := tests.New(t, laraveltest.FakeDisk("public", "local"))
	ctx := client.Context()
	owner := signIn(client, models.RoleOwner)

	owner.PostJSON(storagePath+"/moves", nil).AssertInvalid("storage")
	sellWithImage(t, client, photo(t, 300, 300, 0))
	owner.PutJSON(storagePath, bucket.form(nil)).AssertOK()

	must(t, model.Create(ctx, &models.StoredImage{Path: "products/gone.jpg", Disk: "public", Widths: db.NewJSON([]int{})}))
	owner.PostJSON(storagePath+"/moves", nil).AssertOK()
	must(t, client.Tick("move-files"))
	owner.Get(storagePath).AssertProp("move.status", "done").AssertProp("move.moved", 1).AssertProp("move.failed", 1).AssertProp("files.server", 1)

	bucket.private = true
	owner.PostJSON(storagePath+"/moves", nil).AssertOK()
	must(t, client.Tick("move-files"))
	res := owner.Get(storagePath).AssertProp("move.status", "done").AssertProp("move.moved", 0)
	if problem := res.Prop[string]("move.problem"); !strings.Contains(problem, "public address") {
		t.Fatalf("problem: %v", problem)
	}

	// A paused copy can't touch the real store's bucket...
	bucket.private = false
	must(t, pause.Start(ctx))
	owner.PutJSON(storagePath, bucket.form(nil)).AssertInvalid("storage")
	if disk := images.CurrentDisk(ctx); disk != "public" {
		t.Fatalf("new images go to %s", disk)
	}
}
