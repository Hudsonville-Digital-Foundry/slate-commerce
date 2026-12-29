// Package sites hosts the built files of a static storefront. Each deploy is
// a release of its own, so going back is instant.
package sites

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	maxFiles = 20_000
	// Archives can hold far more than their own size suggests, so these limits
	// count what comes out...
	maxBytes = 1 << 30
	keep     = 10
	maxNote  = 200
)

// Problem is something about a deploy that whoever made it has to correct.
type Problem struct{ Message string }

func (p *Problem) Error() string { return p.Message }

func root(ctx context.Context) string {
	return config.From(ctx).App.StoragePath("app", "sites")
}

// DeployZip releases the files in a zip archive.
func DeployZip(ctx context.Context, archive io.ReaderAt, size int64, source, note string) (models.SiteRelease, error) {
	files, err := zip.NewReader(archive, size)
	if err != nil {
		return models.SiteRelease{}, &Problem{"This isn't a zip file."}
	}

	return Deploy(ctx, files, source, note)
}

// Deploy releases a folder of built files and makes it live, as the site of the
// store that ctx is about.
func Deploy(ctx context.Context, files fs.FS, source, note string) (models.SiteRelease, error) {
	files, err := siteRoot(files)
	if err != nil {
		return models.SiteRelease{}, err
	}

	release := models.SiteRelease{StoreID: store.From(ctx).ID, Directory: strings.ToLower(rand.Text()), Source: source, Note: firstLine(note)}
	directory := filepath.Join(root(ctx), release.Directory)

	if err := os.MkdirAll(directory, 0o755); err != nil {
		return release, err
	}

	release.Files, release.Bytes, err = copyFiles(directory, files)
	if err == nil {
		err = db.Transaction(ctx, func(ctx context.Context) error {
			if err := model.Create(ctx, &release); err != nil {
				return err
			}

			return activate(ctx, &release)
		})
	}
	if err != nil {
		return release, errors.Join(err, os.RemoveAll(directory))
	}

	return release, prune(ctx, release.StoreID)
}

// firstLine shortens a note, because a long commit message is no reason to
// refuse a site.
func firstLine(note string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(note), "\n")
	if letters := []rune(strings.ToValidUTF8(line, "")); len(letters) > maxNote {
		return string(letters[:maxNote-1]) + "…"
	}

	return strings.TrimSpace(line)
}

// siteRoot finds index.html, which is often one folder down in a zip.
func siteRoot(files fs.FS) (fs.FS, error) {
	if _, err := fs.Stat(files, "index.html"); err == nil {
		return files, nil
	}

	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil, err
	}

	var folders []string
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() != "__MACOSX" {
			folders = append(folders, entry.Name())
		}
	}

	if len(folders) == 1 {
		if inner, err := fs.Sub(files, folders[0]); err == nil {
			if _, err := fs.Stat(inner, "index.html"); err == nil {
				return inner, nil
			}
		}
	}

	return nil, &Problem{"There is no index.html at the top of the site. Deploy the folder that your build makes, such as dist."}
}

func copyFiles(directory string, files fs.FS) (count int, bytes int64, err error) {
	// os.Root refuses to write outside the release, whatever a file is called...
	target, err := os.OpenRoot(directory)
	if err != nil {
		return 0, 0, err
	}
	defer target.Close()

	err = fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if hidden(name) {
			if entry.IsDir() {
				return fs.SkipDir
			}

			return nil
		}

		if entry.IsDir() {
			return target.MkdirAll(name, 0o755)
		}

		if !entry.Type().IsRegular() {
			return &Problem{fmt.Sprintf("%s is a link or a special file, which can't be deployed.", name)}
		}

		if count++; count > maxFiles {
			return &Problem{fmt.Sprintf("A site can have up to %d files.", maxFiles)}
		}

		written, err := copyFile(target, files, name, maxBytes-bytes)
		bytes += written

		return err
	})

	return count, bytes, err
}

// hidden finds files such as .env and .git, which nobody means to publish.
func hidden(name string) bool {
	base := path.Base(name)

	return strings.HasPrefix(base, ".") && base != "." && base != ".well-known"
}

func copyFile(target *os.Root, files fs.FS, name string, room int64) (int64, error) {
	from, err := files.Open(name)
	if err != nil {
		return 0, err
	}
	defer from.Close()

	to, err := target.Create(name)
	if err != nil {
		return 0, err
	}

	written, err := io.Copy(to, io.LimitReader(from, room+1))
	if err == nil && written > room {
		err = &Problem{"A site can be up to 1 GB."}
	}

	return written, errors.Join(err, to.Close())
}

// online is the column that tells which release of a store is live. Slate
// 0.1 shows whichever is active, so that can only be the first store's.
func online(storeID int64) string {
	if storeID == models.FirstStore {
		return "active"
	}

	return "live"
}

// Activate makes a release live, such as to go back to an earlier one.
func Activate(ctx context.Context, release models.SiteRelease) error {
	return db.Transaction(ctx, func(ctx context.Context) error { return activate(ctx, &release) })
}

func activate(ctx context.Context, release *models.SiteRelease) error {
	if err := deactivate(ctx, release.StoreID); err != nil {
		return err
	}

	return model.Update(ctx, release, db.Values{online(release.StoreID): true})
}

// Deactivate takes the site offline without removing its releases.
func Deactivate(ctx context.Context) error {
	return deactivate(ctx, store.From(ctx).ID)
}

func deactivate(ctx context.Context, storeID int64) error {
	column := online(storeID)
	_, err := model.Query[models.SiteRelease]().WhereEq("store_id", storeID).WhereEq(column, true).Update(ctx, db.Values{column: false})

	return err
}

func prune(ctx context.Context, storeID int64) error {
	old, err := model.Query[models.SiteRelease]().WhereEq("store_id", storeID).WhereEq(online(storeID), false).OrderByDesc("id").Offset(keep).Limit(100).Get(ctx)
	if err != nil {
		return err
	}

	for _, release := range old {
		if err := os.RemoveAll(filepath.Join(root(ctx), release.Directory)); err != nil {
			return err
		}

		if err := model.Delete(ctx, &release); err != nil {
			return err
		}
	}

	return nil
}

// Live returns the release that is a store's site now, or nil.
func Live(ctx context.Context, storeID int64) (*models.SiteRelease, error) {
	release, err := model.Query[models.SiteRelease]().WhereEq("store_id", storeID).WhereEq(online(storeID), true).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &release, err
}

// File is a file of the live site.
type File struct {
	Path string
	// NotFound is set when Path is the site's own 404 page.
	NotFound bool
}

// Find returns the file that answers a URL path. It returns false when no
// site is live or the site has nothing for the path.
func Find(ctx context.Context, urlPath string) (File, bool, error) {
	release, err := Live(ctx, store.From(ctx).ID)
	if err != nil || release == nil {
		return File{}, false, err
	}

	directory := filepath.Join(root(ctx), release.Directory)
	files := os.DirFS(directory)
	name := strings.TrimPrefix(path.Clean("/"+urlPath), "/")

	for _, candidate := range []string{name, path.Join(name, "index.html"), name + ".html"} {
		if fs.ValidPath(candidate) && isFile(files, candidate) {
			return File{Path: filepath.Join(directory, filepath.FromSlash(candidate))}, true, nil
		}
	}

	if isFile(files, "404.html") {
		return File{Path: filepath.Join(directory, "404.html"), NotFound: true}, true, nil
	}

	return File{}, false, nil
}

func isFile(files fs.FS, name string) bool {
	info, err := fs.Stat(files, name)

	return err == nil && info.Mode().IsRegular()
}
