package images

import (
	"context"
	"errors"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/storage"
)

// ErrSwitched means that staff chose another bucket while files were on their
// way to the one from before. Doing the work again puts them in the new one.
var ErrSwitched = errors.New("staff chose another bucket in the meantime")

// Place is where the files of one piece of work go. It stays the same until
// that is done, also when staff choose another bucket.
type Place struct {
	*storage.Disk

	// Name is what stored images and videos call the disk.
	Name   string
	bucket Bucket
}

// Current is the place that new images and videos go to.
func Current(ctx context.Context) (Place, error) { return place(ctx, CurrentDisk(ctx)) }

func place(ctx context.Context, name string) (Place, error) {
	if name != bucket {
		return Place{Disk: storage.Use(name), Name: name}, nil
	}

	b := load(ctx).Bucket
	disk, err := connect(ctx, b)

	return Place{Disk: disk, Name: name, bucket: b}, err
}

// Record saves that the files are there. It fails with ErrSwitched when Slate
// would look for them in another bucket.
func (p Place) Record(ctx context.Context, save func(ctx context.Context) error) error {
	if p.Name != bucket {
		return db.Transaction(ctx, save)
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		// Save waits for this, and then sees the files that were recorded...
		if _, err := db.Exec(ctx, "select pg_advisory_xact_lock_shared(hashtext('slate-storage'))"); err != nil {
			return err
		}

		now, err := readSettings(ctx)
		if err != nil {
			return err
		}
		if now.Bucket.Name != p.bucket.Name || now.Bucket.Endpoint != p.bucket.Endpoint {
			laravel.ServicesOf[*connection](ctx).settings.Forget()

			return ErrSwitched
		}

		return save(ctx)
	})
}
