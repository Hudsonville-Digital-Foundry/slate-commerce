package texts

import (
	"cmp"
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/modules/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/texting"
)

const (
	// shift leaves time for the rest of the work, which runs every minute.
	shift = 45 * time.Second
	// pause is how long to leave a service alone that has had enough.
	pause = time.Minute
	// A text that is still being sent after this got lost with its server.
	lost = 5 * time.Minute
	// latest is how late a text may be.
	latest = 24 * time.Hour

	batch = 500

	unsure = "We don't know whether this arrived, so Slate didn't send it again."

	unsubscribed = "This number doesn't get texts anymore."
)

// answers are the kinds of texts that someone waits for, at any time of the day.
// So are all those that aren't marketing.
var answers = []string{models.TextInvite, models.TextJoined, models.TextStopped, models.TextHelp}

// sender is a store that can text people. Its context is about that store.
type sender struct {
	ctx      context.Context
	settings models.TextSettings
	number   string
	// updates is the number for texts that aren't marketing.
	updates string
	// opened says that it is a time of the day to write to people.
	opened bool
}

func senders(ctx context.Context, provider texting.Provider) ([]sender, error) {
	stores, err := store.All(ctx)
	if err != nil {
		return nil, err
	}

	ready := []sender{}
	for _, shop := range stores {
		s := sender{ctx: store.With(ctx, shop)}

		if s.number, err = Number(s.ctx, provider); err != nil {
			return nil, err
		}
		if s.number == "" {
			continue
		}
		if s.settings, err = LoadSettings(s.ctx); err != nil {
			return nil, err
		}
		s.updates = cmp.Or(s.settings.UpdatesNumber, s.number)
		if s.opened, err = open(s.ctx, s.settings); err != nil {
			return nil, err
		}

		ready = append(ready, s)
	}

	return ready, nil
}

// Work plans the texts whose time it is, and sends them.
func Work(ctx context.Context) error {
	service, provider, err := module.From(ctx).Texts(ctx)
	if err != nil || provider == nil {
		return err
	}

	ready, err := senders(ctx, provider)
	if err != nil {
		return err
	}

	// A campaign that fails mustn't keep others from their birthday...
	var failures []error
	for _, s := range ready {
		failures = append(failures, recognize(s.ctx))
		if s.opened {
			failures = append(failures, planBirthdays(s.ctx, s.settings), planRewards(s.ctx, s.settings), startCampaigns(s.ctx))
		}
	}

	return errors.Join(errors.Join(failures...), sendDue(ctx, service.ID, provider, ready), finishCampaigns(ctx))
}

// Backlog counts the texts that still have to go out, for the system monitor.
func Backlog(ctx context.Context) (monitor.Counts, error) {
	total := monitor.Counts{}

	provider, err := Service(ctx)
	if err != nil || provider == nil {
		return total, err
	}

	ready, err := senders(ctx, provider)
	if err != nil {
		return total, err
	}

	for _, s := range ready {
		// What waits for the morning isn't late...
		counts, err := db.SelectOne[monitor.Counts](ctx, `
			select count(*) filter (where status = 'waiting') as waiting, count(*) filter (where status = 'sending') as running,
				count(*) filter (where status = 'failed') as failed,
				min(next_attempt_at) filter (where status = 'waiting' and next_attempt_at <= ? and (? or updates)) as oldest
			from text_messages where store_id = ? and (status in ('waiting', 'sending') or status = 'failed' and updated_at > ?)`,
			date.Now(ctx), s.opened, store.From(s.ctx).ID, date.Now(ctx).Add(-latest))
		if err != nil {
			return total, err
		}

		total.Waiting, total.Running, total.Failed = total.Waiting+counts.Waiting, total.Running+counts.Running, total.Failed+counts.Failed
		if counts.Oldest != nil && (total.Oldest == nil || counts.Oldest.Before(*total.Oldest)) {
			total.Oldest = counts.Oldest
		}
	}

	return total, nil
}

// recognize finds the customer of a number that joined at the counter, when
// exactly one has it.
func recognize(ctx context.Context) error {
	storeID := store.From(ctx).ID

	_, err := db.Exec(ctx, `
		update text_subscriptions s set customer_id = m.customer_id, updated_at = ?
		from (
			select n.id, min(c.id) as customer_id from text_subscriptions n
			join customers c on c.phone <> '' and right(regexp_replace(c.phone, '\D', '', 'g'), 10) = right(n.phone, 10)
			where n.store_id = ? and n.granted and n.customer_id is null
			group by n.id having count(*) = 1
		) m
		where s.id = m.id and not exists (select 1 from text_subscriptions t where t.store_id = s.store_id and t.customer_id = m.customer_id)
			and not exists (
				select 1 from text_subscriptions t where t.store_id = s.store_id and t.id < s.id and t.granted and t.customer_id is null and right(t.phone, 10) = right(s.phone, 10)
			)`, date.Now(ctx), storeID)

	return err
}

func plan(ctx context.Context, message models.TextMessage) error {
	now := date.Now(ctx)

	_, err := db.Exec(ctx, `
		insert into text_messages (store_id, key, phone, kind, body, updates, next_attempt_at, expires_at, created_at, updated_at)
		values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) on conflict (store_id, key) do nothing`,
		store.From(ctx).ID, message.Key, message.Phone, message.Kind, message.Body, message.Updates, now, message.ExpiresAt, now, now)

	return err
}

func planBirthdays(ctx context.Context, settings models.TextSettings) error {
	if settings.BirthdaySince == nil {
		return nil
	}

	now := date.Now(ctx)

	_, err := db.Exec(ctx, `
		insert into text_messages (store_id, key, phone, kind, body, next_attempt_at, expires_at, created_at, updated_at)
		select s.store_id, 'birthday:' || c.id || ':' || extract(year from b.day)::bigint, s.phone, ?, ?, ?, ?, ?, ?
		from (select date_trunc('day', ?::timestamptz at time zone ?::text) as day) b
		join customers c on `+models.OnBirthday+`
		join text_subscriptions s on s.customer_id = c.id and s.store_id = ? and s.granted
		on conflict (store_id, key) do nothing`,
		models.TextBirthday, settings.BirthdayText, now, now.Add(time.Hour), now, now, now, settings.TimeZone, store.From(ctx).ID)

	return err
}

// planRewards tells people when they have enough points for something, once
// for each reward until they spend points.
func planRewards(ctx context.Context, settings models.TextSettings) error {
	if settings.RewardSince == nil {
		return nil
	}

	if on, err := module.Enabled(ctx, rewards.ID); err != nil || !on {
		return err
	}

	enough, err := db.Select[struct {
		Key    string
		Phone  string
		Points int64
		Reward string
	}](ctx, `
		select f.key, f.phone, f.points, f.reward from (
			select 'reward:' || c.id || ':' || r.id || ':' || spent.last as key, s.phone, a.points, r.name as reward, s.store_id
			from text_subscriptions s join customers c on c.id = s.customer_id
			join reward_accounts a on a.store_id = s.store_id and a.customer_id = c.id
			cross join lateral (select id, name from rewards where store_id = s.store_id and active and points <= a.points order by points desc, id limit 1) r
			cross join lateral (
				select coalesce(max(id), 0) as last from points_entries where store_id = s.store_id and customer_id = c.id and kind = 'redeemed'
			) spent
			where s.store_id = ? and s.granted and exists (
				select 1 from points_entries p where p.store_id = s.store_id and p.customer_id = c.id and p.points > 0 and p.kind not in ('imported', 'returned')
					and p.id > spent.last and p.created_at > greatest(s.joined_at, ?)
			)
		) f
		where not exists (select 1 from text_messages m where m.store_id = f.store_id and m.key = f.key)
		order by f.key limit ?`, store.From(ctx).ID, *settings.RewardSince, batch)
	if err != nil {
		return err
	}

	for _, e := range enough {
		body := strings.NewReplacer("{points}", strconv.FormatInt(e.Points, 10), "{reward}", e.Reward).Replace(settings.RewardText)

		err := plan(ctx, models.TextMessage{Key: e.Key, Phone: e.Phone, Kind: models.TextReward, Body: body, ExpiresAt: date.Now(ctx).Add(time.Hour)})
		if err != nil {
			return err
		}
	}

	return nil
}

func sendDue(ctx context.Context, service string, provider texting.Provider, ready []sender) error {
	now := date.Now(ctx)

	for _, overdue := range []struct {
		status, change, reason, moment string
		before                         time.Time
	}{
		{models.TextSending, models.TextFailed, unsure, "updated_at", now.Add(-lost)},
		{models.TextWaiting, models.TextSkipped, "It was too late to send this.", "expires_at", now},
	} {
		_, err := model.Query[models.TextMessage]().WhereEq("status", overdue.status).WhereLt(overdue.moment, overdue.before).
			Update(ctx, db.Values{"status": overdue.change, "reason": overdue.reason})
		if err != nil {
			return err
		}
	}

	// The stores take turns, so that a long campaign of one doesn't hold up the
	// others...
	busy := true
	for until := time.Now().Add(shift); busy && time.Now().Before(until) && ctx.Err() == nil; {
		busy = false
		for _, s := range ready {
			message, err := claim(s.ctx, s.opened)
			if err != nil {
				return err
			}
			if message == nil {
				continue
			}

			busy = true
			if err := deliver(s, service, provider, *message); err != nil {
				return err
			}
		}
	}

	return ctx.Err()
}

// claim takes the next text. It is marked before it goes out, so that no text
// goes out twice, whatever happens to this server.
func claim(ctx context.Context, opened bool) (*models.TextMessage, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (*models.TextMessage, error) {
		due := model.Query[models.TextMessage]().WhereEq("store_id", store.From(ctx).ID).WhereEq("status", models.TextWaiting).WhereLe("next_attempt_at", date.Now(ctx))
		if !opened {
			due = due.WhereRaw("(updates or kind = any(?))", answers)
		}

		message, err := due.OrderByRaw("(text_campaign_id is null) desc, id").LockForUpdate().SkipLocked().First(ctx)
		if db.IsNotFound(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}

		return &message, model.Update(ctx, &message, db.Values{"status": models.TextSending})
	})
}

func deliver(s sender, service string, provider texting.Provider, message models.TextMessage) error {
	ctx, from := s.ctx, s.number
	if message.Updates {
		from = s.updates
	}

	body, unwanted, err := write(ctx, message)
	if err != nil {
		return err
	}
	if unwanted != "" {
		return finish(ctx, message, db.Values{"status": models.TextSkipped, "reason": unwanted})
	}

	err = provider.Send(ctx, address(ctx, service, from, message, body))

	switch refused, _ := errors.AsType[*texting.Refused](err); {
	case err == nil:
		return finish(ctx, message, db.Values{"status": models.TextSent, "sent_at": date.Now(ctx), "body": body, "reason": ""})
	case errors.Is(err, texting.ErrBusy):
		if err := finish(ctx, message, db.Values{"status": models.TextWaiting, "next_attempt_at": date.Now(ctx).Add(pause), "reason": err.Error()}); err != nil {
			return err
		}

		return err
	case refused != nil:
		return errors.Join(finish(ctx, message, db.Values{"status": models.TextFailed, "reason": refused.Message}), blocked(ctx, message, refused.Blocked))
	case ctx.Err() != nil:
		// Another run finds it, and says that it isn't known what happened...
		return ctx.Err()
	}

	return finish(ctx, message, db.Values{"status": models.TextFailed, "reason": unsure + " " + err.Error()})
}

func address(ctx context.Context, service, from string, message models.TextMessage, body string) texting.Text {
	text := texting.Text{From: from, To: message.Phone, Body: body}
	if strings.HasPrefix(store.First(ctx).URL, "https://") {
		text.Webhook = WebhookURL(ctx, service) + "?message=" + strconv.FormatInt(message.ID, 10)
	}

	return text
}

// finish leaves a text alone that the service has reported on already.
func finish(ctx context.Context, message models.TextMessage, values db.Values) error {
	_, err := model.Query[models.TextMessage]().WhereEq("id", message.ID).WhereEq("status", models.TextSending).Update(ctx, values)

	return err
}

func blocked(ctx context.Context, message models.TextMessage, is bool) error {
	if !is {
		return nil
	}

	settings, err := LoadSettings(ctx)
	if err != nil {
		return err
	}

	from := mainLine(settings)
	if message.Updates && settings.UpdatesNumber != "" {
		from = line{updates: true}
	}

	return stopLine(ctx, from, message.Phone, SourceService)
}

// failed takes in that a text didn't arrive after all.
func failed(ctx context.Context, id int64, failure texting.Failure) error {
	message, err := model.Query[models.TextMessage]().WhereEq("id", id).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	if ctx, err = store.On(ctx, message.StoreID); err != nil {
		return err
	}

	err = model.Update(ctx, &message, db.Values{"status": models.TextFailed, "reason": failure.Message})

	return errors.Join(err, blocked(ctx, message, failure.Blocked))
}

// write makes the text for a message, or says why it isn't wanted anymore.
func write(ctx context.Context, message models.TextMessage) (body, unwanted string, err error) {
	switch message.Kind {
	case models.TextStopped, models.TextHelp:
		return message.Body, "", nil
	case models.TextOrder, models.TextRepair:
		stopped, err := stoppedUpdates(ctx, message.Phone)
		if stopped {
			return "", unsubscribed, err
		}

		return message.Body, "", err
	case models.TextInvite, models.TextJoined:
		// They may have texted STOP while this waited...
		stopped, err := subscriptions(ctx).WhereEq("phone", message.Phone).WhereEq("granted", false).WhereNotNull("stopped_at").Exists(ctx)
		if stopped {
			return "", unsubscribed, err
		}

		return message.Body, "", err
	}

	subscription, err := subscriptions(ctx).WhereEq("phone", message.Phone).WhereEq("granted", true).With("customer").First(ctx)
	if db.IsNotFound(err) {
		return "", unsubscribed, nil
	}
	if err != nil {
		return "", "", err
	}

	firstName := ""
	if subscription.Customer != nil {
		firstName = subscription.Customer.FirstName
	}

	return Compose(ctx, message.Body, firstName), "", nil
}

// Compose adds what every text has to say: who it is from, and how to stop.
func Compose(ctx context.Context, body, firstName string) string {
	return store.From(ctx).Name + ": " + strings.TrimSpace(marketing.Greet(body, firstName)) + " Reply STOP to stop."
}

// WebhookURL is where a text service tells what people reply. Like all webhooks,
// it is at the first store's address.
func WebhookURL(ctx context.Context, service string) string {
	return store.First(ctx).URL + "/api/webhooks/texts/" + service
}
