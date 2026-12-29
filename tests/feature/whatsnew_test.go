package feature_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"golang.org/x/mod/semver"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/database/factories"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/tests"
	"github.com/hudsonville-digital-foundry/slate-commerce/whatsnew"
)

const newsPath = "/admin/whats-new"

func running(t *testing.T, version string) *laraveltest.Client {
	return tests.New(t, laraveltest.Env(map[string]string{"SLATE_VERSION": version, "UPDATE_CHECK": "false"}))
}

// lastSaw signs in someone who closed the news of a version, or never signed in before.
func lastSaw(client *laraveltest.Client, role, version string) (*laraveltest.Client, models.User) {
	user := client.Create(factories.User, func(u *models.User) {
		u.Role = role
		if version != "" {
			u.NewsSeen = &version
		}
	})

	return client.ActingAs(&user), user
}

func unseen(who *laraveltest.Client, path string) []whatsnew.Release {
	return who.Get(path).AssertOK().Prop[[]whatsnew.Release]("news.releases")
}

func wantReleases(t *testing.T, got []whatsnew.Release, want ...string) {
	t.Helper()

	versions := []string{}
	for _, release := range got {
		versions = append(versions, release.Version)
	}
	if !slices.Equal(versions, want) {
		t.Fatalf("got news of %v, want %v", versions, want)
	}
}

func newsTitles(releases []whatsnew.Release) []string {
	var all []string
	for _, release := range releases {
		for _, note := range release.Notes {
			all = append(all, note.Title)
		}
	}

	return all
}

func TestStaffSeeEverythingSinceTheyLastLooked(t *testing.T) {
	for _, test := range []struct {
		name, version, seen string
		want                []string
	}{
		{"one update", "v0.1.0-beta.8", "v0.1.0-beta.7", []string{"v0.1.0-beta.8"}},
		{"several updates at once", "v0.1.0-beta.8", "v0.1.0-beta.5", []string{"v0.1.0-beta.8", "v0.1.0-beta.7", "v0.1.0-beta.6"}},
		{"beta.10 comes after beta.9", "v0.1.0-beta.10", "v0.1.0-beta.9", []string{"v0.1.0-beta.10"}},
		{"no update", "v0.1.0-beta.8", "v0.1.0-beta.8", []string{}},
		{"a rollback", "v0.1.0-beta.7", "v0.1.0-beta.8", []string{}},
		{"someone new", "v0.1.0-beta.8", "", []string{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := running(t, test.version)
			owner, _ := lastSaw(client, models.RoleOwner, test.seen)

			wantReleases(t, unseen(owner, "/admin"), test.want...)
		})
	}
}

func TestNewsStaysUntilSomeoneClosesIt(t *testing.T) {
	client := running(t, "v0.1.0-beta.8")
	_, user := lastSaw(client, models.RoleOwner, "v0.1.0-beta.6")
	colleague, _ := lastSaw(client, models.RoleOwner, "v0.1.0-beta.6")
	// ActingAs would keep what they saw before...
	owner := client.WithoutRedirects()
	owner.PostJSON("/login", obj{"email": user.Email, "password": "password"}).AssertRedirect("/admin")

	wantReleases(t, unseen(owner, "/admin/orders"), "v0.1.0-beta.8", "v0.1.0-beta.7")
	wantReleases(t, unseen(owner, "/admin/orders"), "v0.1.0-beta.8", "v0.1.0-beta.7")

	// A page from the version before may still be open during an update...
	owner.PutJSON("/admin/tour", obj{"action": "dismiss", "version": "v0.1.0-beta.7"}).AssertOK()
	wantReleases(t, unseen(owner, "/admin/orders"), "v0.1.0-beta.8")

	for _, unknown := range []string{"v0.1.0-beta.9", "nonsense", ""} {
		owner.PutJSON("/admin/tour", obj{"action": "dismiss", "version": unknown}).AssertOK()
		wantReleases(t, unseen(owner, "/admin/orders"), "v0.1.0-beta.8")
	}

	owner.PutJSON("/admin/tour", obj{"action": "dismiss", "version": "v0.1.0-beta.8"}).AssertOK()
	wantReleases(t, unseen(owner, "/admin/orders"))

	owner.PutJSON("/admin/tour", obj{"action": "dismiss", "version": "v0.1.0-beta.7"}).AssertOK()
	wantReleases(t, unseen(owner, "/admin/orders"))
	wantReleases(t, unseen(colleague, "/admin/orders"), "v0.1.0-beta.8", "v0.1.0-beta.7")
}

func TestTheNewsOfSomeoneNewStartsWhenTheySignIn(t *testing.T) {
	client := running(t, "v0.1.0-beta.8")
	user := client.Create(factories.User, func(u *models.User) { u.Role = models.RoleManager })

	client.WithoutRedirects().PostJSON("/login", obj{"email": user.Email, "password": "password"}).AssertRedirect("/admin")

	found, err := model.Find[models.User](client.Context(), user.ID)
	must(t, err)
	if found.NewsSeen == nil || *found.NewsSeen != "v0.1.0-beta.8" {
		t.Fatalf("got %v, want the version that runs", found.NewsSeen)
	}
}

func TestSigningInKeepsTheNewsOfSomeoneWhoWasAway(t *testing.T) {
	client := running(t, "v0.1.0-beta.8")
	seen := "v0.1.0-beta.6"
	user := client.Create(factories.User, func(u *models.User) { u.Role, u.NewsSeen = models.RoleOwner, &seen })

	client.WithoutRedirects().PostJSON("/login", obj{"email": user.Email, "password": "password"}).AssertRedirect("/admin")

	wantReleases(t, unseen(client, "/admin"), "v0.1.0-beta.8", "v0.1.0-beta.7")
}

func TestStaffOnlyGetNewsAboutWhatTheyCanUse(t *testing.T) {
	client := running(t, "v0.1.0-beta.9")
	news := func(who *laraveltest.Client) []string {
		return newsTitles(who.Get(newsPath).AssertOK().Prop[[]whatsnew.Release]("releases"))
	}
	owner, _ := lastSaw(client, models.RoleOwner, "")
	manager, _ := lastSaw(client, models.RoleManager, "")
	packer, _ := lastSaw(client, models.RoleFulfillment, "")

	want := func(who string, got []string, title string, sees bool) {
		t.Helper()
		if slices.Contains(got, title) != sees {
			t.Errorf("%s sees %q: %v, want %v", who, title, !sees, sees)
		}
	}

	want("an owner", news(owner), "Make your own staff roles", true)
	want("a manager", news(manager), "Make your own staff roles", false)
	want("a manager", news(manager), "Make variants from options", true)
	want("fulfillment", news(packer), "Make variants from options", false)
	want("fulfillment", news(packer), "A second step when you sign in", true)

	// Owners can switch the module on, so it's news to them either way...
	want("an owner without singles", news(owner), "Scan cards with a camera", true)
	want("a manager without singles", news(manager), "Scan cards with a camera", false)
	enable(t, client.Context(), "singles", nil)
	want("a manager with singles", news(manager), "Scan cards with a camera", true)
}

func TestStaffReadOldNewsAgain(t *testing.T) {
	client := running(t, "v0.1.0-beta.4")
	owner, _ := lastSaw(client, models.RoleOwner, "v0.1.0-beta.4")

	wantReleases(t, unseen(owner, newsPath))
	wantReleases(t, owner.Get(newsPath).Prop[[]whatsnew.Release]("releases"), "v0.1.0-beta.4", "v0.1.0-beta.3", "v0.1.0-beta.2")
}

func TestTheNewsIsInOrder(t *testing.T) {
	known := map[access.Permission]bool{}
	for info := range access.All() {
		known[info.ID] = true
	}

	for i, release := range whatsnew.Releases {
		if !semver.IsValid(release.Version) || i > 0 && semver.Compare(release.Version, whatsnew.Releases[i-1].Version) >= 0 {
			t.Errorf("%s isn't a version that comes before the one above it", release.Version)
		}
		if len(release.Notes) == 0 {
			t.Errorf("%s has no notes", release.Version)
		}

		for _, note := range release.Notes {
			if note.Title == "" || note.Text == "" {
				t.Errorf("%s: %q needs a title and a text", release.Version, note.Title)
			}
			if note.Guide != "" {
				if _, err := os.Stat(filepath.Join("..", "..", "docs", note.Guide+".md")); err != nil {
					t.Errorf("%s: %q: %v", release.Version, note.Title, err)
				}
			}
			for _, permission := range note.For {
				if !known[permission] {
					t.Errorf("%s: %q is for people with %q, which doesn't exist", release.Version, note.Title, permission)
				}
			}
		}
	}
}
