// Package staff lets people who work at the store choose their own password,
// with a link that is emailed to them.
package staff

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	InvitationLifetime = 7 * 24 * time.Hour
	ResetLifetime      = time.Hour
)

// ErrLink means that a link was used, has expired, or never existed.
var ErrLink = errors.New("this link doesn't work anymore")

// LinkEvent asks for a link to be emailed. The link itself is only made when the
// email is sent, so that it isn't kept anywhere.
type LinkEvent struct {
	UserID int64 `json:"user_id"`
	// InvitedBy is the name of whoever sent an invitation.
	InvitedBy string `json:"invited_by"`
}

// Invite emails someone a link to choose their password with. Links that they
// got before stop working.
func Invite(ctx context.Context, user *models.User, by string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Update(ctx, user, db.Values{"invited_at": date.Now(ctx)}); err != nil {
			return err
		}

		if err := Forget(ctx, user.ID); err != nil {
			return err
		}

		return outbox.Publish(ctx, outbox.StaffInvited, LinkEvent{UserID: user.ID, InvitedBy: by})
	})
}

// AskReset emails a link to whoever has this address. It doesn't say whether
// anyone does.
func AskReset(ctx context.Context, email string) error {
	user, err := model.Query[models.User]().WhereEq("email", email).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	return outbox.Publish(ctx, outbox.StaffPasswordAsked, LinkEvent{UserID: user.ID})
}

// NewLink makes the address of a page where someone chooses a password.
func NewLink(ctx context.Context, userID int64, lifetime time.Duration) (string, error) {
	token := rand.Text() + rand.Text()
	link := models.StaffLink{UserID: userID, Hash: digest(token), ExpiresAt: date.Now(ctx).Add(lifetime)}

	return store.First(ctx).URL + "/admin/choose-password/" + token, model.Create(ctx, &link)
}

// Owner returns whose link this is, or ErrLink.
func Owner(ctx context.Context, token string) (models.User, error) {
	link, err := working(ctx, token).With("user").First(ctx)
	if db.IsNotFound(err) {
		return models.User{}, ErrLink
	}
	if err != nil {
		return models.User{}, err
	}

	return *link.User, nil
}

// ChoosePassword uses up a link. A new password signs them out everywhere.
func ChoosePassword(ctx context.Context, token, password string) (models.User, error) {
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return models.User{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.User, error) {
		link, err := working(ctx, token).LockForUpdate().First(ctx)
		if db.IsNotFound(err) {
			return models.User{}, ErrLink
		}
		if err != nil {
			return models.User{}, err
		}

		user, err := model.Find[models.User](ctx, link.UserID)
		if err != nil {
			return user, err
		}

		// The link came by email, so the address is theirs too...
		err = model.Update(ctx, &user, db.Values{"password": hashed, "invited_at": nil, "email_verified_at": date.Now(ctx)})
		if err != nil {
			return user, err
		}

		return user, Forget(ctx, user.ID)
	})
}

// Forget stops the links that someone has.
func Forget(ctx context.Context, userID int64) error {
	_, err := model.Query[models.StaffLink]().WhereEq("user_id", userID).Delete(ctx)

	return err
}

// Prune deletes links that have expired.
func Prune(ctx context.Context) error {
	_, err := model.Query[models.StaffLink]().WhereLt("expires_at", date.Now(ctx)).Delete(ctx)

	return err
}

func working(ctx context.Context, token string) *model.Builder[models.StaffLink] {
	return model.Query[models.StaffLink]().WhereEq("hash", digest(token)).WhereGt("expires_at", date.Now(ctx))
}

// Tokens are long and random, so a fast hash is enough.
func digest(token string) string {
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])
}
