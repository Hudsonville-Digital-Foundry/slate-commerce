// Package secondstep asks staff for a code after their password: from an
// authenticator app, by text, or one of their backup codes.
package secondstep

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/rate"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/texts"
)

const (
	backupCodes = 10
	// mostGuesses is how many codes someone can try in an hour.
	mostGuesses = 10
)

// Problem is something that the person has to correct.
type Problem struct{ Field, Message string }

func (p *Problem) Error() string { return p.Message }

// Of returns someone's second step, which is off when they never chose one.
func Of(ctx context.Context, userID int64) (models.SecondStep, error) {
	step, err := model.Query[models.SecondStep]().WhereEq("user_id", userID).First(ctx)
	if db.IsNotFound(err) {
		return models.SecondStep{UserID: userID}, nil
	}

	return step, err
}

// Guarded returns the IDs of everyone who needs a code to sign in.
func Guarded(ctx context.Context) ([]int64, error) {
	return db.Select[int64](ctx, "select user_id from second_steps where secret is not null or phone <> ''")
}

// Required reports whether everyone on the staff needs a second step.
func Required(ctx context.Context) (bool, error) {
	return db.SelectOne[bool](ctx, "select staff_need_second_step from stores where id = ?", models.FirstStore)
}

// Require makes everyone on the staff use a second step, or leaves it to them.
func Require(ctx context.Context, on bool) error {
	_, err := model.Query[models.Store]().WhereEq("id", models.FirstStore).Update(ctx, db.Values{"staff_need_second_step": on})

	return err
}

// Missing reports whether someone still has to set up the second step that
// everyone needs.
func Missing(ctx context.Context, userID int64) (bool, error) {
	return db.SelectOne[bool](ctx, `select staff_need_second_step and not exists (
			select 1 from second_steps where user_id = ? and (secret is not null or phone <> '')
		) from stores where id = ?`, userID, models.FirstStore)
}

// CanText reports whether the store can text codes to staff. They come from the
// first store, because an account is for all of them.
func CanText(ctx context.Context) (bool, error) {
	ctx, err := store.On(ctx, models.FirstStore)
	if err != nil {
		return false, err
	}

	number, err := texts.UpdatesNumber(ctx)

	return number != "", err
}

// StartApp makes a secret for an authenticator app. It counts once Confirm has
// seen a code from it.
func StartApp(ctx context.Context, userID int64) error {
	step, err := Of(ctx, userID)
	if err != nil {
		return err
	}

	sealed := new(crypt.NewEncrypted(newSecret()))
	if step.ID == 0 {
		step.NewSecret = sealed

		return model.Create(ctx, &step)
	}

	return model.Update(ctx, &step, db.Values{"new_secret": sealed})
}

// StartPhone texts a code to a phone that someone wants their codes on.
func StartPhone(ctx context.Context, userID int64, phone string) error {
	return sendText(ctx, newPhone(userID), phone, "phone")
}

// ConfirmApp starts using the app that sent this code.
func ConfirmApp(ctx context.Context, userID int64, typed string) (codes []string, err error) {
	if err := guess(ctx, userID); err != nil {
		return nil, err
	}

	step, err := Of(ctx, userID)
	if err != nil {
		return nil, err
	}
	if step.NewSecret == nil {
		return nil, &Problem{"code", "Start again, because this took too long."}
	}

	period, ok := matching(step.NewSecret.Value, digits(typed), date.Now(ctx))
	if !ok {
		return nil, &Problem{"code", "That isn't the code in your app. Check that the clock of your phone is right, and try the next one."}
	}

	return turnOn(ctx, step, db.Values{"secret": step.NewSecret, "new_secret": nil, "last_step": period})
}

// ConfirmPhone starts texting codes to the phone that got this one.
func ConfirmPhone(ctx context.Context, userID int64, typed string) (codes []string, err error) {
	if err := guess(ctx, userID); err != nil {
		return nil, err
	}

	phone, err := texts.CheckCode(ctx, newPhone(userID), typed)
	if err != nil {
		return nil, err
	}

	step, err := Of(ctx, userID)
	if err != nil {
		return nil, err
	}

	return turnOn(ctx, step, db.Values{"phone": phone})
}

// turnOn saves a way to get codes, and returns new backup codes for someone who
// had none.
func turnOn(ctx context.Context, step models.SecondStep, values db.Values) (codes []string, err error) {
	err = db.Transaction(ctx, func(ctx context.Context) error {
		wasOn := step.On()

		if step.ID == 0 {
			if err := model.Create(ctx, &step); err != nil {
				return err
			}
		}
		if err := model.Update(ctx, &step, values); err != nil || wasOn {
			return err
		}

		codes, err = NewBackupCodes(ctx, step.UserID)

		return err
	})
	if err != nil {
		return nil, err
	}

	return codes, rate.Clear(ctx, guesses(step.UserID))
}

// NewBackupCodes replaces the backup codes that someone has. Nobody can see them
// again later.
func NewBackupCodes(ctx context.Context, userID int64) ([]string, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) ([]string, error) {
		if _, err := backups(userID).Delete(ctx); err != nil {
			return nil, err
		}

		codes := make([]string, backupCodes)
		for i := range codes {
			letters := strings.ToLower(rand.Text()[:12])
			codes[i] = letters[:4] + "-" + letters[4:8] + "-" + letters[8:]

			if err := model.Create(ctx, &models.BackupCode{UserID: userID, Hash: digest(userID, codes[i])}); err != nil {
				return nil, err
			}
		}

		return codes, nil
	})
}

// BackupCodesLeft counts the backup codes that someone hasn't used.
func BackupCodesLeft(ctx context.Context, userID int64) (int, error) {
	return backups(userID).Count(ctx)
}

// TurnOff lets someone sign in with only their password again.
func TurnOff(ctx context.Context, userID int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := backups(userID).Delete(ctx); err != nil {
			return err
		}

		_, err := model.Query[models.SecondStep]().WhereEq("user_id", userID).Delete(ctx)

		return err
	})
}

// Text sends a code to the phone of someone who is signing in.
func Text(ctx context.Context, step models.SecondStep) error {
	if step.Phone == "" {
		return &Problem{"code", "Your account has no phone number for codes."}
	}

	return sendText(ctx, signingIn(step.UserID), step.Phone, "code")
}

func sendText(ctx context.Context, owner, phone, field string) error {
	ctx, err := store.On(ctx, models.FirstStore)
	if err != nil {
		return err
	}

	err = texts.SendCode(ctx, owner, phone)
	if problem, ok := errors.AsType[*texts.Problem](err); ok {
		return &Problem{field, problem.Message}
	}

	return err
}

// Check uses up a code, from wherever it came.
func Check(ctx context.Context, step models.SecondStep, typed string) error {
	if err := guess(ctx, step.UserID); err != nil {
		return err
	}

	right, err := matches(ctx, step, typed)
	if err != nil {
		return err
	}
	if !right {
		return &Problem{"code", "That code isn't right, or it doesn't work anymore. Try a new one."}
	}

	return rate.Clear(ctx, guesses(step.UserID))
}

func matches(ctx context.Context, step models.SecondStep, typed string) (bool, error) {
	code := digits(typed)
	if len(code) != codeLength || len(code) != len(strings.Join(strings.Fields(typed), "")) {
		used, err := backups(step.UserID).WhereEq("hash", digest(step.UserID, typed)).Delete(ctx)

		return used == 1, err
	}

	if step.Secret != nil {
		if period, ok := matching(step.Secret.Value, code, date.Now(ctx)); ok {
			// A code works once, also for two people who type it at the same time...
			fresh, err := model.Query[models.SecondStep]().WhereEq("id", step.ID).WhereLt("last_step", period).Update(ctx, db.Values{"last_step": period})

			return fresh == 1, err
		}
	}

	if step.Phone == "" {
		return false, nil
	}

	_, err := texts.CheckCode(ctx, signingIn(step.UserID), code)
	if _, ok := errors.AsType[*texts.Problem](err); ok {
		return false, nil
	}

	return err == nil, err
}

// guess counts an attempt. Whoever gets here knows the password already, so this
// can't lock out a colleague whose password is safe.
func guess(ctx context.Context, userID int64) error {
	_, err := rate.Attempt(ctx, guesses(userID), rate.PerHour(mostGuesses))
	if _, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
		return &Problem{"code", "That's a lot of wrong codes. Wait a few minutes, and try again."}
	}

	return err
}

func backups(userID int64) *model.Builder[models.BackupCode] {
	return model.Query[models.BackupCode]().WhereEq("user_id", userID)
}

func guesses(userID int64) string { return "second-step:" + strconv.FormatInt(userID, 10) }

func signingIn(userID int64) string { return "staff:" + strconv.FormatInt(userID, 10) }

func newPhone(userID int64) string { return "staff-phone:" + strconv.FormatInt(userID, 10) }

// Backup codes are long and random, so a fast hash is enough.
func digest(userID int64, code string) string {
	letters := strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' {
			return -1
		}

		return r
	}, strings.ToLower(strings.TrimSpace(code)))
	sum := sha256.Sum256([]byte(strconv.FormatInt(userID, 10) + ":" + letters))

	return hex.EncodeToString(sum[:])
}
