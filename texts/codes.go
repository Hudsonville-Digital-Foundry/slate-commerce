package texts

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
	"go.laravel.com/rate"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/texting"
)

const (
	codeLifetime = 15 * time.Minute
	mostGuesses  = 5
	// mostCodes is how many codes one phone gets in an hour.
	mostCodes = 6
)

// SendCode texts a new code to a phone. The owner says whose it is and what for,
// and only the last code of an owner works.
func SendCode(ctx context.Context, owner, phone string) error {
	number := ParsePhone(phone)
	if number == "" {
		return &Problem{"phone", "Enter a mobile number, with its country if it isn't in North America."}
	}

	picked, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", picked)

	now := date.Now(ctx)
	_, err = db.Exec(ctx, `
		insert into text_codes (owner, phone, hash, attempts, expires_at, created_at, updated_at) values (?, ?, ?, 0, ?, ?, ?)
		on conflict (owner) do update set phone = excluded.phone, hash = excluded.hash, attempts = 0, expires_at = excluded.expires_at, updated_at = excluded.updated_at`,
		owner, number, hashCode(owner, code), now.Add(codeLifetime), now, now)
	if err != nil {
		return err
	}

	return TextCode(ctx, number, code, codeLifetime)
}

// CheckCode uses up the code of an owner, and returns the phone that it went to.
func CheckCode(ctx context.Context, owner, typed string) (phone string, err error) {
	var problem error

	err = db.Transaction(ctx, func(ctx context.Context) error {
		code, err := model.Query[models.PhoneCode]().WhereEq("owner", owner).LockForUpdate().First(ctx)
		if db.IsNotFound(err) || err == nil && (code.Attempts >= mostGuesses || !code.ExpiresAt.After(date.Now(ctx))) {
			problem = &Problem{"code", "This code doesn't work anymore. Ask for a new one."}

			return nil
		}
		if err != nil {
			return err
		}

		digits := strings.Map(func(r rune) rune {
			if r < '0' || r > '9' {
				return -1
			}

			return r
		}, typed)
		if subtle.ConstantTimeCompare([]byte(hashCode(owner, digits)), []byte(code.Hash)) != 1 {
			problem = &Problem{"code", "That isn't the code we sent. Check it and try again."}

			// This has to be saved, so it can't fail the transaction...
			return model.Update(ctx, &code, db.Values{"attempts": code.Attempts + 1})
		}

		phone = code.Phone

		return model.Delete(ctx, &code)
	})

	return phone, errors.Join(err, problem)
}

func hashCode(owner, code string) string {
	sum := sha256.Sum256([]byte(owner + ":" + code))

	return hex.EncodeToString(sum[:])
}

// PruneCodes deletes codes that don't work anymore.
func PruneCodes(ctx context.Context) error {
	_, err := model.Query[models.PhoneCode]().WhereLt("expires_at", date.Now(ctx)).Delete(ctx)

	return err
}

// TextCode texts a code right away, because someone is waiting for it. It isn't
// kept with the other texts, so that staff can't read it.
func TextCode(ctx context.Context, phone, code string, lifetime time.Duration) error {
	service, provider, err := module.From(ctx).Texts(ctx)
	if err != nil {
		return err
	}

	from, err := UpdatesNumber(ctx)
	if err != nil {
		return err
	}
	if provider == nil || from == "" {
		return &Problem{"phone", "This store can't text codes right now."}
	}

	if err := reachable(ctx, "phone", phone); err != nil {
		return err
	}

	// Every text costs money, and nobody should be able to flood a phone...
	if _, err := rate.Attempt(ctx, "text-code:"+phone, rate.PerHour(mostCodes)); err != nil {
		if _, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return &Problem{"phone", "We've texted this number several codes. Use the last one, or try again later."}
		}

		return err
	}

	now := date.Now(ctx)
	message := models.TextMessage{
		StoreID: store.From(ctx).ID, Key: "code:" + rand.Text(), Phone: phone, Kind: models.TextCode, Body: "A code to sign in with", Updates: true,
		Status: models.TextSending, NextAttemptAt: now, ExpiresAt: now.Add(lifetime),
	}
	if err := model.Create(ctx, &message); err != nil {
		return err
	}

	body := fmt.Sprintf("%s: your code is %s. It works for %d minutes. Don't share it with anyone.", store.From(ctx).Name, code, int(lifetime.Minutes()))
	err = provider.Send(ctx, address(ctx, service.ID, from, message, body))
	if err == nil {
		return finish(ctx, message, db.Values{"status": models.TextSent, "sent_at": date.Now(ctx)})
	}

	reason, is := unsure+" "+err.Error(), false
	if refused, ok := errors.AsType[*texting.Refused](err); ok {
		reason, is = refused.Message, refused.Blocked
	}

	return errors.Join(
		&Problem{"phone", "We couldn't text this number. Check it, or try again in a moment."},
		finish(ctx, message, db.Values{"status": models.TextFailed, "reason": reason}), blocked(ctx, message, is),
	)
}
