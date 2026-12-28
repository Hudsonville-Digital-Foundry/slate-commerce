// Package whatsnew tells staff what changed in Slate since they last looked.
//
// Everyone keeps the version whose news they saw last, so someone who was away
// for a few updates gets all of them at once.
package whatsnew

import (
	"context"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"golang.org/x/mod/semver"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/updates"
)

// Release is what a version of Slate brought.
type Release struct {
	Version string `json:"version"`
	Notes   []Note `json:"notes"`
}

// Note is one thing that staff will notice.
type Note struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	// Guide is the name of a file in docs, without .md, or empty.
	Guide string `json:"guide"`
	// For are the permissions that it's about. Someone with any of them sees it,
	// and everyone does when there are none.
	For []access.Permission `json:"-"`
	// Desk is the pages that it's about, or empty. While their module is off, only
	// people who can switch it on hear about it.
	Desk string `json:"-"`
}

// Current is the version whose news is the latest here. A copy of Slate that
// doesn't come from a release has everything that is written down.
func Current(ctx context.Context) string {
	if version := updates.From(ctx).Version; version != "" {
		return version
	}

	return Releases[0].Version
}

// Unseen returns the news since someone last looked, with the newest first.
func Unseen(ctx context.Context, user models.User) ([]Release, error) {
	if user.NewsSeen == nil {
		return []Release{}, nil
	}

	return since(ctx, *user.NewsSeen)
}

// All returns the news of this version and all before it, with the newest first.
func All(ctx context.Context) ([]Release, error) { return since(ctx, "") }

func since(ctx context.Context, seen string) ([]Release, error) {
	found, current := []Release{}, Current(ctx)
	if semver.Compare(seen, current) >= 0 {
		return found, nil
	}

	may := access.From(ctx)
	desks, err := module.From(ctx).Desks(ctx)
	if err != nil {
		return nil, err
	}

	for _, release := range Releases {
		if semver.Compare(release.Version, seen) <= 0 || semver.Compare(release.Version, current) > 0 {
			continue
		}

		notes := []Note{}
		for _, note := range release.Notes {
			allowed := len(note.For) == 0 || may.CanAny(note.For...)
			if allowed && (note.Desk == "" || slices.Contains(desks, note.Desk) || may.Can(access.ManageModules)) {
				notes = append(notes, note)
			}
		}

		if len(notes) > 0 {
			found = append(found, Release{release.Version, notes})
		}
	}

	return found, nil
}

// Seen remembers that someone saw the news up to a version. It never goes back,
// so that they don't get the same news again after a rollback, and never past
// this version, whose page may still be open during an update.
func Seen(ctx context.Context, user *models.User, version string) error {
	if !semver.IsValid(version) || semver.Compare(version, Current(ctx)) > 0 {
		return nil
	}
	if user.NewsSeen != nil && semver.Compare(version, *user.NewsSeen) <= 0 {
		return nil
	}

	return model.Update(ctx, user, db.Values{"news_seen": version})
}

// Welcome starts the news for someone who signs in for the first time. All of
// Slate is new to them, so what changed before they came isn't news.
func Welcome(ctx context.Context, user *models.User) error {
	if user.NewsSeen != nil {
		return nil
	}

	return Seen(ctx, user, Current(ctx))
}
