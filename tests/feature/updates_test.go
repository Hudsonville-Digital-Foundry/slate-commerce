package feature_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
)

// server stands in for deploy/slate, which shares a folder with Slate.
type server struct {
	*laraveltest.Client
	folder string
	owner  *laraveltest.Client
}

func newServer(t *testing.T, version string, releases ...string) *server {
	s := &server{folder: t.TempDir()}
	for _, name := range []string{"status", "requests"} {
		must(t, os.Mkdir(filepath.Join(s.folder, name), 0o755))
	}

	s.Client = tests.New(t, laraveltest.Env(map[string]string{"SLATE_VERSION": version, "SLATE_UPDATER": s.folder}))

	published := make([]obj, len(releases))
	for i, release := range releases {
		published[i] = obj{"tag_name": release, "html_url": "https://github.com/" + release, "published_at": "2027-01-02T03:04:05Z", "draft": false}
	}
	httpclienttest.New(s.Client).Respond("api.github.com/*", httpclienttest.JSON(published))
	must(t, s.Tick("look-for-updates"))

	s.owner = signIn(s.Client, models.RoleOwner)

	return s
}

func (s *server) says(t *testing.T, lines ...string) {
	t.Helper()
	must(t, os.WriteFile(filepath.Join(s.folder, "status", "status"), []byte(strings.Join(lines, "\n")+"\n"), 0o644))
}

func (s *server) wantRequest(t *testing.T, want string) {
	t.Helper()

	got, _ := os.ReadFile(filepath.Join(s.folder, "requests", "request"))
	if strings.TrimSpace(string(got)) != want {
		t.Fatalf("got request %q, want %q", got, want)
	}
}

func TestOwnersHearAboutNewerVersions(t *testing.T) {
	for _, test := range []struct {
		version  string
		releases []string
		newer    any
		closes   bool
	}{
		{"v0.2.0", []string{"v0.10.0", "v0.9.0", "v0.11.0-beta.1"}, "v0.10.0", false},
		{"v0.2.0", []string{"v1.0.0"}, "v1.0.0", true},
		{"v0.2.0", []string{"v0.2.0", "v0.1.0", "nightly"}, nil, false},
		{"v0.1.0-beta.4", []string{"v0.1.0-beta.10", "v0.1.0-beta.9"}, "v0.1.0-beta.10", true},
		{"v0.1.0-beta.4", []string{"v0.1.0", "v0.1.0-beta.10"}, "v0.1.0", true},
	} {
		t.Run(test.version+" to "+test.releases[0], func(t *testing.T) {
			s := newServer(t, test.version, test.releases...)

			page := s.owner.Get("/admin/updates").AssertInertia("Admin/Updates").AssertProp("version", test.version).AssertProp("closes", test.closes)
			home := s.owner.Get("/admin")
			if test.newer == nil {
				page.AssertProp("newer", nil)
				home.AssertProp("newer", nil)
			} else {
				page.AssertProp("newer.tag_name", test.newer)
				home.AssertProp("newer.tag_name", test.newer)
			}
		})
	}
}

func TestOwnersInstallAVersion(t *testing.T) {
	s := newServer(t, "v0.2.0", "v0.3.0")
	install := func(version string) *webtest.Response {
		return s.owner.PostJSON("/admin/updates", obj{"version": version})
	}

	// Nobody on the server does what the admin asks...
	install("v0.3.0").AssertInvalid("update")
	s.says(t, "ADMIN=off")
	install("v0.3.0").AssertInvalid("update")
	s.wantRequest(t, "")

	s.says(t, "ADMIN=on", "AUTOMATIC=on")
	install("v0.2.5").AssertInvalid("update")
	signIn(s.Client, models.RoleManager).PostJSON("/admin/updates", obj{"version": "v0.3.0"}).AssertForbidden()
	s.wantRequest(t, "")

	s.owner = signIn(s.Client, models.RoleOwner)
	install("v0.3.0")
	s.wantRequest(t, "update v0.3.0")
	s.owner.Get("/admin/updates").AssertProp("server.update.state", "waiting").AssertProp("server.update.stuck", false)
	install("v0.3.0").AssertInvalid("update")

	s.Travel(4 * time.Minute)
	s.owner.Get("/admin/updates").AssertProp("server.update.stuck", true)

	must(t, os.Remove(filepath.Join(s.folder, "requests", "request")))
	s.TravelBack()
	s.says(t, "ADMIN=on", "FROM=v0.2.0", "TO=v0.3.0", "MESSAGE=", "STATE=saving")
	s.owner.Get("/admin/updates/progress").AssertOK().AssertJSONPath("update.state", "saving")
	install("v0.3.0").AssertInvalid("update")

	s.says(t, "ADMIN=on", "FROM=v0.2.0", "TO=v0.3.0", "MESSAGE=It failed.", "STATE=failed")
	s.owner.Get("/admin/updates").AssertProp("server.update.message", "It failed.")
	install("v0.3.0")
	s.wantRequest(t, "update v0.3.0")
}

func TestOwnersTurnAutomaticUpdatesOff(t *testing.T) {
	s := newServer(t, "v0.2.0")
	s.says(t, "ADMIN=on", "AUTOMATIC=on")

	s.owner.Get("/admin/updates").AssertProp("server.automatic", true)
	s.owner.PutJSON("/admin/updates", obj{"automatic": false}).AssertRedirect("/admin/updates")
	s.wantRequest(t, "updates off")
	s.owner.Get("/admin/updates").AssertProp("server.automatic", false)
}

func TestACopyWithoutAReleaseNeverLooksForUpdates(t *testing.T) {
	client := tests.New(t)
	fake := httpclienttest.New(client)

	signIn(client, models.RoleOwner).Get("/admin/updates").AssertInertia("Admin/Updates").
		AssertProp("version", "").AssertProp("server.installed", false)
	fake.AssertNothingSent()
}
