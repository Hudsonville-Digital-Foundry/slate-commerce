// Package accounts lets customers sign in to see their orders and change what
// the store knows about them. There are no passwords: a customer proves that an
// email address is theirs with a code that is sent to it.
package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const (
	// CodeLifetime is how long a customer has to type in the code.
	CodeLifetime = 15 * time.Minute
	maxAttempts  = 5

	sessionLifetime = 90 * 24 * time.Hour
	// A session that is used lasts longer, but isn't saved every time.
	renewAfter = 24 * time.Hour
)

// Problem is something that the customer has to correct.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// ErrSignedOut means that a session doesn't exist or has ended.
var ErrSignedOut = errors.New("sign in first")

// StartSignIn makes a code to email to someone. The token belongs to the
// browser that asked, so nobody else can use up its attempts.
func StartSignIn(ctx context.Context, email string) (token, code string, err error) {
	number, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", "", err
	}

	token, code = rand.Text(), fmt.Sprintf("%06d", number)

	return token, code, model.Create(ctx, &models.CustomerSignIn{
		Email: strings.ToLower(strings.TrimSpace(email)), Hash: hash(token), CodeHash: hash(token + code),
		ExpiresAt: date.Now(ctx).Add(CodeLifetime),
	})
}

// FinishSignIn checks a code and returns the secret of a new session. Someone
// who has never ordered becomes a customer.
func FinishSignIn(ctx context.Context, token, code string) (secret string, customer models.Customer, err error) {
	var problem error

	err = db.Transaction(ctx, func(ctx context.Context) error {
		signIn, err := model.Query[models.CustomerSignIn]().WhereEq("hash", hash(token)).LockForUpdate().First(ctx)
		if db.IsNotFound(err) || err == nil && (signIn.Attempts >= maxAttempts || !signIn.ExpiresAt.After(date.Now(ctx))) {
			problem = &Problem{"code", "This code doesn't work anymore. Ask for a new one."}

			return nil
		}
		if err != nil {
			return err
		}

		if subtle.ConstantTimeCompare([]byte(hash(token+digits(code))), []byte(signIn.CodeHash)) != 1 {
			problem = &Problem{"code", "That isn't the code we sent. Check it and try again."}

			// This has to be saved, so it can't fail the transaction...
			return model.Update(ctx, &signIn, db.Values{"attempts": signIn.Attempts + 1})
		}

		if err := model.Delete(ctx, &signIn); err != nil {
			return err
		}

		if customer, err = checkout.Customer(ctx, signIn.Email, models.Address{}); err != nil {
			return err
		}

		now := date.Now(ctx)
		if err := model.Update(ctx, &customer, db.Values{"signed_in_at": now}); err != nil {
			return err
		}

		if err := rewards.SignedIn(ctx, customer.ID); err != nil {
			return err
		}

		secret = rand.Text() + rand.Text()

		return model.Create(ctx, &models.CustomerSession{CustomerID: customer.ID, Hash: hash(secret), ExpiresAt: now.Add(sessionLifetime)})
	})

	return secret, customer, errors.Join(err, problem)
}

// digits lets people type a code with spaces or a hyphen in it.
func digits(code string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}

		return r
	}, code)
}

// Tokens are long and random, and a code can't be guessed without its token, so
// a fast hash is enough.
func hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))

	return hex.EncodeToString(sum[:])
}

// CodePhone is the number that someone confirmed to get their codes on. It is
// empty for everyone else.
func CodePhone(ctx context.Context, email string) (string, error) {
	customer, err := model.Query[models.Customer]().WhereEq("email", strings.ToLower(strings.TrimSpace(email))).First(ctx)
	if db.IsNotFound(err) {
		return "", nil
	}

	return customer.CodePhone, err
}

// Authenticate finds the customer that a session belongs to.
func Authenticate(ctx context.Context, secret string) (models.Customer, error) {
	if secret == "" {
		return models.Customer{}, ErrSignedOut
	}

	now := date.Now(ctx)

	session, err := model.Query[models.CustomerSession]().With("customer").
		WhereEq("hash", hash(secret)).WhereGt("expires_at", now).First(ctx)
	if db.IsNotFound(err) {
		return models.Customer{}, ErrSignedOut
	}
	if err != nil {
		return models.Customer{}, err
	}

	if session.ExpiresAt.Sub(now) < sessionLifetime-renewAfter {
		err = model.Update(ctx, &session, db.Values{"expires_at": now.Add(sessionLifetime)})
	}

	return *session.Customer, err
}

func SignOut(ctx context.Context, secret string) error {
	_, err := model.Query[models.CustomerSession]().WhereEq("hash", hash(secret)).Delete(ctx)

	return err
}

// Profile is what customers can change about themselves. Their email address
// is how the store knows them, so it isn't part of it.
type Profile struct {
	FirstName        string
	LastName         string
	Phone            string
	AcceptsMarketing bool
}

func Update(ctx context.Context, customer *models.Customer, p Profile) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		err := model.Update(ctx, customer, db.Values{
			"first_name": strings.TrimSpace(p.FirstName), "last_name": strings.TrimSpace(p.LastName), "phone": strings.TrimSpace(p.Phone),
		})
		if err != nil {
			return err
		}

		subscribed, err := Subscribed(ctx, *customer)
		if err != nil || subscribed == p.AcceptsMarketing {
			return err
		}

		if p.AcceptsMarketing {
			return marketing.Subscribe(ctx, *customer.Email, marketing.SourceAccount, "")
		}

		return marketing.Unsubscribe(ctx, *customer.Email, marketing.SourceAccount)
	})
}

// Subscribed reports whether a customer gets marketing emails from the store
// that ctx is about.
func Subscribed(ctx context.Context, customer models.Customer) (bool, error) {
	if customer.Email == nil {
		return false, nil
	}

	return marketing.Subscribed(ctx, *customer.Email)
}

// Prune deletes codes and sessions that don't work anymore.
func Prune(ctx context.Context) error {
	if _, err := model.Query[models.CustomerSignIn]().WhereLt("expires_at", date.Now(ctx)).Delete(ctx); err != nil {
		return err
	}

	_, err := model.Query[models.CustomerSession]().WhereLt("expires_at", date.Now(ctx)).Delete(ctx)

	return err
}
