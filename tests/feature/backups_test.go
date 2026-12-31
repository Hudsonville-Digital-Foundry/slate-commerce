package feature_test

import (
	"bytes"
	"errors"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/alerts"
	"github.com/hudsonville-digital-foundry/slate-commerce/backups"
	"github.com/hudsonville-digital-foundry/slate-commerce/mails"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/pause"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

const backupsPath = "/admin/backups"

// place is what an owner fills in to copy backups to the bucket.
func (b *fakeBucket) place(changes obj) obj {
	form := obj{"name": "shop", "endpoint": b.URL, "path_style": true, "region": "auto", "access_key": "key", "secret_key": "secret", "folder": "", "keep": nil}
	maps.Copy(form, changes)

	return form
}

func plan(changes obj) obj {
	form := obj{"enabled": true, "every_hours": 24, "hour": 2, "time_zone": "America/Detroit", "keep": 7}
	maps.Copy(form, changes)

	return form
}

// takes the request that Slate left, like cron does.
func (s *server) takes(t *testing.T, want string) {
	t.Helper()
	s.wantRequest(t, want)
	must(t, os.Remove(filepath.Join(s.folder, "requests", "request")))
}

// backsUp does what deploy/slate does, and returns what went wrong with copies.
func (s *server) backsUp(t *testing.T, name string, others ...string) (failed []error) {
	t.Helper()

	contents := []byte("the backup " + name)
	ids, err := backups.Record(s.Context(), name, int64(len(contents)), others)
	must(t, err)

	for _, id := range ids {
		if err := backups.Copy(s.Context(), name, id, bytes.NewReader(contents)); err != nil {
			failed = append(failed, err)
		}
	}

	return failed
}

func TestOwnersChooseWhenBackupsAreMade(t *testing.T) {
	s := newServer(t, "v0.2.0")
	s.says(t, "ADMIN=on")
	s.owner.Get(backupsPath).AssertOK().AssertInertia("Admin/Backups").AssertProp("plan.enabled", false).AssertProp("listens", true)

	for field, value := range map[string]any{"time_zone": "Nowhere", "every_hours": 5, "hour": 24, "keep": 0} {
		s.owner.PutJSON(backupsPath+"/plan", plan(obj{field: value})).AssertInvalid(field)
	}
	signIn(s.NewBrowser(), models.RoleManager).PutJSON(backupsPath+"/plan", plan(nil)).AssertForbidden()

	zone, err := time.LoadLocation("America/Detroit")
	must(t, err)
	s.TravelTo(time.Date(2027, 3, 1, 1, 30, 0, 0, zone))
	s.owner.PutJSON(backupsPath+"/plan", plan(nil)).AssertOK()
	must(t, s.Tick("backups"))
	s.wantRequest(t, "")

	s.Travel(31 * time.Minute)
	must(t, s.Tick("backups"))
	s.takes(t, "backup 7")
	must(t, s.Tick("backups"))
	s.wantRequest(t, "")

	s.Travel(24 * time.Hour)
	must(t, s.Tick("backups"))
	s.takes(t, "backup 7")

	// Every six hours, from 2 on...
	s.owner.PutJSON(backupsPath+"/plan", plan(obj{"every_hours": 6})).AssertOK()
	next := s.owner.Get(backupsPath).Prop[time.Time]("plan.next_at")
	if want := time.Date(2027, 3, 2, 8, 0, 0, 0, zone); !next.Equal(want) {
		t.Fatalf("next at %s, want %s", next, want)
	}

	s.owner.PutJSON(backupsPath+"/plan", plan(obj{"enabled": false})).AssertOK()
	s.Travel(48 * time.Hour)
	must(t, s.Tick("backups"))
	s.wantRequest(t, "")
}

func TestABackupWaitsForAnUpdate(t *testing.T) {
	s := newServer(t, "v0.2.0")
	s.says(t, "ADMIN=on", "FROM=v0.2.0", "TO=v0.3.0", "STATE=saving")
	s.owner.PutJSON(backupsPath+"/plan", plan(nil)).AssertOK()
	s.Travel(25 * time.Hour)
	s.touch(t)
	must(t, s.Tick("backups"))
	s.wantRequest(t, "")
	s.owner.PostJSON(backupsPath, nil).AssertInvalid("backup")

	s.says(t, "ADMIN=on", "STATE=done")
	must(t, s.Tick("backups"))
	s.wantRequest(t, "backup 7")
}

// touch lets the server say something at the time that the test pretends it is.
func (s *server) touch(t *testing.T) {
	t.Helper()
	now := s.Now()
	for _, name := range []string{"status/status", "requests/request"} {
		if err := os.Chtimes(filepath.Join(s.folder, name), now, now); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

func TestOwnersMakeABackupNow(t *testing.T) {
	s := newServer(t, "v0.2.0", "v0.3.0")
	s.owner.PostJSON(backupsPath, nil).AssertInvalid("backup")

	s.says(t, "ADMIN=on")
	signIn(s.NewBrowser(), models.RoleManager).PostJSON(backupsPath, nil).AssertForbidden()
	s.owner.PostJSON(backupsPath, nil).AssertOK()
	s.wantRequest(t, "backup 14")
	s.owner.Get(backupsPath).AssertProp("state.backup.state", "waiting")
	s.owner.PostJSON(backupsPath, nil).AssertInvalid("backup")
	s.takes(t, "backup 14")

	s.says(t, "ADMIN=on", "BACKUP_STATE=saving")
	s.owner.PostJSON(backupsPath, nil).AssertInvalid("backup")

	// An update that someone asks for meanwhile waits its turn, and isn't replaced...
	s.owner.PostJSON("/admin/updates", obj{"version": "v0.3.0"})
	s.Travel(10 * time.Minute)
	s.owner.Get("/admin/updates").AssertProp("server.update.state", "waiting").AssertProp("server.update.stuck", false)
	s.takes(t, "update v0.3.0")

	s.Travel(4 * time.Hour)
	s.owner.Get(backupsPath).AssertProp("state.backup.stuck", true)
	s.owner.PostJSON(backupsPath, nil).AssertOK()
}

func TestBackupsAreCopiedToABucket(t *testing.T) {
	bucket := newBucket(t)
	s := newServer(t, "v0.2.0")
	s.says(t, "ADMIN=on")
	add := func(changes obj) *webtest.Response {
		return s.owner.PostJSON(backupsPath+"/places", bucket.place(changes))
	}

	s.owner.Get(backupsPath).AssertPropCount("places", 0)
	for field, value := range map[string]any{"name": "", "endpoint": "nowhere", "secret_key": "", "folder": "../other", "keep": 0} {
		add(obj{field: value}).AssertInvalid(field)
	}
	add(obj{"access_key": "wrong"}).AssertInvalid("place")
	add(nil).AssertOK().AssertProp("places.0.name", "shop").AssertDontSee("secret\"")
	add(nil).AssertInvalid("name")
	add(obj{"folder": "/weekly/", "keep": 2}).AssertOK().AssertProp("places.1.folder", "weekly")
	if got := bucket.names(); len(got) != 0 {
		t.Fatalf("the check left %v", got)
	}
	if row, err := db.SelectOne[string](s.Context(), "select settings from backup_places limit 1"); err != nil || strings.Contains(row, "shop") {
		t.Fatalf("the settings aren't encrypted: %v %v", row, err)
	}

	names := []string{"slate-20270101-020000.tar.gz", "slate-20270102-020000.tar.gz", "slate-20270103-020000.tar.gz"}
	bucket.files["weekly/slate-20200101-020000.tar.gz"] = []byte("someone else's")
	for i, name := range names {
		if failed := s.backsUp(t, name, names[max(0, i-1):i+1]...); len(failed) > 0 {
			t.Fatal(failed)
		}
		s.Travel(24 * time.Hour)
	}

	want := []string{names[0], names[1], names[2], "weekly/slate-20200101-020000.tar.gz", "weekly/" + names[1], "weekly/" + names[2]}
	if got := bucket.names(); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := string(bucket.files[names[2]]); got != "the backup "+names[2] {
		t.Fatalf("got %q", got)
	}

	s.owner.Get(backupsPath).AssertPropCount("backups", 3).AssertProp("backups.0.name", names[2]).AssertProp("backups.0.on_server", true).
		AssertProp("backups.2.on_server", false).AssertProp("state.trouble", "").AssertProp("state.safe", true)

	// An empty secret keeps the one that Slate has, and removing a place leaves what is in it...
	id := text(int64(s.owner.Get(backupsPath).Prop[float64]("places.0.id")))
	s.owner.PutJSON(backupsPath+"/places/"+id, bucket.place(obj{"secret_key": "", "keep": 5})).AssertOK().AssertProp("places.0.keep", 5)
	s.owner.DeleteJSON(backupsPath + "/places/" + id)
	s.owner.Get(backupsPath).AssertPropCount("places", 1)
	if got := bucket.names(); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestBackupsNeverGoWhereAnyoneCanReadThem(t *testing.T) {
	bucket := newBucket(t)
	owner := signIn(tests.New(t), models.RoleOwner)
	owner.Get(backupsPath).AssertProp("installed", false)

	bucket.open = true
	owner.PostJSON(backupsPath+"/places", bucket.place(nil)).AssertInvalid("name")
	bucket.open = false

	owner.PostJSON(backupsPath+"/places", bucket.place(nil)).AssertOK()
	owner.PutJSON(storagePath, bucket.form(nil)).AssertInvalid("name")
	owner.DeleteJSON(backupsPath + "/places/" + text(int64(owner.Get(backupsPath).Prop[float64]("places.0.id"))))

	owner.PutJSON(storagePath, bucket.form(nil)).AssertOK()
	owner.PostJSON(backupsPath+"/places", bucket.place(nil)).AssertInvalid("name")
}

func TestAKeyThatCanOnlyAddFilesWorks(t *testing.T) {
	bucket := newBucket(t)
	bucket.refuse = http.MethodDelete
	s := newServer(t, "v0.2.0")

	s.owner.PostJSON(backupsPath+"/places", bucket.place(obj{"keep": 3})).AssertInvalid("keep")
	s.owner.PostJSON(backupsPath+"/places", bucket.place(nil)).AssertOK()
}

func TestAFileThatWasCutOffIsNoBackup(t *testing.T) {
	bucket := newBucket(t)
	s := newServer(t, "v0.2.0")
	s.owner.PostJSON(backupsPath+"/places", bucket.place(nil)).AssertOK()

	ids, err := backups.Record(s.Context(), "slate-1.tar.gz", 100, nil)
	must(t, err)
	if err := backups.Copy(s.Context(), "slate-1.tar.gz", ids[0], strings.NewReader("only a part")); err == nil {
		t.Fatal("it counts as a backup")
	}
	if got := bucket.names(); len(got) != 0 {
		t.Fatalf("files: %v", got)
	}
	s.owner.Get(backupsPath).AssertProp("backups.0.copies.0.status", models.CopyFailed).AssertProp("state.safe", false)
}

func TestStaffHearOnceWhenBackupsGoWrong(t *testing.T) {
	bucket := newBucket(t)
	s := newServer(t, "v0.2.0")
	// Late in the evening, the next backup would come due halfway...
	s.TravelTo(time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC))
	s.says(t, "ADMIN=on")
	sent := mailtest.New(s.Client)
	robin := colleague(s.Client, models.RoleOwner, alerts.Backups)
	colleague(s.Client, models.RoleManager, alerts.Backups)
	colleague(s.Client, models.RoleOwner, alerts.Orders)
	s.owner.PostJSON(backupsPath+"/places", bucket.place(nil)).AssertOK()
	s.owner.PutJSON(backupsPath+"/plan", plan(nil)).AssertOK()
	work := func() {
		t.Helper()
		must(t, s.Tick("backups"))
		deliverEvents(t, s.Client)
	}

	// Cron takes the request, and nothing comes of it...
	s.Travel(24 * time.Hour)
	work()
	s.takes(t, "backup 7")
	s.Travel(2 * time.Hour)
	work()
	sent.AssertNothingSent()
	s.Travel(2 * time.Hour)
	work()
	work()
	sent.AssertSentTimes[mails.Alert](2)
	sent.AssertSent(func(m mails.Alert, e *mail.Email) bool {
		return e.HasTo(robin.Email) && strings.Contains(m.Text, "didn't make the last backup") && strings.HasSuffix(m.URL, backupsPath)
	})
	if trouble := s.owner.Get("/admin").Prop[string]("backup_trouble"); trouble == "" {
		t.Fatal("Home doesn't say so")
	}

	if failed := s.backsUp(t, "slate-1.tar.gz"); len(failed) > 0 {
		t.Fatal(failed)
	}
	work()
	s.owner.Get("/admin").AssertProp("backup_trouble", "")
	sent.AssertSentTimes[mails.Alert](2)

	bucket.refuse = http.MethodPut
	if failed := s.backsUp(t, "slate-2.tar.gz"); len(failed) != 1 {
		t.Fatalf("got %v", failed)
	}
	work()
	work()
	sent.AssertSentTimes[mails.Alert](4)
	sent.AssertSent(func(m mails.Alert, _ *mail.Email) bool { return strings.Contains(m.Text, "couldn't be copied to shop") })
}

func TestASetUpIsReadyOnceABackupIsSomewhereElse(t *testing.T) {
	bucket := newBucket(t)
	s := newServer(t, "v0.2.0")
	s.says(t, "ADMIN=on")
	ready := func() bool { return steps(t, s.owner)["backups"].Done }

	s.owner.Get("/admin/setup/backups").AssertOK().AssertProp("plan.keep", 14)
	s.owner.PutJSON(backupsPath+"/plan", plan(nil)).AssertOK()
	s.backsUp(t, "slate-1.tar.gz")
	if ready() {
		t.Fatal("a backup on the same server counts")
	}

	s.owner.PostJSON(backupsPath+"/places", bucket.place(nil)).AssertOK()
	if ready() {
		t.Fatal("a place without a backup counts")
	}
	s.backsUp(t, "slate-2.tar.gz")
	if !ready() {
		t.Fatal("a backup in a bucket doesn't count")
	}

	place := backupsPath + "/places/" + text(int64(s.owner.Get(backupsPath).Prop[float64]("places.0.id")))
	s.owner.PutJSON(place, bucket.place(obj{"keep": 9})).AssertOK()
	if !ready() {
		t.Fatal("keeping fewer copies forgets the ones that are there")
	}
	s.owner.PutJSON(place, bucket.place(obj{"folder": "elsewhere"})).AssertOK()
	if ready() {
		t.Fatal("a copy in the old place counts for the new one")
	}
}

func TestAPausedCopyLeavesTheRealStoresBackupsAlone(t *testing.T) {
	bucket := newBucket(t)
	s := newServer(t, "v0.2.0")
	s.says(t, "ADMIN=on")
	s.owner.PostJSON(backupsPath+"/places", bucket.place(obj{"keep": 1})).AssertOK()
	s.owner.PutJSON(backupsPath+"/plan", plan(nil)).AssertOK()
	s.backsUp(t, "slate-1.tar.gz")
	places, err := backups.Places(s.Context())
	must(t, err)

	must(t, pause.Start(s.Context()))
	t.Cleanup(func() { _ = pause.End(s.Context()) })
	s.Travel(25 * time.Hour)
	must(t, s.Tick("backups"))
	s.wantRequest(t, "")
	s.backsUp(t, "slate-2.tar.gz")
	if err := backups.Copy(s.Context(), "slate-2.tar.gz", places[0].ID, strings.NewReader("")); err == nil {
		t.Fatal("it copied a backup")
	}
	if got := bucket.names(); !slices.Equal(got, []string{"slate-1.tar.gz"}) {
		t.Fatalf("files: %v", got)
	}
}

func TestStaffHearAboutABackupMadeByHand(t *testing.T) {
	bucket := newBucket(t)
	s := newServer(t, "v0.2.0")
	s.says(t, "ADMIN=on")
	sent := mailtest.New(s.Client)
	robin := colleague(s.Client, models.RoleOwner, alerts.Backups)
	s.owner.PostJSON(backupsPath+"/places", bucket.place(nil)).AssertOK()

	bucket.refuse = http.MethodPut
	if failed := s.backsUp(t, "slate-1.tar.gz"); len(failed) != 1 {
		t.Fatalf("got %v", failed)
	}
	must(t, s.Tick("backups"))
	must(t, s.Tick("backups"))
	deliverEvents(t, s.Client)
	sent.AssertSent(func(m mails.Alert, e *mail.Email) bool {
		return e.HasTo(robin.Email) && strings.Contains(m.Text, "couldn't be copied to shop")
	})
	s.owner.Get(backupsPath).AssertProp("plan.enabled", false).AssertProp("plan.keep", 14)
	s.wantRequest(t, "")
}

// interrupted does something else once someone starts to read.
type interrupted struct {
	*strings.Reader
	do func()
}

func (i *interrupted) Read(p []byte) (int, error) {
	if i.do != nil {
		i.do()
		i.do = nil
	}

	return i.Reader.Read(p)
}

func TestACopyOnItsWayDoesntCountForWhereAPlaceMoved(t *testing.T) {
	bucket := newBucket(t)
	s := newServer(t, "v0.2.0")
	s.owner.PostJSON(backupsPath+"/places", bucket.place(nil)).AssertOK()
	id := text(int64(s.owner.Get(backupsPath).Prop[float64]("places.0.id")))

	ids, err := backups.Record(s.Context(), "slate-1.tar.gz", 6, nil)
	must(t, err)
	must(t, backups.Copy(s.Context(), "slate-1.tar.gz", ids[0], &interrupted{strings.NewReader("backup"), func() {
		s.owner.PutJSON(backupsPath+"/places/"+id, bucket.place(obj{"folder": "elsewhere"})).AssertOK()
	}}))

	s.owner.Get(backupsPath).AssertPropCount("backups.0.copies", 0).AssertProp("state.safe", false)
}

func TestAnOlderBackupThatArrivesLastDoesntPushOutANewerOne(t *testing.T) {
	bucket := newBucket(t)
	s := newServer(t, "v0.2.0")
	s.owner.PostJSON(backupsPath+"/places", bucket.place(obj{"keep": 1})).AssertOK()

	ids, err := backups.Record(s.Context(), "slate-1.tar.gz", 6, nil)
	must(t, err)
	must(t, backups.Copy(s.Context(), "slate-1.tar.gz", ids[0], &interrupted{strings.NewReader("backup"), func() {
		s.Travel(time.Minute)
		s.backsUp(t, "slate-2.tar.gz", "slate-1.tar.gz")
	}}))

	if got := bucket.names(); !slices.Equal(got, []string{"slate-2.tar.gz"}) {
		t.Fatalf("got %v", got)
	}
	s.owner.Get(backupsPath).AssertProp("state.safe", true).AssertProp("backups.1.copies.0.status", models.CopyDeleted)
}

func TestACopyOnItsWayDeletesNothingWhereAPlaceMoved(t *testing.T) {
	bucket := newBucket(t)
	s := newServer(t, "v0.2.0")
	s.owner.PostJSON(backupsPath+"/places", bucket.place(obj{"keep": 1})).AssertOK()
	id := text(int64(s.owner.Get(backupsPath).Prop[float64]("places.0.id")))

	ids, err := backups.Record(s.Context(), "slate-1.tar.gz", 6, nil)
	must(t, err)
	must(t, backups.Copy(s.Context(), "slate-1.tar.gz", ids[0], &interrupted{strings.NewReader("backup"), func() {
		s.owner.PutJSON(backupsPath+"/places/"+id, bucket.place(obj{"folder": "elsewhere", "keep": 5})).AssertOK()
		for _, name := range []string{"slate-2.tar.gz", "slate-3.tar.gz"} {
			s.Travel(time.Minute)
			s.backsUp(t, name)
		}
	}}))

	s.owner.Get(backupsPath).AssertProp("state.safe", true).AssertProp("backups.0.copies.0.status", models.CopyDone).
		AssertProp("backups.1.copies.0.status", models.CopyDone)
}

func TestStaffHearAboutMissingBackupsOnAFrequentSchedule(t *testing.T) {
	s := newServer(t, "v0.2.0")
	s.says(t, "ADMIN=on")
	sent := mailtest.New(s.Client)
	colleague(s.Client, models.RoleOwner, alerts.Backups)
	s.owner.PutJSON(backupsPath+"/plan", plan(obj{"every_hours": 3})).AssertOK()

	for range 3 {
		s.TravelTo(s.owner.Get(backupsPath).Prop[time.Time]("plan.next_at"))
		must(t, s.Tick("backups"))
		s.takes(t, "backup 7")
		s.Travel(time.Minute)
		must(t, s.Tick("backups"))
	}
	// Once to each of the two owners...
	deliverEvents(t, s.Client)
	sent.AssertSentTimes[mails.Alert](2)

	s.backsUp(t, "slate-1.tar.gz")
	must(t, s.Tick("backups"))
	s.owner.Get("/admin").AssertProp("backup_trouble", "")
}

func TestWhatWasDeletedStaysNotedWhenABucketRefusesTheRest(t *testing.T) {
	bucket := newBucket(t)
	s := newServer(t, "v0.2.0")
	s.owner.PostJSON(backupsPath+"/places", bucket.place(nil)).AssertOK()
	for _, name := range []string{"slate-1.tar.gz", "slate-2.tar.gz"} {
		s.backsUp(t, name)
		s.Travel(time.Minute)
	}

	id := text(int64(s.owner.Get(backupsPath).Prop[float64]("places.0.id")))
	s.owner.PutJSON(backupsPath+"/places/"+id, bucket.place(obj{"keep": 1})).AssertOK()
	bucket.locked = "slate-1.tar.gz"
	s.backsUp(t, "slate-3.tar.gz")

	page := s.owner.Get(backupsPath).AssertProp("backups.0.copies.0.status", models.CopyDone).
		AssertProp("backups.1.copies.0.status", models.CopyDeleted).AssertProp("backups.2.copies.0.status", models.CopyDone)
	if problem := page.Prop[string]("backups.0.copies.0.problem"); !strings.Contains(problem, "couldn't delete older ones") {
		t.Fatalf("got %q", problem)
	}
}

func TestACopyOnlyOpensWithTheRecoveryKey(t *testing.T) {
	bucket := newBucket(t)
	s := newServer(t, "v0.2.0")
	s.says(t, "ADMIN=on")

	s.owner.Get(backupsPath).AssertProp("state.has_key", false)
	s.owner.PostJSON(backupsPath+"/places", bucket.place(obj{"encrypted": true, "keep": 1})).AssertOK()
	s.backsUp(t, "slate-1.tar.gz")
	s.backsUp(t, "slate-2.tar.gz")
	if got := bucket.names(); !slices.Equal(got, []string{"slate-2.tar.gz.age"}) {
		t.Fatalf("got %v", got)
	}
	secret := bucket.files["slate-2.tar.gz.age"]
	if bytes.Contains(secret, []byte("the backup")) {
		t.Fatal("the copy isn't encrypted")
	}

	s.owner.Get(backupsPath).AssertProp("state.unsaved", true).AssertProp("state.safe", false)
	s.owner.Get("/admin").AssertProp("unsaved_backup_key", true)
	key := s.owner.GetJSON(backupsPath+"/key").AssertOK().AssertHeader("Cache-Control", "no-store").JSON[map[string]string]()["key"]
	s.owner.Get(backupsPath).AssertDontSee(key)
	s.owner.Put(backupsPath+"/key", nil)
	s.owner.Get(backupsPath).AssertProp("state.unsaved", false).AssertProp("state.safe", true)

	open := func(key string, copied []byte) (string, error) {
		opened := bytes.Buffer{}
		err := backups.Open(&opened, io.MultiReader(strings.NewReader(key+"\n"), bytes.NewReader(copied)))

		return opened.String(), err
	}
	for _, typed := range []string{key, strings.ToLower(strings.ReplaceAll(key, "-", " ")) + "\r"} {
		if got, err := open(typed, secret); err != nil || got != "the backup slate-2.tar.gz" {
			t.Fatalf("%q opened %q: %v", typed, got, err)
		}
	}
	for _, typed := range []string{"", "ABCDE-ABCDE-ABCDE-ABCDE-ABCDE"} {
		if _, err := open(typed, secret); !errors.Is(err, backups.ErrWrongKey) {
			t.Fatalf("%q: %v", typed, err)
		}
	}
	if _, err := open(key, secret[:len(secret)-1]); err == nil {
		t.Fatal("a copy that was cut off opened")
	}

	// Copies from before the change keep their names, so Slate still finds them...
	id := text(int64(s.owner.Get(backupsPath).Prop[float64]("places.0.id")))
	s.owner.PutJSON(backupsPath+"/places/"+id, bucket.place(obj{"encrypted": false, "keep": 1})).AssertOK()
	s.backsUp(t, "slate-3.tar.gz")
	if got := bucket.names(); !slices.Equal(got, []string{"slate-3.tar.gz"}) {
		t.Fatalf("got %v", got)
	}

	// Files that Slate left in a bucket still need the key...
	s.owner.DeleteJSON(backupsPath + "/places/" + id)
	s.owner.Get(backupsPath).AssertPropCount("places", 0).AssertProp("state.has_key", true)
}
