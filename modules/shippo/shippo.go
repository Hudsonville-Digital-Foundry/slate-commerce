// Package shippo buys shipping labels from USPS, UPS, FedEx, and other
// carriers through Shippo.
package shippo

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/httpclient"

	"github.com/hudsonville-digital-foundry/slate-commerce/label"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	id         = "shippo"
	apiURL     = "https://api.goshippo.com"
	apiVersion = "2018-02-08"
	// Shippo asks every carrier before it answers...
	timeout = time.Minute
)

var fileTypes = map[string]string{"4x6": "PDF_4x6", "letter": "PDF", "ZPL": "ZPLII"}

type Module struct{}

func New() Module { return Module{} }

func (Module) Info() module.Info {
	return module.Info{
		ID:          id,
		Name:        "Shippo",
		Description: "Buys shipping labels from USPS, UPS, FedEx and other carriers.",
		Settings: []module.Setting{
			{Key: "token", Label: "API token", Kind: module.Secret, Required: true, Help: "From the API settings in Shippo. One that starts with shippo_test_ makes free sample labels that carriers refuse."},
			{Key: "size", Label: "Label size", Kind: module.Select, Options: []string{"4x6", "letter", "ZPL"}, Default: "4x6", Help: "In inches. Letter is for ordinary printers, and ZPL is the language of some label printers."},
			{Key: "email", Label: "Email of the sender", Kind: module.Text, Help: "Some carriers ask for it."},
		},
	}
}

func (Module) Register(app *module.Registrar) error {
	app.Labels(Provider{})

	return nil
}

// Check asks Shippo whether it knows the token.
func (Module) Check(ctx context.Context, settings module.Settings) error {
	if err := checkToken(ctx, settings["token"]); err != nil {
		return err
	}

	_, err := read[struct{}](client(settings).Get(ctx, "/carrier_accounts?results=1"))
	if _, refused := errors.AsType[*label.Refused](err); refused {
		return &module.Problem{Key: "token", Message: "Shippo didn't accept this token."}
	}
	if err != nil {
		return &module.Problem{Key: "token", Message: "Shippo couldn't be reached to check the token. Try again in a minute."}
	}

	return nil
}

func checkToken(ctx context.Context, token string) error {
	test, live := strings.HasPrefix(token, "shippo_test_"), strings.HasPrefix(token, "shippo_live_")

	if !test && !live {
		return &module.Problem{Key: "token", Message: "A token starts with shippo_live_ or shippo_test_."}
	}

	// A copy of a live store on someone's computer must not spend its money...
	if live && !store.From(ctx).Production {
		return &module.Problem{Key: "token", Message: "Live tokens only work in production. Use one that starts with shippo_test_."}
	}

	return nil
}

type Provider struct{}

type address struct {
	Name    string `json:"name"`
	Company string `json:"company,omitempty"`
	Street1 string `json:"street1"`
	Street2 string `json:"street2,omitempty"`
	City    string `json:"city"`
	State   string `json:"state"`
	Zip     string `json:"zip"`
	Country string `json:"country"`
	Phone   string `json:"phone,omitempty"`
	Email   string `json:"email,omitempty"`
}

func addressOf(a models.Address) address {
	return address{
		Name:    cmp.Or(strings.TrimSpace(a.FirstName+" "+a.LastName), a.Company),
		Company: a.Company, Street1: a.Address1, Street2: a.Address2, City: a.City, State: a.Region,
		Zip: a.PostalCode, Country: a.Country, Phone: a.Phone,
	}
}

type message struct {
	Source string `json:"source"`
	Text   string `json:"text"`
}

func (Provider) Rates(ctx context.Context, s label.Shipment) ([]label.Rate, error) {
	http, settings, err := connect(ctx)
	if err != nil {
		return nil, err
	}

	from := addressOf(s.From)
	from.Email = settings["email"]

	answer, err := read[struct {
		Rates []struct {
			ID           string `json:"object_id"`
			Amount       string `json:"amount"`
			Currency     string `json:"currency"`
			Provider     string `json:"provider"`
			ServiceLevel struct {
				Name string `json:"name"`
			} `json:"servicelevel"`
			EstimatedDays int  `json:"estimated_days"`
			Test          bool `json:"test"`
		} `json:"rates"`
		Messages []message `json:"messages"`
	}](http.JSON(map[string]any{
		"address_from": from,
		"address_to":   addressOf(s.To),
		"parcels": []map[string]string{{
			"length": decimal(s.Parcel.Length), "width": decimal(s.Parcel.Width), "height": decimal(s.Parcel.Height),
			"distance_unit": s.Parcel.Unit, "weight": decimal(s.Parcel.Weight), "mass_unit": s.Parcel.WeightUnit,
		}},
		"async": false,
	}).Post(ctx, "/shipments"))
	if err != nil {
		return nil, err
	}

	rates := make([]label.Rate, 0, len(answer.Rates))
	for _, r := range answer.Rates {
		amount, err := money.Parse(r.Amount, r.Currency)
		if err != nil {
			return nil, fmt.Errorf("shippo: %w", err)
		}

		rates = append(rates, label.Rate{
			Ref: r.ID, Carrier: r.Provider, Service: r.ServiceLevel.Name, Amount: amount, Currency: r.Currency,
			Days: r.EstimatedDays, Test: r.Test,
		})
	}

	if len(rates) == 0 {
		return nil, &label.Refused{Message: explain(answer.Messages, "No carrier takes this parcel. Check its size and weight, and both addresses.")}
	}

	return rates, nil
}

// decimal writes a size or weight with at most four decimals, which is all
// that Shippo takes.
func decimal(value float64) string {
	return strings.TrimRight(strings.TrimRight(strconv.FormatFloat(value, 'f', 4, 64), "0"), ".")
}

type transaction struct {
	ID             string    `json:"object_id"`
	Status         string    `json:"status"`
	Metadata       string    `json:"metadata"`
	TrackingNumber string    `json:"tracking_number"`
	TrackingURL    string    `json:"tracking_url_provider"`
	LabelURL       string    `json:"label_url"`
	Messages       []message `json:"messages"`
}

func (t transaction) label() (label.Label, error) {
	found := label.Label{Ref: t.ID, TrackingNumber: t.TrackingNumber, TrackingURL: t.TrackingURL, FileURL: t.LabelURL}

	switch t.Status {
	case "WAITING", "QUEUED":
		found.Status = label.Pending
	case "SUCCESS":
		found.Status = label.Bought
	case "REFUNDPENDING":
		found.Status = label.Voiding
	case "REFUNDED":
		found.Status = label.Voided
	case "REFUNDREJECTED":
		found.Status = label.Kept
	case "ERROR":
		return found, &label.Refused{Message: explain(t.Messages, "The carrier refused to make this label.")}
	default:
		return found, fmt.Errorf("shippo: a label has the unknown status %q", t.Status)
	}

	return found, nil
}

func (Provider) Buy(ctx context.Context, purchase label.Purchase) (label.Label, error) {
	http, settings, err := connect(ctx)
	if err != nil {
		return label.Label{}, unsure(err, purchase.Again)
	}

	// Shippo has no idempotency keys, so the label carries ours...
	if purchase.Again {
		found, err := find(ctx, http, purchase)
		if err != nil {
			return label.Label{}, unsure(err, true)
		}

		if found != nil {
			return found.label()
		}
	}

	bought, err := read[transaction](http.JSON(map[string]any{
		"rate": purchase.RateRef, "label_file_type": fileTypes[settings["size"]], "metadata": purchase.Key, "async": false,
	}).Post(ctx, "/transactions"))
	if err != nil {
		return label.Label{}, err
	}

	return bought.label()
}

func find(ctx context.Context, http *httpclient.Client, purchase label.Purchase) (*transaction, error) {
	list, err := read[struct {
		Results []transaction `json:"results"`
	}](http.Get(ctx, "/transactions?"+url.Values{"rate": {purchase.RateRef}, "results": {"100"}}.Encode()))
	if err != nil {
		return nil, err
	}

	i := slices.IndexFunc(list.Results, func(t transaction) bool { return t.Metadata == purchase.Key })
	if i < 0 {
		return nil, nil
	}

	return &list.Results[i], nil
}

// unsure hides a refusal to say what became of an earlier purchase, because
// that isn't a refusal of the purchase.
func unsure(err error, again bool) error {
	if again {
		return fmt.Errorf("shippo: the label couldn't be looked for: %s", err)
	}

	return err
}

func (Provider) Lookup(ctx context.Context, ref string) (label.Label, error) {
	http, _, err := connect(ctx)
	if err != nil {
		return label.Label{}, err
	}

	return lookup(ctx, http, ref)
}

func lookup(ctx context.Context, http *httpclient.Client, ref string) (label.Label, error) {
	found, err := read[transaction](http.Get(ctx, "/transactions/"+url.PathEscape(ref)))
	if err != nil {
		return label.Label{}, err
	}

	return found.label()
}

func (Provider) Void(ctx context.Context, ref string) (label.Label, error) {
	http, _, err := connect(ctx)
	if err != nil {
		return label.Label{}, err
	}

	// It may have been voided by an earlier call, or in Shippo itself...
	found, err := lookup(ctx, http, ref)
	if err != nil || found.Status != label.Bought {
		return found, err
	}

	refund, err := read[struct {
		Status string `json:"status"`
	}](http.JSON(map[string]any{"transaction": ref, "async": false}).Post(ctx, "/refunds"))
	if err != nil {
		return found, err
	}

	switch refund.Status {
	case "QUEUED", "PENDING":
		found.Status = label.Voiding
	case "SUCCESS":
		found.Status = label.Voided
	case "ERROR":
		found.Status = label.Kept
	default:
		return found, fmt.Errorf("shippo: a refund has the unknown status %q", refund.Status)
	}

	return found, nil
}

func connect(ctx context.Context) (*httpclient.Client, module.Settings, error) {
	settings, err := module.Load(ctx, id)
	if err != nil {
		return nil, nil, err
	}

	if err := checkToken(ctx, settings["token"]); err != nil {
		return nil, nil, &label.Refused{Message: err.Error()}
	}

	return client(settings), settings, nil
}

func client(settings module.Settings) *httpclient.Client {
	return httpclient.BaseURL(apiURL).Header("Authorization", "ShippoToken "+settings["token"]).
		Header("SHIPPO-API-VERSION", apiVersion).Timeout(timeout)
}

func read[T any](res *httpclient.Response, err error) (T, error) {
	var answer T

	if err != nil {
		return answer, fmt.Errorf("shippo: %w", err)
	}

	if res.Failed() {
		if res.Status == http.StatusConflict || res.Status == http.StatusTooManyRequests || res.Status >= 500 {
			return answer, fmt.Errorf("shippo: status %d: %s", res.Status, res.Body)
		}

		return answer, &label.Refused{Message: refusal(res)}
	}

	if err := json.Unmarshal(res.Body, &answer); err != nil {
		return answer, fmt.Errorf("shippo: %w", err)
	}

	return answer, nil
}

func refusal(res *httpclient.Response) string {
	switch res.Status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return "Shippo didn't accept the token. Check it under Modules."
	case http.StatusNotFound:
		return "Shippo doesn't know this label. It may belong to another account, or to test mode."
	}

	// The reasons are nested in different ways, by the field they are about...
	var body any
	_ = json.Unmarshal(res.Body, &body)

	return cmp.Or(strings.Join(texts(body), " "), fmt.Sprintf("Shippo refused this with status %d.", res.Status))
}

func texts(value any) []string {
	switch value := value.(type) {
	case string:
		return []string{value}
	case []any:
		var found []string
		for _, each := range value {
			found = append(found, texts(each)...)
		}

		return found
	case map[string]any:
		var found []string
		for _, key := range slices.Sorted(maps.Keys(value)) {
			found = append(found, texts(value[key])...)
		}

		return found
	}

	return nil
}

// explain joins what carriers said, or gives a reason when they said nothing.
func explain(messages []message, otherwise string) string {
	var said []string
	for _, m := range messages {
		text := strings.TrimSpace(m.Text)
		if m.Source != "" && text != "" {
			text = m.Source + ": " + text
		}

		if text != "" && !slices.Contains(said, text) {
			said = append(said, text)
		}
	}

	return cmp.Or(strings.Join(said, " "), otherwise)
}
