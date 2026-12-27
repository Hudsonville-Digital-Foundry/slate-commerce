package texts

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/texting"
)

// Where someone agreed to texts, or stopped them.
const (
	SourceText    = "text"
	SourceAccount = "account"
	SourceStaff   = "staff"
	// SourceService is when the text service says that a number is blocked.
	SourceService = "service"
)

const (
	// A number that doesn't answer gets this many invitations at most, and one
	// customer can have this many numbers invited. Anyone can type any number.
	mostInvites = 3
	inviteEvery = 24 * time.Hour

	answerWithin = time.Hour
	// The law allows one last text after STOP, if it comes at once.
	stoppedWithin = 5 * time.Minute
)

// ErrNoService is for webhooks of a module that sends no texts.
var ErrNoService = errors.New("this module sends no texts")

// Heard takes in what a text service tells: what someone texted to the store,
// or that a text didn't arrive. The query is what follows the question mark in
// the address that it called.
func Heard(ctx context.Context, service, query string, header http.Header, body []byte) error {
	provider, ok := module.From(ctx).Texter(service)
	if !ok {
		return ErrNoService
	}

	// The service signs the address that it was given, not what a proxy made of it...
	address := WebhookURL(ctx, service)
	if query != "" {
		address += "?" + query
	}

	event, err := provider.Receive(ctx, address, header, body)
	if err != nil {
		return err
	}

	if event.Reply != nil {
		ctx, to, err := lineAt(ctx, event.Reply.To)
		if err != nil {
			return err
		}

		return replied(ctx, service, *event.Reply, to)
	}

	if event.Failure != nil {
		message, _ := strconv.ParseInt(strings.TrimPrefix(query, "message="), 10, 64)

		return failed(ctx, message, *event.Failure)
	}

	return nil
}

func replied(ctx context.Context, service string, reply texting.Reply, to line) error {
	phone := ParsePhone(reply.From)
	if phone == "" {
		return nil
	}

	settings, err := LoadSettings(ctx)
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		result, err := db.Exec(ctx, `
			insert into text_replies (store_id, provider, ref, phone, body, created_at, updated_at) values (?, ?, ?, ?, ?, ?, ?)
			on conflict (provider, ref) do nothing`, store.From(ctx).ID, service, reply.Ref, phone, reply.Body, date.Now(ctx), date.Now(ctx))
		if err != nil {
			return err
		}
		if added, err := result.RowsAffected(); err != nil || added == 0 {
			return err
		}

		name := store.From(ctx).Name
		answer := func(kind, body string, within time.Duration) error {
			if reply.Answered {
				return nil
			}

			return plan(ctx, models.TextMessage{Key: kind + ":" + service + ":" + reply.Ref, Phone: phone, Kind: kind, Body: body, Updates: !to.marketing, ExpiresAt: date.Now(ctx).Add(within)})
		}

		switch word := meaning(reply.Body); {
		case word == stop:
			if err := stopLine(ctx, to, phone, SourceText); err != nil {
				return err
			}

			gone := "You get no more texts from " + name + "."
			if !to.marketing {
				gone = "You get no more texts from " + name + " about your orders, your repairs, or signing in."
			}

			return answer(models.TextStopped, gone, stoppedWithin)

		case word == help:
			return answer(models.TextHelp, name+": see "+store.From(ctx).SiteURL+" or ask us in the store. Message and data rates may apply. Reply STOP to stop.", answerWithin)

		case word == start && !to.marketing:
			return allowUpdates(ctx, phone)

		case to.marketing && (word == start || strings.EqualFold(strings.Trim(reply.Body, " .!\"'\n"), settings.Keyword)):
			if word == start && to.updates {
				if err := allowUpdates(ctx, phone); err != nil {
					return err
				}
			}

			joined, err := join(ctx, phone, Wording(ctx, settings), word == start)
			if err != nil || !joined {
				return err
			}

			return answer(models.TextJoined, name+": you get our texts now. How often we text varies. Message and data rates may apply. Reply HELP for help and STOP to stop.", answerWithin)
		}

		return nil
	})
}

// join grants texts to the phone that asked for them. START only counts for
// someone who saw what they agree to before.
func join(ctx context.Context, phone, wording string, again bool) (bool, error) {
	subscription, err := lock(ctx, phone, !again)
	if err != nil || subscription == nil {
		return false, err
	}

	if subscription.Granted && subscription.InvitedCustomerID == nil {
		return false, nil
	}

	// Someone who only got texts about an order never agreed to marketing...
	if again && subscription.JoinedAt == nil && subscription.InvitedAt == nil && subscription.InvitedCustomerID == nil {
		return false, nil
	}

	now := date.Now(ctx)
	values := db.Values{"granted": true, "joined_at": now, "invites": 0, "invited_customer_id": nil}

	if invited := subscription.InvitedCustomerID; invited != nil {
		// Someone with a new phone gets texts about their points only there...
		_, err := subscriptions(ctx).WhereEq("customer_id", *invited).WhereRaw("id <> ?", subscription.ID).
			Update(ctx, db.Values{"customer_id": nil})
		if err != nil {
			return false, err
		}

		values["customer_id"] = *invited
	}

	if err := model.Update(ctx, subscription, values); err != nil {
		return false, err
	}

	return true, model.Create(ctx, &models.TextConsent{StoreID: subscription.StoreID, Phone: phone, Granted: true, Source: SourceText, Wording: wording})
}

// subscriptions are those of the store that ctx is about.
func subscriptions(ctx context.Context) *model.Builder[models.TextSubscription] {
	return model.Query[models.TextSubscription]().WhereEq("store_id", store.From(ctx).ID)
}

func lock(ctx context.Context, phone string, add bool) (*models.TextSubscription, error) {
	if add {
		_, err := db.Exec(ctx, "insert into text_subscriptions (store_id, phone, created_at, updated_at) values (?, ?, ?, ?) on conflict (store_id, phone) do nothing",
			store.From(ctx).ID, phone, date.Now(ctx), date.Now(ctx))
		if err != nil {
			return nil, err
		}
	}

	subscription, err := subscriptions(ctx).WhereEq("phone", phone).LockForUpdate().First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}

	return &subscription, err
}

// StopAll ends everything that the store that ctx is about texts to a number.
func StopAll(ctx context.Context, phone, source string) error {
	return stopLine(ctx, line{marketing: true, updates: true}, phone, source)
}

func stopLine(ctx context.Context, from line, phone, source string) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if from.updates {
			if err := stopUpdates(ctx, phone, source); err != nil {
				return err
			}
		}
		if from.marketing {
			return Stop(ctx, phone, source)
		}

		return nil
	})
}

// Stop ends the marketing texts of the store that ctx is about to a number, also
// when it never got any.
func Stop(ctx context.Context, phone, source string) error {
	if phone = ParsePhone(phone); phone == "" {
		return &Problem{"phone", "Enter a phone number, with its country if it isn't in North America."}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		subscription, err := lock(ctx, phone, true)
		if err != nil || !subscription.Granted && subscription.StoppedAt != nil {
			return err
		}

		err = model.Update(ctx, subscription, db.Values{"granted": false, "stopped_at": date.Now(ctx), "invited_customer_id": nil})
		if err != nil {
			return err
		}

		return model.Create(ctx, &models.TextConsent{StoreID: subscription.StoreID, Phone: phone, Source: source})
	})
}

const (
	// NotAsked is a customer who hasn't entered a number.
	NotAsked = "none"
	// Invited is one whose phone has yet to answer.
	Invited = "invited"
	// Joined is one who gets texts.
	Joined = "joined"
	// Stopped is one who has to text START to get texts again.
	Stopped = "stopped"
)

// StatusOf returns whether a customer gets texts, and at which number.
func StatusOf(ctx context.Context, customerID int64) (status, phone string, err error) {
	found, err := subscriptions(ctx).WhereRaw("(customer_id = ? or invited_customer_id = ?)", customerID, customerID).
		OrderByRaw("(invited_customer_id = ?) is true desc, updated_at desc", customerID).Limit(1).Get(ctx)
	if err != nil || len(found) == 0 {
		return NotAsked, "", err
	}

	s := found[0]

	switch invited := s.InvitedCustomerID != nil && *s.InvitedCustomerID == customerID; {
	case s.StoppedAt != nil && !s.Granted:
		return Stopped, s.Phone, nil
	case invited:
		return Invited, s.Phone, nil
	}

	return Joined, s.Phone, nil
}

// PhoneStatus says whether a phone gets the texts of a store.
type PhoneStatus struct {
	StoreID int64  `json:"store_id"`
	Phone   string `json:"phone"`
	Status  string `json:"status"`
	// Since is when they joined, stopped, or were asked.
	Since *time.Time `json:"since"`
}

// PhonesOf returns the numbers of a customer that a store has heard from or
// asked, in every store. A number can belong to them without a link, such as
// when they share it with someone or stopped before Slate knew whose it was.
func PhonesOf(ctx context.Context, customer models.Customer) ([]PhoneStatus, error) {
	phones, err := db.Select[PhoneStatus](ctx, `
		select store_id, phone, status, case status when ? then stopped_at when ? then invited_at else joined_at end as since
		from (
			select s.*, case
				when not granted and stopped_at is not null then ?
				when invited_customer_id = ? then ?
				when granted then ?
			end as status
			from text_subscriptions s where customer_id = ? or invited_customer_id = ? or phone = ?
		) s where status is not null order by store_id, updated_at desc`,
		Stopped, Invited, Stopped, customer.ID, Invited, Joined, customer.ID, customer.ID, ParsePhone(customer.Phone))

	return append([]PhoneStatus{}, phones...), err
}

// Invite asks the phone that a customer entered whether it wants texts.
func Invite(ctx context.Context, customerID int64, phone string) error {
	if phone = ParsePhone(phone); phone == "" {
		return &Problem{"phone", "Enter a mobile number, with its country if it isn't in North America."}
	}

	settings, err := LoadSettings(ctx)
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		// Two requests at once mustn't both be the last one that is allowed...
		if _, err := model.Query[models.Customer]().LockForUpdate().Find(ctx, customerID); err != nil {
			return err
		}

		subscription, err := lock(ctx, phone, true)
		if err != nil {
			return err
		}

		if subscription.Granted && subscription.CustomerID != nil && *subscription.CustomerID == customerID {
			return nil
		}

		pending, err := subscriptions(ctx).WhereEq("invited_customer_id", customerID).WhereRaw("id <> ?", subscription.ID).Count(ctx)
		if err != nil {
			return err
		}

		now := date.Now(ctx)

		switch stopped := !subscription.Granted && subscription.StoppedAt != nil; {
		case pending >= mostInvites:
			return &Problem{"phone", "You've tried a lot of numbers. Reply to one of the texts we sent you."}
		case stopped:
			// Services don't deliver to a number that sent STOP, so its owner has to begin...
			return model.Update(ctx, subscription, db.Values{"invited_customer_id": customerID})
		case subscription.Invites >= mostInvites, subscription.InvitedAt != nil && subscription.InvitedAt.After(now.Add(-inviteEvery)):
			return &Problem{"phone", "We've already texted this number. Reply " + settings.Keyword + " to that text."}
		}

		err = model.Update(ctx, subscription, db.Values{"invited_customer_id": customerID, "invited_at": now, "invites": subscription.Invites + 1})
		if err != nil {
			return err
		}

		return plan(ctx, models.TextMessage{
			Key: fmt.Sprintf("invite:%s:%d", phone, now.Unix()), Phone: phone, Kind: models.TextInvite, ExpiresAt: now.Add(answerWithin),
			Body: store.From(ctx).Name + ": reply " + settings.Keyword + " to get our marketing texts. How often we text varies. Message and data rates may apply. Reply HELP for help and STOP to stop.",
		})
	})
}

// StopFor ends the texts that a customer gets or was asked about.
func StopFor(ctx context.Context, customerID int64) error {
	phones, err := subscriptions(ctx).WhereRaw("(customer_id = ? or invited_customer_id = ?)", customerID, customerID).
		Pluck[string](ctx, "phone")
	if err != nil {
		return err
	}

	for _, phone := range phones {
		subscription, err := subscriptions(ctx).WhereEq("phone", phone).First(ctx)
		if err != nil {
			return err
		}

		// Who only typed a number can't stop the texts of its owner...
		if subscription.CustomerID == nil || *subscription.CustomerID != customerID {
			if err := model.Update(ctx, &subscription, db.Values{"invited_customer_id": nil}); err != nil {
				return err
			}

			continue
		}

		if err := Stop(ctx, phone, SourceAccount); err != nil {
			return err
		}
	}

	return nil
}
