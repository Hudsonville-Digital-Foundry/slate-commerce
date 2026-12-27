// Package texts sends text messages to customers who agreed to them.
package texts

import (
	"context"
	"fmt"
	"regexp"
	"slices"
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

// maxBody leaves room for the store's name and how to stop.
const maxBody = 600

// Problem is something that the person has to correct.
type Problem struct{ Field, Message string }

func (p *Problem) Error() string { return p.Message }

// Service returns what sends the texts, or nil while the store has none.
func Service(ctx context.Context) (texting.Provider, error) {
	_, provider, err := module.From(ctx).Texts(ctx)

	return provider, err
}

// Number is what the store that ctx is about texts from. It is empty for a store
// that has none yet, which can't text anyone.
func Number(ctx context.Context, provider texting.Provider) (string, error) {
	if store.From(ctx).ID == models.FirstStore {
		return provider.Number(ctx)
	}

	settings, err := LoadSettings(ctx)

	return settings.Number, err
}

// line is one of the numbers of a store. Someone who sends STOP to a number
// stops what comes from it, because the text service blocks that and nothing
// else.
type line struct {
	marketing bool
	updates   bool
}

// lineAt returns ctx for the store that has a number, and what comes from it.
// Texts to a number that Slate doesn't know, such as an earlier one, are for the
// first store.
func lineAt(ctx context.Context, number string) (context.Context, line, error) {
	number = ParsePhone(number)

	settings, err := model.Query[models.TextSettings]().WhereRaw("? <> '' and ? in (number, updates_number)", number, number).First(ctx)
	if db.IsNotFound(err) {
		if ctx, err = store.On(ctx, models.FirstStore); err != nil {
			return nil, line{}, err
		}
		settings, err = LoadSettings(ctx)

		return ctx, mainLine(settings), err
	}
	if err != nil {
		return nil, line{}, err
	}

	if ctx, err = store.On(ctx, settings.StoreID); err != nil {
		return nil, line{}, err
	}
	if settings.UpdatesNumber == number {
		return ctx, line{updates: true}, nil
	}

	return ctx, mainLine(settings), nil
}

// mainLine is the number that marketing comes from, and everything else too
// while there is no second number.
func mainLine(settings models.TextSettings) line {
	return line{marketing: true, updates: settings.UpdatesNumber == ""}
}

// suggested are the settings of a store until staff save them. The migration
// gave the first store the same.
func suggested(storeID int64) models.TextSettings {
	return models.TextSettings{
		StoreID: storeID, Keyword: "JOIN", FromHour: 10, UntilHour: 20,
		ConsentText:  "By texting {keyword}, you agree to get recurring automated marketing texts from {store} at this number. You don't have to agree to buy anything. How often we text varies. Message and data rates may apply. Reply STOP to stop and HELP for help.",
		BirthdayText: "Happy birthday, {first_name|friend}! All of us wish you a great day. We hope to see you soon.",
		RewardText:   "Hi {first_name|there}, you have {points} points now. That is enough for: {reward}.",
	}
}

// LoadSettings returns those of the store that ctx is about. It fills in the
// time zone of the rewards program until staff choose one for texts.
func LoadSettings(ctx context.Context) (models.TextSettings, error) {
	storeID := store.From(ctx).ID

	settings, err := model.Query[models.TextSettings]().WhereEq("store_id", storeID).First(ctx)
	if db.IsNotFound(err) {
		settings, err = suggested(storeID), nil
	}
	if err != nil || settings.TimeZone != "" {
		return settings, err
	}

	zones, err := db.Select[string](ctx, "select time_zone from reward_programs where store_id = ? and time_zone <> ''", storeID)
	settings.TimeZone = strings.Join(zones, "")

	return settings, err
}

var validKeyword = regexp.MustCompile(`^[A-Z0-9]{2,20}$`)

// SaveSettings keeps what staff changed. The two automatic texts are on when
// they have a time.
func SaveSettings(ctx context.Context, changed models.TextSettings) error {
	settings, err := LoadSettings(ctx)
	if err != nil {
		return err
	}

	changed.Keyword = strings.ToUpper(strings.TrimSpace(changed.Keyword))
	_, zoneErr := time.LoadLocation(changed.TimeZone)

	switch {
	case !validKeyword.MatchString(changed.Keyword) || meaning(changed.Keyword) != other:
		return &Problem{"keyword", "Use one word of letters and digits, but not one such as STOP, START, or HELP."}
	case changed.TimeZone == "" || zoneErr != nil:
		return &Problem{"time_zone", "Choose a time zone, such as America/New_York."}
	case changed.FromHour < 8 || changed.UntilHour > 21 || changed.FromHour >= changed.UntilHour:
		return &Problem{"from_hour", "Choose hours between 8 in the morning and 9 in the evening."}
	case !strings.Contains(changed.ConsentText, "STOP"):
		return &Problem{"consent_text", "Say that people can reply STOP."}
	}

	for field, body := range map[string]string{"birthday_text": changed.BirthdayText, "reward_text": changed.RewardText} {
		if err := checkBody(field, body); err != nil {
			return err
		}
	}

	if store.From(ctx).ID == models.FirstStore {
		changed.Number = ""
	}
	if changed.Number, err = ownNumber(ctx, "number", settings.Number, changed.Number); err != nil {
		return err
	}
	if changed.UpdatesNumber, err = ownNumber(ctx, "updates_number", settings.UpdatesNumber, changed.UpdatesNumber); err != nil {
		return err
	}
	if changed.UpdatesNumber != "" && changed.UpdatesNumber == changed.Number {
		return &Problem{"updates_number", "Use another number than the one for marketing, or leave this empty."}
	}

	changed.ID, changed.StoreID, changed.CreatedAt = settings.ID, settings.StoreID, settings.CreatedAt
	changed.BirthdaySince, changed.RewardSince = since(settings.BirthdaySince, changed.BirthdaySince), since(settings.RewardSince, changed.RewardSince)

	return models.Save(ctx, settings.ID, &changed)
}

// ownNumber checks a number that staff chose for a store. Two stores can't
// share one, because nobody could tell whose texts a STOP is about.
func ownNumber(ctx context.Context, field, before, typed string) (string, error) {
	if strings.TrimSpace(typed) == "" {
		return "", nil
	}

	number := ParsePhone(typed)
	if number == "" {
		return "", &Problem{field, "Enter the number with its country, such as +12605550100."}
	}
	if number == before {
		return number, nil
	}

	provider, err := Service(ctx)
	if err != nil {
		return "", err
	}
	if provider == nil {
		return "", &Problem{field, "Switch on a text service under Modules first."}
	}

	firsts, err := provider.Number(ctx)
	if err != nil {
		return "", err
	}

	taken, err := model.Query[models.TextSettings]().WhereRaw("? in (number, updates_number)", number).Exists(ctx)
	if err != nil {
		return "", err
	}
	if taken || number == ParsePhone(firsts) {
		return "", &Problem{field, "This number is in use already, for marketing or for another store. Choose a different one."}
	}

	owned, err := provider.Owns(ctx, number)
	if err != nil {
		return "", &Problem{field, "We couldn't check this number with your text service. Try again in a minute."}
	}
	if !owned {
		return "", &Problem{field, "This number isn't in your account at the text service."}
	}

	return number, nil
}

// since keeps the moment that something was switched on.
func since(before, now *time.Time) *time.Time {
	if before != nil && now != nil {
		return before
	}

	return now
}

func checkBody(field, body string) error {
	switch {
	case strings.TrimSpace(body) == "":
		return &Problem{field, "Write the text first."}
	case len([]rune(body)) > maxBody:
		return &Problem{field, fmt.Sprintf("A text can have up to %d characters.", maxBody)}
	}

	return nil
}

// Wording is what people agree to, with the store's name and keyword in it.
func Wording(ctx context.Context, settings models.TextSettings) string {
	return strings.NewReplacer("{store}", store.From(ctx).Name, "{keyword}", settings.Keyword).Replace(settings.ConsentText)
}

// open reports whether it is a time of the day to write to people.
func open(ctx context.Context, settings models.TextSettings) (bool, error) {
	if settings.TimeZone == "" {
		return false, nil
	}

	zone, err := time.LoadLocation(settings.TimeZone)
	if err != nil {
		return false, err
	}

	hour := date.Now(ctx).In(zone).Hour()

	return hour >= settings.FromHour && hour < settings.UntilHour, nil
}

// ParsePhone returns a number with its country, or nothing when it can't be
// one. Without a country it is a number in North America.
func ParsePhone(phone string) string {
	digits := strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}

		return r
	}, phone)

	switch {
	case strings.HasPrefix(strings.TrimSpace(phone), "+"):
	case len(digits) == 10:
		digits = "1" + digits
	case len(digits) == 11 && digits[0] == '1':
	default:
		return ""
	}

	american := len(digits) == 11 && digits[1] >= '2' && digits[4] >= '2'
	if digits == "" || digits[0] == '0' || digits[0] == '1' && !american || len(digits) < 8 || len(digits) > 15 {
		return ""
	}

	return "+" + digits
}

const (
	other = iota
	stop
	start
	help
)

var stops = []string{"STOP", "STOPALL", "UNSUBSCRIBE", "CANCEL", "END", "QUIT", "REVOKE", "OPTOUT", "REMOVE"}

// meaning understands the words that every store has to listen to. Someone who
// writes "Stop texting me" wants the same as STOP.
func meaning(body string) int {
	words := strings.FieldsFunc(strings.ToUpper(body), func(r rune) bool { return (r < 'A' || r > 'Z') && (r < '0' || r > '9') })

	switch {
	case len(words) == 0:
		return other
	case slices.Contains(stops, words[0]), len(words) > 1 && words[0] == "OPT" && words[1] == "OUT":
		return stop
	case len(words) == 1 && (words[0] == "START" || words[0] == "UNSTOP"):
		return start
	case len(words) == 1 && (words[0] == "HELP" || words[0] == "INFO"):
		return help
	}

	return other
}

// Subscribers counts the numbers that get texts.
func Subscribers(ctx context.Context) (int64, error) {
	return Count(ctx, nil)
}
