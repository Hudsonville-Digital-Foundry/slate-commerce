package backups

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"slices"
	"strings"

	"filippo.io/age"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// ErrWrongKey means that a copy was encrypted with another recovery key.
var ErrWrongKey = errors.New("This isn't the recovery key that the backup was encrypted with.")

const (
	encryptedEnding = ".age"
	// effort is low, because it only slows down guessing, and nobody guesses a
	// key with 125 random bits.
	effort = 10
	group  = 5
)

// Key returns the recovery key, and makes it when there is none yet.
func Key(ctx context.Context) (string, error) {
	row, err := model.Query[models.BackupKey]().OrderBy("id").First(ctx)
	if db.IsNotFound(err) {
		_, err = db.Exec(ctx, "insert into backup_keys (id, key, created_at, updated_at) values (1, ?, ?, ?) on conflict (id) do nothing",
			crypt.NewEncrypted(grouped(rand.Text()[:5*group])), date.Now(ctx), date.Now(ctx))
		if err != nil {
			return "", err
		}
		// Someone else may have been first...
		row, err = model.Query[models.BackupKey]().OrderBy("id").First(ctx)
	}

	return row.Key.Value, err
}

// KeepKey notes that an owner has the recovery key somewhere else.
func KeepKey(ctx context.Context) error {
	_, err := model.Query[models.BackupKey]().Update(ctx, db.Values{"saved_at": date.Now(ctx)})

	return err
}

// grouped writes a key the way Slate shows it, however someone typed it. It has
// no zero or one, so those are letters.
func grouped(key string) string {
	letters := []rune(strings.Map(func(r rune) rune {
		switch {
		case r == '0':
			return 'O'
		case r == '1':
			return 'I'
		case r >= 'A' && r <= 'Z' || r >= '2' && r <= '9':
			return r
		}

		return -1
	}, strings.ToUpper(key)))

	groups := []string{}
	for part := range slices.Chunk(letters, group) {
		groups = append(groups, string(part))
	}

	return strings.Join(groups, "-")
}

// encrypted reads a file and encrypts it on the way. Whoever gets it has to
// close it, or it never stops. The tool age opens it too, with the key as the
// passphrase.
func encrypted(file io.Reader, key string) (io.ReadCloser, error) {
	recipient, err := age.NewScryptRecipient(key)
	if err != nil {
		return nil, err
	}
	recipient.SetWorkFactor(effort)

	out, in := io.Pipe()
	go func() {
		in.CloseWithError(func() error {
			w, err := age.Encrypt(in, recipient)
			if err != nil {
				return err
			}
			if _, err := io.Copy(w, file); err != nil {
				return err
			}

			return w.Close()
		}())
	}()

	return out, nil
}

// Open decrypts a copy. The first line of what it reads is the recovery key, so
// that it's in no list of commands.
func Open(w io.Writer, r io.Reader) error {
	file := bufio.NewReader(r)
	key, err := file.ReadString('\n')
	if err != nil {
		return err
	}
	if key = grouped(key); key == "" {
		return ErrWrongKey
	}

	identity, err := age.NewScryptIdentity(key)
	if err != nil {
		return err
	}

	opened, err := age.Decrypt(file, identity)
	if _, ok := errors.AsType[*age.NoIdentityMatchError](err); ok {
		return ErrWrongKey
	}
	if err != nil {
		return err
	}

	_, err = io.Copy(w, opened)

	return err
}
