package marketing

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const (
	batch = 20
	// An email that is still being sent after this may be sent again. Its ID
	// stays the same, so that Resend doesn't deliver it twice.
	lease = 5 * time.Minute
)

// backoff is how long to wait after each failed attempt.
var backoff = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour}

func sendDue(ctx context.Context) error {
	for {
		messages, err := claim(ctx)
		if err != nil || len(messages) == 0 {
			return err
		}

		for _, message := range messages {
			if err := ctx.Err(); err != nil {
				return err
			}

			if err := deliver(ctx, message); err != nil {
				return err
			}
		}
	}
}

func claim(ctx context.Context) ([]models.MarketingMessage, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) ([]models.MarketingMessage, error) {
		now := date.Now(ctx)

		due, err := model.Query[models.MarketingMessage]().
			WhereEq("status", models.MessageWaiting).WhereLe("next_attempt_at", now).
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

		return due, model.LoadMany(ctx, due, "marketing_flow", "marketing_flow_step", "cart")
	})
}

func deliver(ctx context.Context, message models.MarketingMessage) error {
	email, unwanted, err := write(ctx, message)

	if err == nil && unwanted == "" {
		err = send(ctx, message.Email, message.Token, email)
	}

	values := db.Values{"attempts": message.Attempts + 1, "reason": unwanted, "subject": email.Subject}

	switch rejected, _ := errors.AsType[*mail.RejectedError](err); {
	case ctx.Err() != nil:
		return ctx.Err()
	case unwanted != "":
		values["status"] = models.MessageSkipped
	case err == nil:
		values["status"], values["sent_at"] = models.MessageSent, date.Now(ctx)
	case rejected != nil && rejected.Permanent(), message.Attempts >= len(backoff):
		values["status"], values["reason"] = models.MessageFailed, err.Error()
	default:
		values["reason"], values["next_attempt_at"] = err.Error(), date.Now(ctx).Add(backoff[message.Attempts])
	}

	return model.Update(ctx, &message, values)
}

func send(ctx context.Context, to, key string, email Email) error {
	mailer := mail.To(mail.Addr(to))

	rendered, err := mailer.Render(ctx, email)
	if err != nil {
		return err
	}

	rendered.ID = "marketing-" + key

	return mailer.SendEmail(ctx, rendered)
}

// write makes the email for a message, or says why it isn't wanted anymore.
func write(ctx context.Context, message models.MarketingMessage) (email Email, unwanted string, err error) {
	if message.CreatedAt.Before(date.Now(ctx).Add(-latest)) {
		return email, "It was too late to send this.", nil
	}

	if message.MarketingFlow == nil || message.MarketingFlowStep == nil || !message.MarketingFlow.Active {
		return email, "The flow was switched off, or this email was deleted.", nil
	}

	suppressed, err := Suppressed(ctx, message.Email)
	if err != nil {
		return email, "", err
	}
	if suppressed {
		return email, "They unsubscribed.", nil
	}

	return cartEmail(ctx, message)
}
