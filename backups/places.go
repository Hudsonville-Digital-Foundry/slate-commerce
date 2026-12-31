package backups

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/pause"
)

// Place is a bucket that gets a copy of every backup.
type Place struct {
	ID int64 `json:"id"`
	images.Bucket
	Folder string `json:"folder"`
	Keep   *int   `json:"keep"`
	// Encrypted is whether a copy there can only be opened with the recovery key.
	Encrypted bool `json:"encrypted"`
}

// Label tells staff which one it is.
func (p Place) Label() string {
	if p.Folder == "" {
		return p.Name
	}

	return p.Name + "/" + p.Folder
}

// file is what a copy is called there.
func (p Place) file(name string, encrypted bool) string {
	if encrypted {
		name += encryptedEnding
	}

	return p.path(name)
}

func (p Place) path(name string) string {
	if p.Folder == "" {
		return name
	}

	return p.Folder + "/" + name
}

func placeOf(row models.BackupPlace) Place {
	values := row.Settings.Value

	return Place{ID: row.ID, Folder: row.Folder, Keep: row.Keep, Encrypted: row.Encrypted, Bucket: images.Bucket{
		Name: values["name"], Endpoint: values["endpoint"], Region: values["region"], PathStyle: values["path_style"] == "true",
		AccessKey: values["access_key"], SecretKey: values["secret_key"],
	}}
}

// Places lists where copies go.
func Places(ctx context.Context) ([]Place, error) {
	rows, err := model.Query[models.BackupPlace]().OrderBy("id").Get(ctx)

	places := make([]Place, len(rows))
	for i, row := range rows {
		places[i] = placeOf(row)
	}

	return places, err
}

// SavePlace adds a place, or changes the row, once it has tried it. An empty
// secret key keeps the one that is stored, because the form never shows it.
func SavePlace(ctx context.Context, row *models.BackupPlace, p Place) error {
	before := Place{}
	if row.ID != 0 {
		before = placeOf(*row)
	}

	// Nobody but the owners should get at a backup, so there is no public address...
	p.URL = ""
	bucket, err := p.Bucket.Checked(before.Bucket)
	if problem, ok := errors.AsType[*images.Problem](err); ok {
		return &Problem{problem.Field, problem.Message}
	}
	if err != nil {
		return err
	}
	p.Bucket, p.Folder = bucket, strings.Trim(strings.TrimSpace(p.Folder), "/")

	switch {
	case p.Keep != nil && (*p.Keep < 1 || *p.Keep > 1000):
		return &Problem{"keep", "Keep between 1 and 1000."}
	case strings.Contains(p.Folder, "..") || strings.Contains(p.Folder, "//"):
		return &Problem{"folder", "Use a plain name, such as backups."}
	}

	storing, err := images.Load(ctx)
	if err != nil {
		return err
	}
	if storing.Bucket.Name != "" && storing.Bucket.Same(p.Bucket) {
		return &Problem{"name", "Your images are in this bucket, and anyone can open what's in there. A backup has your customers' details and your keys, so use a bucket of its own."}
	}

	others, err := Places(ctx)
	if err != nil {
		return err
	}
	for _, other := range others {
		if other.ID != row.ID && other.Bucket.Same(p.Bucket) && other.Folder == p.Folder {
			return &Problem{"name", "Backups go here already."}
		}
	}

	if err := try(ctx, p); err != nil {
		return err
	}

	pathStyle := ""
	if p.PathStyle {
		pathStyle = "true"
	}
	if p.Encrypted {
		if _, err := Key(ctx); err != nil {
			return err
		}
	}
	row.Folder, row.Keep, row.Encrypted = p.Folder, p.Keep, p.Encrypted
	row.Settings = crypt.NewEncrypted(map[string]string{
		"name": p.Name, "endpoint": p.Endpoint, "region": p.Region, "path_style": pathStyle,
		"access_key": p.AccessKey, "secret_key": p.SecretKey,
	})

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := models.Save(ctx, row.ID, row); err != nil {
			return err
		}
		if before.ID == 0 || (before.Bucket.Same(p.Bucket) && before.Folder == p.Folder) {
			return nil
		}

		// The copies are still in the old place, and none has arrived in this one...
		_, err := model.Query[models.BackupCopy]().WhereEq("backup_place_id", row.ID).Delete(ctx)

		return err
	})
}

// try writes a small file to a place, and makes sure that strangers can't read it.
func try(ctx context.Context, p Place) error {
	if pause.On(ctx) {
		return &Problem{"place", pause.Err.Error()}
	}

	disk, err := p.Bucket.Open(ctx)
	if err != nil {
		return &Problem{"name", "Slate can't use these settings: " + strings.TrimPrefix(err.Error(), "storage: ") + "."}
	}

	// It may have to stay there, so it always has the same name...
	name, contents := p.path("slate-check.txt"), []byte("Slate can use this bucket for backups.")

	if err := disk.Put(ctx, name, contents); err != nil {
		return &Problem{"place", "Slate can't write to the bucket. Check its name, its address, and the two keys. The answer was: " + err.Error()}
	}

	public := isPublic(ctx, disk, name, contents)

	// A key that can only add files is safer, and works as long as Slate doesn't
	// have to make room...
	if err := disk.Delete(ctx, name); err != nil && p.Keep != nil {
		return &Problem{"keep", "This key can't delete files, so Slate can't delete old copies. Leave them there, and let your storage service delete them after a while. The answer was: " + err.Error()}
	}

	if public {
		return &Problem{"name", "Anyone can open the files in this bucket. A backup has your customers' details and your keys, so make the bucket private first, or use another one."}
	}

	return nil
}

func isPublic(ctx context.Context, disk *storage.Disk, name string, contents []byte) bool {
	address, err := disk.URL(ctx, name)
	if err != nil {
		return false
	}

	res, err := httpclient.Timeout(30*time.Second).Get(ctx, address)

	return err == nil && !res.Failed() && bytes.Contains([]byte(res.Body), contents)
}

// Holds reports whether backups go to a bucket, so that nobody opens it to the public.
func Holds(ctx context.Context, b images.Bucket) (bool, error) {
	places, err := Places(ctx)
	for _, place := range places {
		if place.Bucket.Same(b) {
			return true, err
		}
	}

	return false, err
}

// Copy sends a backup to a place, and then deletes the ones there that are too old.
func Copy(ctx context.Context, name string, placeID int64, file io.Reader) error {
	if pause.On(ctx) {
		return pause.Err
	}

	backup, err := model.Query[models.Backup]().WhereEq("name", name).First(ctx)
	if err != nil {
		return err
	}

	place, copied := Place{}, models.BackupCopy{}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		row, err := model.Query[models.BackupPlace]().WhereEq("id", placeID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		place = placeOf(row)
		copied, _, err = model.UpdateOrCreate[models.BackupCopy](ctx, db.Values{"backup_id": backup.ID, "backup_place_id": placeID},
			db.Values{"status": models.CopyRunning, "sent": 0, "problem": "", "encrypted": place.Encrypted, "updated_at": date.Now(ctx)})

		return err
	})
	if err != nil {
		return err
	}

	// The row is gone when the place moved to another bucket in the meantime, and
	// this copy doesn't count for that one...
	note := func(values db.Values) error {
		// The time tells that it's still going on, even when nothing else changed...
		values["updated_at"] = date.Now(ctx)
		_, err := model.Query[models.BackupCopy]().WhereEq("id", copied.ID).Update(context.WithoutCancel(ctx), values)

		return err
	}

	if err := send(ctx, place, backup, file, note); err != nil {
		return errors.Join(err, note(db.Values{"status": models.CopyFailed, "problem": "The answer was: " + err.Error()}))
	}

	// It counts before older ones go, because it may be an older one itself, when
	// two were on their way at once...
	if err := note(db.Values{"status": models.CopyDone, "sent": backup.Size}); err != nil {
		return err
	}
	if err := makeRoom(ctx, copied); err != nil {
		slog.WarnContext(ctx, "Slate couldn't delete old backups", "place", place.Label(), "error", err)

		return note(db.Values{"problem": "It arrived, but Slate couldn't delete older ones there. The answer was: " + err.Error()})
	}

	return nil
}

func send(ctx context.Context, place Place, backup models.Backup, file io.Reader, note func(db.Values) error) error {
	disk, err := place.Bucket.Open(ctx)
	if err != nil {
		return err
	}

	var contents io.Reader = &meter{file: file, size: backup.Size, noted: time.Now(), note: func(sent int64) {
		// The copy itself matters more...
		if err := note(db.Values{"sent": sent}); err != nil {
			slog.WarnContext(ctx, "Slate couldn't note how far a backup is", "error", err)
		}
	}}

	if place.Encrypted {
		key, err := Key(ctx)
		if err != nil {
			return err
		}
		secret, err := encrypted(contents, key)
		if err != nil {
			return err
		}
		defer secret.Close()
		contents = secret
	}

	return disk.WriteStream(ctx, place.file(backup.Name, place.Encrypted), contents)
}

// meter notes now and then how much of a file has been read, and doesn't let a
// file that was cut off pass for a whole one.
type meter struct {
	file       io.Reader
	size, sent int64
	noted      time.Time
	note       func(sent int64)
}

func (m *meter) Read(p []byte) (int, error) {
	n, err := m.file.Read(p)
	m.sent += int64(n)

	if errors.Is(err, io.EOF) && m.sent != m.size {
		return n, fmt.Errorf("only %d of %d bytes were read from the server's file", m.sent, m.size)
	}

	if err == nil && time.Since(m.noted) > 5*time.Second {
		m.noted = time.Now()
		m.note(m.sent)
	}

	return n, err
}

// makeRoom deletes the oldest copies in the place that just got one. It only
// knows the ones that Slate put there, because someone else may use the same folder.
func makeRoom(ctx context.Context, copied models.BackupCopy) error {
	var refused error
	err := db.Transaction(ctx, func(ctx context.Context) error {
		// Nobody can move the place to another bucket until this is done...
		row, err := model.Query[models.BackupPlace]().WhereEq("id", copied.BackupPlaceID).LockForUpdate().First(ctx)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}

		// ...and if someone did during the upload, the copies that count are elsewhere.
		counts, err := model.Query[models.BackupCopy]().WhereEq("id", copied.ID).Exists(ctx)
		if err != nil || !counts {
			return err
		}

		refused, err = deleteOld(ctx, placeOf(row))

		return err
	})

	return cmp.Or(err, refused)
}

// deleteOld returns apart what the bucket refused, because what it did delete
// before that is gone, and has to be noted all the same.
func deleteOld(ctx context.Context, place Place) (refused, err error) {
	if place.Keep == nil {
		return nil, nil
	}

	type old struct {
		ID        int64
		Name      string
		Encrypted bool
	}
	copies, err := db.Select[old](ctx, `
		select c.id, b.name, c.encrypted from backup_copies c join backups b on b.id = c.backup_id
		where c.backup_place_id = ? and c.status = ? order by b.made_at desc, b.id desc offset ?`, place.ID, models.CopyDone, *place.Keep)
	if err != nil || len(copies) == 0 {
		return nil, err
	}

	disk, err := place.Bucket.Open(ctx)
	if err != nil {
		return err, nil
	}

	for _, copied := range copies {
		if err := disk.Delete(ctx, place.file(copied.Name, copied.Encrypted)); err != nil {
			return err, nil
		}
		if _, err := model.Query[models.BackupCopy]().WhereEq("id", copied.ID).Update(ctx, db.Values{"status": models.CopyDeleted}); err != nil {
			return nil, err
		}
	}

	return nil, nil
}
