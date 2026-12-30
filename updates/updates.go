// Package updates knows which version of Slate runs, whether a newer one is
// out, and how to ask the server to install it.
//
// It also asks for backups, which package backups decides about.
//
// Slate can't update itself, because it has no access to Docker. It leaves a
// request in a folder that it shares with deploy/slate, which cron runs, and
// reads there how the update is going.
package updates

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/httpclient"
	"golang.org/x/mod/semver"

	"github.com/hudsonville-digital-foundry/slate-commerce/pause"
)

const (
	releases    = "https://api.github.com/repos/Hudsonville-Digital-Foundry/slate-commerce/releases?per_page=30"
	releasesKey = "updates:releases"
	lookEvery   = 24 * time.Hour

	// Cron looks for requests every minute, so after this long it doesn't.
	pickedUpWithin = 3 * time.Minute
	// A step can take long, such as the backup of a large store.
	stepWithin   = time.Hour
	backupWithin = 3 * time.Hour
)

var (
	ErrNoUpdater = errors.New("The server doesn't take requests from the admin.")
	ErrBusy      = errors.New("The server is still busy with what you asked before. Try again in a minute.")
	ErrNothing   = errors.New("There is no newer version to install.")
)

type Updates struct {
	// Version is empty when this isn't a released version.
	Version string
	// folder is shared with deploy/slate, or empty when that didn't install Slate.
	folder string
}

func From(ctx context.Context) *Updates { return laravel.ServicesOf[*Updates](ctx) }

type Package struct{}

func (Package) Register(app *laravel.Registrar) error {
	u, env := laravel.Builder[Updates](app), app.Env()

	if version := env.String("SLATE_VERSION"); semver.IsValid(version) {
		u.Version = version
	}
	u.folder = env.String("SLATE_UPDATER")

	if u.Version != "" && env.Bool("UPDATE_CHECK", true) {
		app.Ticks(pause.Quiet(laravel.Tick{
			Name: "look-for-updates", Every: time.Hour, Jitter: 10 * time.Minute, Immediately: true,
			When: func(host laravel.Host) bool { return host.IsServer() },
			Run:  func(ctx context.Context) error { return From(ctx).lookIfDue(ctx) },
		})...)
	}

	return nil
}

type Release struct {
	Version     string    `json:"tag_name"`
	URL         string    `json:"html_url"`
	PublishedAt time.Time `json:"published_at"`
}

type found struct {
	At       time.Time `json:"at"`
	Releases []Release `json:"releases"`
}

func (u *Updates) lookIfDue(ctx context.Context) error {
	last, ok, err := cache.Get[found](ctx, releasesKey)
	if err != nil || ok && date.Now(ctx).Sub(last.At) < lookEvery {
		return err
	}

	// A server without internet access is no reason to report an error every hour.
	if err := u.Look(ctx); err != nil {
		slog.WarnContext(ctx, "Slate couldn't look for new versions", "error", err)
	}

	return nil
}

// Look asks GitHub which versions are out.
func (u *Updates) Look(ctx context.Context) error {
	published, err := httpclient.Timeout(10 * time.Second).UserAgent("slate").GetJSON[[]Release](ctx, releases)
	if err != nil {
		return err
	}

	return cache.Put(ctx, releasesKey, found{At: date.Now(ctx), Releases: published}, 30*24*time.Hour)
}

// Newer returns the newest version that is newer than this one, or nil, and
// when Slate last looked. Only a test version hears about other test versions.
func (u *Updates) Newer(ctx context.Context) (*Release, *time.Time, error) {
	last, ok, err := cache.Get[found](ctx, releasesKey)
	if err != nil || !ok || u.Version == "" {
		return nil, nil, err
	}

	var newest *Release
	for _, release := range last.Releases {
		if semver.Prerelease(release.Version) != "" && semver.Prerelease(u.Version) == "" {
			continue
		}

		// An invalid version is older than any other...
		if semver.Compare(release.Version, u.Version) > 0 && (newest == nil || semver.Compare(release.Version, newest.Version) > 0) {
			newest = &release
		}
	}

	return newest, &last.At, nil
}

// Closes reports whether the store has to close to install a version. It
// follows the same rule as deploy/slate.
func (u *Updates) Closes(version string) bool {
	return semver.Prerelease(u.Version) != "" || semver.Major(u.Version) != semver.Major(version)
}

// The steps of an update. Waiting is ours, and deploy/slate writes the others.
const (
	Waiting     = "waiting"
	Downloading = "downloading"
	Saving      = "saving"
	Starting    = "starting"
	Undoing     = "undoing"
	Done        = "done"
	Failed      = "failed"
)

// Server is what deploy/slate says about updates.
type Server struct {
	// Installed is whether deploy/slate looks after this installation.
	Installed bool `json:"installed"`
	// Listens is whether it does what owners ask for in the admin.
	Listens   bool `json:"listens"`
	Automatic bool `json:"automatic"`
	// Previous is the version that ./slate rollback goes back to, or empty.
	Previous string    `json:"previous"`
	Update   *Progress `json:"update"`
	// Backup is nil until someone asks for one.
	Backup *Backup `json:"-"`
}

// Copying is a step of a backup, next to Waiting and Saving.
const Copying = "copying"

// Backup is how the last backup is going, or how it went.
type Backup struct {
	State   string `json:"state"`
	Message string `json:"message"`
	// Stuck is whether it takes longer than it can.
	Stuck bool `json:"stuck"`
	// SeenAt is when the server last said something.
	SeenAt time.Time `json:"-"`
}

// Busy reports whether the server is working on a backup, or about to.
func (b *Backup) Busy() bool {
	return b != nil && b.State != Done && b.State != Failed && !b.Stuck
}

// Progress is how the last update is going, or how it went.
type Progress struct {
	State   string `json:"state"`
	From    string `json:"from"`
	To      string `json:"to"`
	Message string `json:"message"`
	// Stuck is whether it takes longer than it can.
	Stuck bool `json:"stuck"`
}

func (p *Progress) busy() bool {
	return p != nil && p.State != Done && p.State != Failed && !p.Stuck
}

func (u *Updates) Server(ctx context.Context) (Server, error) {
	if u.folder == "" {
		return Server{}, nil
	}

	path := filepath.Join(u.folder, "status", "status")
	contents, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Server{Installed: true}, nil
	}
	if err != nil {
		return Server{}, err
	}

	status := map[string]string{}
	for line := range strings.Lines(string(contents)) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		status[key] = value
	}

	server := Server{Installed: true, Listens: status["ADMIN"] == "on", Automatic: status["AUTOMATIC"] == "on", Previous: status["PREVIOUS"]}

	asked, err := os.ReadFile(u.request())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Server{}, err
	}

	if state := status["STATE"]; state != "" {
		server.Update = &Progress{State: state, From: status["FROM"], To: status["TO"], Message: status["MESSAGE"]}
		server.Update.Stuck = server.Update.busy() && older(ctx, path, stepWithin)
	}
	if state := status["BACKUP_STATE"]; state != "" {
		server.Backup = &Backup{State: state, Message: status["BACKUP_MESSAGE"]}
		if info, err := os.Stat(path); err == nil {
			server.Backup.SeenAt = info.ModTime()
		}
		// A copy can take all day, and package backups follows how far it is...
		server.Backup.Stuck = state == Saving && older(ctx, path, backupWithin)
	}

	// The server only does one thing at a time, so a request can have to wait...
	ignored := older(ctx, u.request(), pickedUpWithin) && !server.Update.busy() && !server.Backup.Busy()

	switch what, value, _ := strings.Cut(strings.TrimSpace(string(asked)), " "); what {
	case "update":
		server.Update = &Progress{State: Waiting, From: u.Version, To: value, Stuck: ignored}
	case "backup":
		server.Backup = &Backup{State: Waiting, Stuck: ignored}
	case "updates":
		server.Automatic = value == "on"
	}

	return server, nil
}

// Install asks the server to install the newest version.
func (u *Updates) Install(ctx context.Context, version string) error {
	newest, _, err := u.Newer(ctx)
	if err != nil {
		return err
	}
	if newest == nil || newest.Version != version {
		return ErrNothing
	}

	return u.ask(ctx, "update "+version)
}

// Automatic asks the server to install new versions by itself, or not to.
func (u *Updates) Automatic(ctx context.Context, on bool) error {
	if on {
		return u.ask(ctx, "updates on")
	}

	return u.ask(ctx, "updates off")
}

// BackUp asks the server for a backup, and to keep only the newest ones.
func (u *Updates) BackUp(ctx context.Context, keep int) error {
	return u.ask(ctx, "backup "+strconv.Itoa(keep))
}

func (u *Updates) ask(ctx context.Context, what string) error {
	server, err := u.Server(ctx)
	switch {
	case err != nil:
		return err
	case !server.Listens:
		return ErrNoUpdater
	case server.Update.busy():
		return ErrBusy
	}

	if info, err := os.Stat(u.request()); err == nil && (date.Now(ctx).Sub(info.ModTime()) < pickedUpWithin || server.Backup.Busy()) {
		return ErrBusy
	}

	// The server may look at any moment, so the request has to appear whole...
	unfinished := u.request() + ".new"
	if err := os.WriteFile(unfinished, []byte(what+"\n"), 0o644); err != nil {
		return err
	}

	return os.Rename(unfinished, u.request())
}

func (u *Updates) request() string { return filepath.Join(u.folder, "requests", "request") }

func older(ctx context.Context, path string, than time.Duration) bool {
	info, err := os.Stat(path)

	return err == nil && date.Now(ctx).Sub(info.ModTime()) > than
}
