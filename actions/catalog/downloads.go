package catalog

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/str"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/webhooks"
)

const (
	// LargestDownload is the size of the largest file that a store can sell.
	LargestDownload = 1 << 30

	downloadFolder = "downloads/"
	// An import counts as abandoned when it is silent for longer than this...
	copyTimeout = 4 * time.Minute
	// Someone may still be filling in the product that a new file is for...
	unusedAfter = 24 * time.Hour
)

// Download is a file that shoppers get when they buy a variant.
type Download struct {
	// ID is zero for a new file.
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// File is the path that an upload answered with. A file with an ID keeps
	// what it has when this is empty.
	File string `json:"file"`
	Size int64  `json:"size"`
	// Source is where CopyDownloads can get the file.
	Source string `json:"-"`
}

// DownloadDisk holds the files that shoppers have to buy.
func DownloadDisk() *storage.Disk { return storage.Use("local") }

var safeExtension = regexp.MustCompile(`^\.[A-Za-z0-9]{1,10}$`)

// NewDownloadPath picks a place for a file, with the extension that its name has.
func NewDownloadPath(name string) string {
	extension := path.Ext(name)
	if !safeExtension.MatchString(extension) {
		extension = ""
	}

	return downloadFolder + str.Random(40) + strings.ToLower(extension)
}

func describeDownloads(downloads []models.Download) []Download {
	if downloads == nil {
		return nil
	}

	slices.SortFunc(downloads, func(a, b models.Download) int { return cmp.Compare(a.Position, b.Position) })

	described := make([]Download, len(downloads))
	for i, d := range downloads {
		described[i] = Download{ID: d.ID, Name: d.Name, File: d.Path, Size: d.Size, Source: d.Source}
	}

	return described
}

func saveDownloads(ctx context.Context, variantID int64, downloads []Download, field string) error {
	existing, err := model.Query[models.Download]().WhereEq("variant_id", variantID).Get(ctx)
	if err != nil {
		return err
	}

	kept := map[int64]bool{}

	for i, input := range downloads {
		download := models.Download{VariantID: &variantID, Source: input.Source}

		at := slices.IndexFunc(existing, func(d models.Download) bool {
			return !kept[d.ID] && (d.ID == input.ID || input.ID == 0 && input.Source != "" && d.Source == input.Source)
		})
		if at >= 0 {
			download = existing[at]
		} else if input.ID != 0 {
			return &Problem{field, "One of the files belongs to another variant."}
		}

		if input.File != "" && input.File != download.Path {
			if download.Size, err = uploadedSize(ctx, input.File); err != nil {
				return &Problem{field, "Upload the file again. Slate doesn't have it."}
			}
			download.Path = input.File
		}

		if download.Path == "" && download.Source == "" {
			return &Problem{field, "Upload a file for each download."}
		}

		download.Name = cmp.Or(strings.TrimSpace(input.Name), "Download")
		download.Position = i

		if len([]rune(download.Name)) > 200 {
			return &Problem{field, "The name of a download can have up to 200 characters."}
		}

		if err := models.Save(ctx, download.ID, &download); err != nil {
			return err
		}

		kept[download.ID] = true
	}

	for _, d := range existing {
		if !kept[d.ID] {
			if err := model.Update(ctx, &d, db.Values{"variant_id": nil}); err != nil {
				return err
			}
		}
	}

	return nil
}

func uploadedSize(ctx context.Context, file string) (int64, error) {
	// The same disk has things that must never be sold, such as sites...
	if path.Clean(file) != file || path.Dir(file)+"/" != downloadFolder {
		return 0, errors.New("this isn't an uploaded file")
	}

	return DownloadDisk().Size(ctx, file)
}

// CopyDownloads gets the files that an import only knows the address of.
// After each it reports how many were copied so far, and why this one wasn't.
func CopyDownloads(ctx context.Context, report func(copied int, name string, failure error) error) (int, error) {
	copied := 0

	missing := model.Query[models.Download]().WhereEq("path", "").WhereNe("source", "").WhereNotNull("variant_id")
	for download, err := range missing.LazyByID(ctx, 100) {
		if err != nil {
			return copied, err
		}

		failure := copyDownload(ctx, &download)
		if ctx.Err() != nil {
			return copied, ctx.Err()
		}
		if failure == nil {
			copied++
		}

		if err := report(copied, download.Name, failure); err != nil {
			return copied, err
		}
	}

	return copied, nil
}

func copyDownload(ctx context.Context, download *models.Download) error {
	ctx, cancel := context.WithTimeout(ctx, copyTimeout)
	defer cancel()

	source, err := url.Parse(download.Source)
	if err != nil {
		return err
	}

	request := httpclient.Timeout(time.Minute)
	if store.From(ctx).Production {
		request = request.Transport(webhooks.PublicOnly)
	}

	res, err := request.Stream(ctx, http.MethodGet, download.Source)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", res.StatusCode)
	}

	// A store that protects its files may answer with a page that says so...
	kind, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if kind == "text/html" && !strings.HasPrefix(strings.ToLower(path.Ext(source.Path)), ".htm") {
		return errors.New("the answer is a web page")
	}

	disk, file := DownloadDisk(), NewDownloadPath(source.Path)
	if err := disk.WriteStream(ctx, file, io.LimitReader(res.Body, LargestDownload+1)); err != nil {
		return err
	}

	size, err := disk.Size(ctx, file)
	if err != nil {
		return err
	}
	if size > LargestDownload {
		return errors.Join(errors.New("the file is too large"), disk.Delete(ctx, file))
	}

	return model.Update(ctx, download, db.Values{"path": file, "size": size})
}

// PruneDownloads deletes the files that no product has and nobody bought.
func PruneDownloads(ctx context.Context) error {
	_, err := db.Exec(ctx, `
		delete from downloads d where d.variant_id is null
		and not exists (select 1 from order_item_downloads o where o.download_id = d.id)`)
	if err != nil {
		return err
	}

	disk := DownloadDisk()
	limit := date.Now(ctx).Add(-unusedAfter)

	for file, err := range disk.Files(ctx, strings.TrimSuffix(downloadFolder, "/")) {
		if err != nil {
			return err
		}

		modified, err := disk.LastModified(ctx, file)
		if err != nil {
			return err
		}
		if modified.After(limit) {
			continue
		}

		used, err := model.Query[models.Download]().WhereEq("path", file).Exists(ctx)
		if err != nil {
			return err
		}
		if used {
			continue
		}

		if err := disk.Delete(ctx, file); err != nil {
			return err
		}
	}

	return nil
}
