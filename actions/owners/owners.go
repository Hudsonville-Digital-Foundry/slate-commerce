// Package owners makes the first account of an installation, for whoever has a
// link that only the server gives out.
package owners

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// LinkLifetime is short, because whoever has the link gets the whole store.
const LinkLifetime = 24 * time.Hour

const cacheKey = "first-owner"

// The link comes from a command, and the server has to know it too. The usual
// cache can be in the memory of one of the two.
var links = cache.Use("database")

var (
	// ErrTaken means that someone has an account already.
	ErrTaken = errors.New("someone already has an account")
	// ErrLink means that a link has expired, was replaced, or never existed.
	ErrLink = errors.New("this link doesn't work anymore")
)

// Missing reports whether nobody has an account yet.
func Missing(ctx context.Context) (bool, error) {
	exists, err := model.Query[models.User]().Exists(ctx)

	return !exists, err
}

// NewLink makes the address where the first owner makes their account. Any
// earlier one stops working.
func NewLink(ctx context.Context) (string, error) {
	missing, err := Missing(ctx)
	if err != nil {
		return "", err
	}
	if !missing {
		return "", ErrTaken
	}

	token := rand.Text()

	return store.First(ctx).URL + "/admin/first-account/" + token, links.Put(ctx, cacheKey, digest(token), LinkLifetime)
}

// Check returns ErrLink unless the first account can be made with a token.
func Check(ctx context.Context, token string) error {
	missing, err := Missing(ctx)
	if err != nil {
		return err
	}

	expected, found, err := links.Get[string](ctx, cacheKey)
	if err != nil {
		return err
	}
	if !missing || !found || subtle.ConstantTimeCompare([]byte(expected), []byte(digest(token))) != 1 {
		return ErrLink
	}

	return nil
}

type Details struct{ Name, Email, Password string }

// Create makes the first account. Of two people who try at once, one gets
// ErrLink.
func Create(ctx context.Context, token string, d Details) (models.User, error) {
	hashed, err := hash.Make(ctx, d.Password)
	if err != nil {
		return models.User{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.User, error) {
		if _, err := db.Exec(ctx, "select pg_advisory_xact_lock(hashtext('slate-first-owner'))"); err != nil {
			return models.User{}, err
		}

		if err := Check(ctx, token); err != nil {
			return models.User{}, err
		}

		user := models.User{Name: strings.TrimSpace(d.Name), Email: strings.ToLower(d.Email), Role: models.RoleOwner, Password: hashed}

		return user, model.Create(ctx, &user)
	})
}

// The token is long and random, so a fast hash is enough.
func digest(token string) string {
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])
}
