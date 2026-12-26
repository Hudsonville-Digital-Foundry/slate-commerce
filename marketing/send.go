package marketing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	batch = 20
	// An email that is still being sent after this may be sent again. Its ID
	// stays the same, so that Resend doesn't deliver it twice. Others may.
	lease = 5 * time.Minute
	// shift leaves time for the rest of the work, which runs every minute.
	shift = 45 * time.Second
	// pause is how long to leave a provider alone that has had enough.
	pause = time.Minute
)

// backoff is how long to wait after each failed attempt.
var backoff = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour}

// unsent is every status of an email that still has to go out, in the order
// that they are sent in.
var unsent = []string{models.MessageWaiting, models.MessagePlanned, models.MessageQueued}

const notAnymore = "They don't want marketing emails anymore."

// errBusy means that the provider takes no more emails for now.
var errBusy = errors.New("the mail provider asked to wait")

// sendDue sends what is due, for as long as a run may take. Campaigns are
// large and can wait, so emails that belong to a moment go first.
func sendDue(ctx context.Context) error {
	for until := time.Now().Add(shift); time.Now().Before(until); {
		messages, err := claimNext(ctx)
		if err != nil || len(messages) == 0 {
			return err
		}

		for i, message := range messages {
			if err := ctx.Err(); err != nil {
				return err
			}

			err := deliver(ctx, message)
			if errors.Is(err, errBusy) {
				return postpone(ctx, messages[i:], err)
			}
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func claimNext(ctx context.Context) (messages []models.MarketingMessage, err error) {
	for _, status := range unsent {
		if messages, err = claim(ctx, status); err != nil || len(messages) > 0 {
			break
		}
	}

	return messages, err
}

func claim(ctx context.Context, status string) ([]models.MarketingMessage, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) ([]models.MarketingMessage, error) {
		now := date.Now(ctx)

		due, err := model.Query[models.MarketingMessage]().
			WhereEq("status", status).WhereLe("next_attempt_at", now).
			OrderBy("next_attempt_at").OrderBy("id").
			Limit(batch).LockForUpdate().SkipLocked().Get(ctx)
		if err != nil || len(due) == 0 {
			return nil, err
		}

		_, err = model.Query[models.MarketingMessage]().WhereIn("id", model.Keys(due)).
			Update(ctx, db.Values{"next_attempt_at": now.Add(lease)})
		if err != nil {
			return nil, err
		}

		return due, model.LoadMany(ctx, due, "marketing_flow", "marketing_flow_step", "marketing_campaign", "cart")
	})
}

// postpone gives messages back when the provider is busy. It isn't their
// fault, so it doesn't count as an attempt.
func postpone(ctx context.Context, messages []models.MarketingMessage, reason error) error {
	_, err := model.Query[models.MarketingMessage]().WhereIn("id", model.Keys(messages)).
		WhereIn("status", unsent).
		Update(ctx, db.Values{"next_attempt_at": date.Now(ctx).Add(pause), "reason": reason.Error()})

	return err
}

func deliver(ctx context.Context, message models.MarketingMessage) error {
	ctx, err := store.On(ctx, message.StoreID)
	if err != nil {
		return err
	}

	email, unwanted, err := write(ctx, message)

	subject := ""
	if err == nil && unwanted == "" {
		subject = email.Build().Subject
		err = send(ctx, message.Email, message.Token, email)
	}

	values := db.Values{"attempts": message.Attempts + 1, "reason": unwanted, "subject": subject}

	switch rejected, _ := errors.AsType[*mail.RejectedError](err); {
	case ctx.Err() != nil:
		return ctx.Err()
	case unwanted != "":
		values["status"] = models.MessageSkipped
	case err == nil:
		values["status"], values["sent_at"] = models.MessageSent, date.Now(ctx)
	case rejected != nil && rejected.Status == http.StatusTooManyRequests:
		return fmt.Errorf("%w: %w", errBusy, err)
	case rejected != nil && rejected.Permanent(), message.Attempts >= len(backoff):
		values["status"], values["reason"] = models.MessageFailed, err.Error()
	default:
		values["reason"], values["next_attempt_at"] = err.Error(), date.Now(ctx).Add(backoff[message.Attempts])
	}

	return model.Update(ctx, &message, values)
}

func send(ctx context.Context, to, key string, email mail.Mailable) error {
	mailer, err := mailTo(ctx, to)
	if err != nil {
		return err
	}

	rendered, err := mailer.Render(ctx, email)
	if err != nil {
		return err
	}

	rendered.ID = "marketing-" + key

	return mailer.SendEmail(ctx, rendered)
}

// write makes the email for a message, or says why it isn't wanted anymore.
func write(ctx context.Context, message models.MarketingMessage) (email mail.Mailable, unwanted string, err error) {
	patience := latest
	if message.Status == models.MessageQueued {
		patience = latestCampaign
	}
	if message.CreatedAt.Before(date.Now(ctx).Add(-patience)) {
		return nil, "It was too late to send this.", nil
	}

	suppressed, err := Suppressed(ctx, message.Email)
	if err != nil {
		return nil, "", err
	}
	if suppressed {
		return nil, "This address gets no marketing emails.", nil
	}

	if message.Status == models.MessageQueued {
		return campaignEmail(ctx, message)
	}

	if message.MarketingFlow == nil || message.MarketingFlowStep == nil || !message.MarketingFlow.Active {
		return nil, "The flow was switched off, or this email was deleted.", nil
	}

	if message.Status == models.MessagePlanned {
		return flowEmail(ctx, message)
	}

	return cartEmail(ctx, message)
}
