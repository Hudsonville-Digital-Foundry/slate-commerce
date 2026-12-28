// Package twilio sends text messages through Twilio.
package twilio

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/texting"
)

const (
	id     = "twilio"
	apiURL = "https://api.twilio.com/2010-04-01/Accounts/"
	// blocked is Twilio's code for a number whose owner sent STOP.
	blocked = "21610"
)

// answered are the words that Twilio replies to by itself.
var answered = []string{
	"STOP", "STOPALL", "UNSUBSCRIBE", "CANCEL", "END", "QUIT", "REVOKE", "OPTOUT", "START", "UNSTOP", "YES", "HELP", "INFO",
}

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID: id, Name: "Twilio",
		Description: "Sends text messages to customers who agreed to them. Set it up under Marketing, Text messages.",
		Settings: []module.Setting{
			{Key: "account", Label: "Account SID", Kind: module.Text, Required: true, Help: "From the first page of the Twilio console. It starts with AC."},
			{Key: "token", Label: "Auth token", Kind: module.Secret, Required: true, Help: "On the same page, under the account SID."},
			{
				Key: "number", Label: "Phone number", Kind: module.Text, Required: true,
				Help:    "The number that you bought at Twilio, such as +12605550100. In the US, Twilio has to register your business and this number before texts arrive. Give the number the address below for incoming messages. Without it, nobody can join or stop by text.",
				Address: &module.Address{Label: "Webhook for incoming messages", URL: "/api/webhooks/texts/twilio"},
			},
		},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Texts(Provider{})

	return nil
}

// Check asks Twilio whether the number belongs to the account.
func (Module) Check(ctx context.Context, settings module.Settings) error {
	if !strings.HasPrefix(settings["account"], "AC") {
		return &module.Problem{Key: "account", Message: "An account SID starts with AC."}
	}

	number := numberOf(settings)
	if !strings.HasPrefix(number, "+") {
		return &module.Problem{Key: "number", Message: "Start the number with + and the code of its country, such as +1."}
	}

	found, err := owns(ctx, settings, number)

	if _, refused := errors.AsType[*texting.Refused](err); refused {
		return &module.Problem{Key: "token", Message: "Twilio didn't accept this account SID and auth token."}
	}
	if err != nil {
		return &module.Problem{Key: "token", Message: "Twilio couldn't be reached to check this. Try again in a minute."}
	}
	if !found {
		return &module.Problem{Key: "number", Message: "This number isn't in your Twilio account."}
	}

	return nil
}

func owns(ctx context.Context, settings module.Settings, number string) (bool, error) {
	found, err := read[struct {
		Numbers []struct{} `json:"incoming_phone_numbers"`
	}](client(settings).Get(ctx, apiURL+settings["account"]+"/IncomingPhoneNumbers.json?"+url.Values{"PhoneNumber": {number}}.Encode()))

	return len(found.Numbers) > 0, err
}

func numberOf(settings module.Settings) string {
	return strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "").Replace(settings["number"])
}

func client(settings module.Settings) *httpclient.Client {
	return httpclient.BasicAuth(settings["account"], settings["token"]).Timeout(30 * time.Second)
}

type Provider struct{}

func (Provider) Number(ctx context.Context) (string, error) {
	settings, err := module.Load(ctx, id)

	return numberOf(settings), err
}

func (Provider) Owns(ctx context.Context, number string) (bool, error) {
	settings, err := module.Load(ctx, id)
	if err != nil {
		return false, err
	}

	return owns(ctx, settings, number)
}

func (Provider) Send(ctx context.Context, text texting.Text) error {
	settings, err := module.Load(ctx, id)
	if err != nil {
		return err
	}

	form := url.Values{"To": {text.To}, "From": {text.From}, "Body": {text.Body}}
	if text.Webhook != "" {
		form.Set("StatusCallback", text.Webhook)
	}

	_, err = read[struct{}](client(settings).Form(form).Post(ctx, apiURL+settings["account"]+"/Messages.json"))

	return err
}

func read[T any](res *httpclient.Response, err error) (answer T, _ error) {
	if err != nil {
		return answer, fmt.Errorf("twilio: %w", err)
	}

	switch status := res.Status; {
	case status == http.StatusTooManyRequests:
		return answer, texting.ErrBusy
	case status >= 500:
		return answer, fmt.Errorf("twilio: it answered with status %d", status)
	case status >= 400:
		var problem struct {
			Code    json.Number `json:"code"`
			Message string      `json:"message"`
		}
		_ = json.Unmarshal(res.Body, &problem)

		return answer, &texting.Refused{
			Message: explain(problem.Code.String(), problem.Message), Blocked: problem.Code.String() == blocked,
		}
	}

	if err := json.Unmarshal(res.Body, &answer); err != nil {
		return answer, fmt.Errorf("twilio: %w", err)
	}

	return answer, nil
}

// explain puts the codes that staff can do something about in words.
func explain(code, message string) string {
	switch code {
	case blocked:
		return "This person sent STOP to your number."
	case "30034", "30032":
		return "Your number isn't registered yet, so carriers don't deliver its texts. Register it in the Twilio console."
	case "30007":
		return "The carrier took this for spam."
	case "30003", "30005":
		return "The phone is off, or nobody has this number."
	case "30006":
		return "This is a landline, or its carrier doesn't take texts."
	case "21211", "21614":
		return "This isn't a mobile number."
	}

	return cmp.Or(message, "Twilio didn't send this (code "+cmp.Or(code, "unknown")+").")
}

func (Provider) Receive(ctx context.Context, address string, header http.Header, body []byte) (texting.Event, error) {
	settings, err := module.Load(ctx, id)
	if err != nil {
		return texting.Event{}, err
	}

	form, err := url.ParseQuery(string(body))
	if err != nil || settings["token"] == "" ||
		!hmac.Equal([]byte(sign(settings["token"], address, form)), []byte(header.Get("X-Twilio-Signature"))) {
		return texting.Event{}, texting.ErrInvalidWebhook
	}

	switch form.Get("MessageStatus") {
	case "":
	case "failed", "undelivered":
		code := form.Get("ErrorCode")

		return texting.Event{Failure: &texting.Failure{Message: explain(code, ""), Blocked: code == blocked}}, nil
	default:
		return texting.Event{}, nil
	}

	word := strings.ToUpper(strings.TrimSpace(form.Get("Body")))

	return texting.Event{Reply: &texting.Reply{
		Ref: form.Get("MessageSid"), From: form.Get("From"), To: form.Get("To"), Body: form.Get("Body"),
		Answered: form.Get("OptOutType") != "" || slices.Contains(answered, word),
	}}, nil
}

// sign is how Twilio signs a form that it posts to an address.
func sign(token, address string, form url.Values) string {
	mac := hmac.New(sha1.New, []byte(token))
	mac.Write([]byte(address))

	for _, key := range slices.Sorted(maps.Keys(form)) {
		for _, value := range slices.Compact(slices.Sorted(slices.Values(form[key]))) {
			mac.Write([]byte(key + value))
		}
	}

	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}
