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

// LoadSettings fills in the time zone of the rewards program until staff
// choose one for texts.
func LoadSettings(ctx context.Context) (models.TextSettings, error) {
	settings, err := model.Query[models.TextSettings]().OrderBy("id").First(ctx)
	if err != nil || settings.TimeZone != "" {
		return settings, err
	}

	zones, err := db.Select[string](ctx, "select time_zone from reward_programs where time_zone <> '' order by id limit 1")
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

	return model.Update(ctx, &settings, db.Values{
		"keyword": changed.Keyword, "consent_text": changed.ConsentText, "time_zone": changed.TimeZone,
		"from_hour": changed.FromHour, "until_hour": changed.UntilHour,
		"birthday_since": since(settings.BirthdaySince, changed.BirthdaySince), "birthday_text": changed.BirthdayText,
		"reward_since": since(settings.RewardSince, changed.RewardSince), "reward_text": changed.RewardText,
	})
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
