package stripe

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/payment"
	"github.com/hudsonville-digital-foundry/slate-commerce/tax"
)

const (
	taxID = "stripe_tax"

	saleLink   = "sale"
	refundLink = "refund"
	waiverLink = "waiver"

	// Stripe's code for what isn't taxed anywhere.
	nontaxable = "txcd_00000000"
	mostLines  = 100

	// A shopper is waiting for the total...
	taxTimeout = 5 * time.Second
	// Stripe charges for calculations, and a checkout asks for the same one
	// several times.
	calculationKept = 15 * time.Minute
)

// TaxModule works out sales tax with Stripe Tax. It works with any payment
// service.
type TaxModule struct{}

func NewTax() TaxModule { return TaxModule{} }

func (TaxModule) Info() module.Info {
	return module.Info{
		ID:          taxID,
		Name:        "Stripe Tax",
		Description: "Works out sales tax for every address, and keeps the records that you file with. Stripe charges for it. It works with any payment service.",
		Settings: []module.Setting{
			{Key: "secret_key", Label: "Secret key", Kind: module.Secret, Required: true, Help: "The key of the Stripe module works, unless it is a restricted key without access to Tax."},
		},
	}
}

func (TaxModule) Register(app *module.Registrar) error {
	app.Tax(TaxProvider{})
	app.Subscribe(report, outbox.OrderPaid, outbox.OrderRefunded, outbox.OrderOwed, outbox.OrderWaived)

	return nil
}

// Check makes sure that Stripe would charge tax somewhere. Without a
// registration it answers that every order is free of tax.
func (TaxModule) Check(ctx context.Context, settings module.Settings) error {
	key := settings["secret_key"]
	if err := checkKey(ctx, key); err != nil {
		return err
	}

	account, err := read[struct {
		Status string `json:"status"`
	}](client(key).Get(ctx, apiURL+"/tax/settings"))
	if err != nil {
		return keyProblem(err)
	}

	if account.Status != "active" {
		return &module.Problem{Key: "secret_key", Message: "Stripe Tax isn't set up yet. In Stripe, open Tax and enter your business address, then try again."}
	}

	registrations, err := read[list[struct{}]](client(key).Get(ctx, apiURL+"/tax/registrations?status=active&limit=1"))
	if err != nil {
		return keyProblem(err)
	}

	if len(registrations.Data) == 0 {
		return &module.Problem{Key: "secret_key", Message: "Stripe wouldn't charge any tax yet. In Stripe, open Tax and add each state where you are registered to collect it, then try again."}
	}

	return nil
}

func keyProblem(err error) error {
	if errors.Is(err, payment.ErrRefused) {
		return &module.Problem{Key: "secret_key", Message: "Stripe didn't accept this key. A restricted key needs write access to everything under Tax."}
	}

	return &module.Problem{Key: "secret_key", Message: "Stripe couldn't be reached to check the key. Try again in a minute."}
}

type TaxProvider struct{}

func (TaxProvider) Testing(ctx context.Context) (bool, error) {
	settings, err := module.Load(ctx, taxID)

	return !live(settings["secret_key"]), err
}

func taxKey(ctx context.Context) (string, error) {
	settings, err := module.Load(ctx, taxID)
	if err != nil {
		return "", err
	}

	return settings["secret_key"], checkKey(ctx, settings["secret_key"])
}

var usPostalCode = regexp.MustCompile(`^\d{5}(-?\d{4})?$`)

// located reports whether an address says enough for Stripe.
func located(a models.Address) bool {
	switch a.Country {
	case "US":
		return usPostalCode.MatchString(strings.TrimSpace(a.PostalCode))
	case "CA", "IN":
		return a.PostalCode != "" || a.Region != ""
	}

	return a.Country != ""
}

func (TaxProvider) Calculate(ctx context.Context, sale tax.Sale) (tax.Result, error) {
	if !located(sale.Address) {
		return tax.Result{}, tax.ErrIncomplete
	}

	result := tax.Result{Lines: make([][]tax.Tax, len(sale.Lines))}

	form, asked := question(sale)
	if len(asked) == 0 {
		return result, nil
	}
	if len(asked) > mostLines {
		return result, fmt.Errorf("stripe: a calculation can have %d lines, and this order has %d", mostLines, len(asked))
	}

	key, err := taxKey(ctx)
	if err != nil {
		return result, err
	}

	digest := sha256.Sum256([]byte(key + "\n" + form.Encode()))

	answer, err := cache.Remember(ctx, "stripe_tax:"+hex.EncodeToString(digest[:]), calculationKept, func(ctx context.Context) (calculation, error) {
		return read[calculation](client(key).Timeout(taxTimeout).Form(form).Post(ctx, apiURL+"/tax/calculations"))
	})
	if refused, ok := errors.AsType[*refusal](err); ok && refused.Code == "customer_tax_location_invalid" {
		return result, tax.ErrAddress
	}
	if err != nil {
		return result, err
	}

	result.Reference = answer.ID
	for _, item := range answer.LineItems.Data {
		i, ok := asked[item.Reference]
		if !ok {
			return result, fmt.Errorf("stripe: calculation %s has an unknown line %q", answer.ID, item.Reference)
		}

		result.Lines[i] = item.taxes()
		delete(asked, item.Reference)
	}

	if len(asked) > 0 {
		return result, fmt.Errorf("stripe: calculation %s leaves out %d lines", answer.ID, len(asked))
	}

	if answer.ShippingCost != nil {
		result.Shipping = answer.ShippingCost.taxes()
	}

	return result, nil
}

// question asks Stripe about a sale. It also returns where each line is in the
// sale, by the reference that Stripe's reports show.
func question(sale tax.Sale) (url.Values, map[string]int) {
	form := url.Values{
		"currency":                               {strings.ToLower(sale.Currency)},
		"customer_details[address][country]":     {sale.Address.Country},
		"customer_details[address][postal_code]": {sale.Address.PostalCode},
		"customer_details[address][state]":       {sale.Address.Region},
		"customer_details[address][city]":        {sale.Address.City},
		"customer_details[address][line1]":       {sale.Address.Address1},
		"customer_details[address_source]":       {"billing"},
		"expand[0]":                              {"line_items.data.tax_breakdown"},
		"expand[1]":                              {"shipping_cost.tax_breakdown"},
	}

	for name, values := range form {
		if values[0] = strings.TrimSpace(values[0]); values[0] == "" {
			delete(form, name)
		}
	}

	if sale.Exempt {
		form.Set("customer_details[taxability_override]", "customer_exempt")
	}

	behavior := "exclusive"
	if sale.Included {
		behavior = "inclusive"
	}

	if sale.Delivered {
		form.Set("customer_details[address_source]", "shipping")
		// Some states charge a fee for each delivery, also when it is free...
		form.Set("shipping_cost[amount]", strconv.FormatInt(sale.Shipping, 10))
		form.Set("shipping_cost[tax_behavior]", behavior)
	}

	asked := map[string]int{}
	for i, line := range sale.Lines {
		if line.Amount == 0 {
			continue
		}

		reference := strings.TrimSpace(line.SKU + " #" + strconv.FormatInt(line.ID, 10))
		prefix := fmt.Sprintf("line_items[%d]", len(asked))
		asked[reference] = i

		form.Set(prefix+"[reference]", reference)
		form.Set(prefix+"[amount]", strconv.FormatInt(line.Amount, 10))
		form.Set(prefix+"[quantity]", strconv.FormatInt(line.Quantity, 10))
		form.Set(prefix+"[tax_behavior]", behavior)

		switch {
		case !line.Taxable:
			form.Set(prefix+"[tax_code]", nontaxable)
		case line.Code != "":
			form.Set(prefix+"[tax_code]", line.Code)
		}
	}

	return form, asked
}

type list[T any] struct {
	Data    []T  `json:"data"`
	HasMore bool `json:"has_more"`
}

type calculation struct {
	ID        string `json:"id"`
	LineItems list[struct {
		taxed
		Reference string `json:"reference"`
	}] `json:"line_items"`
	ShippingCost *taxed `json:"shipping_cost"`
}

type taxed struct {
	AmountTax int64 `json:"amount_tax"`
	Breakdown []struct {
		Amount       int64 `json:"amount"`
		Jurisdiction struct {
			Country string `json:"country"`
			State   string `json:"state"`
			Level   string `json:"level"`
			Name    string `json:"display_name"`
		} `json:"jurisdiction"`
		Rate *struct {
			Name    string `json:"display_name"`
			Percent string `json:"percentage_decimal"`
		} `json:"tax_rate_details"`
	} `json:"tax_breakdown"`
}

func (t taxed) taxes() []tax.Tax {
	var taxes []tax.Tax

	for _, part := range t.Breakdown {
		if part.Amount == 0 {
			continue
		}

		found := tax.Tax{Name: "Sales tax", Jurisdiction: part.Jurisdiction.Country, Amount: part.Amount}
		if part.Jurisdiction.State != "" {
			found.Jurisdiction += "-" + part.Jurisdiction.State
		}
		if level := part.Jurisdiction.Level; level != "state" && level != "country" {
			found.Jurisdiction = strings.TrimSpace(found.Jurisdiction + " " + part.Jurisdiction.Name)
		}

		if part.Rate != nil {
			found.Name = cmp.Or(part.Rate.Name, found.Name)
			if percent, err := strconv.ParseFloat(part.Rate.Percent, 64); err == nil && percent > 0 {
				found.RatePPM = new(int64(math.Round(percent * 10_000)))
			}
		}

		taxes = append(taxes, found)
	}

	// What the shopper pays has to be what Stripe reports...
	if rest := t.AmountTax - tax.Sum(taxes); rest != 0 {
		taxes = append(taxes, tax.Tax{Name: "Other taxes", Amount: rest})
	}

	return taxes
}

// Codes lists what Stripe calls each kind of goods.
func (TaxProvider) Codes(ctx context.Context) ([]tax.Code, error) {
	key, err := taxKey(ctx)
	if err != nil {
		return nil, err
	}

	return cache.Remember(ctx, "stripe_tax_codes", 24*time.Hour, func(ctx context.Context) ([]tax.Code, error) {
		codes, after := []tax.Code{}, ""

		for {
			page, err := read[list[tax.Code]](client(key).Timeout(taxTimeout).Get(ctx, apiURL+"/tax_codes?limit=100"+after))
			if err != nil {
				return nil, err
			}

			codes = append(codes, page.Data...)
			if !page.HasMore || len(page.Data) == 0 {
				return codes, nil
			}

			after = "&starting_after=" + url.QueryEscape(page.Data[len(page.Data)-1].ID)
		}
	})
}

// report tells Stripe about sales and refunds, for the reports that merchants
// file their taxes with.
func report(ctx context.Context, event outbox.Event) error {
	var data struct {
		OrderID  int64 `json:"order_id"`
		RefundID int64 `json:"refund_id"`
		Amount   int64 `json:"amount"`
	}
	if err := json.Unmarshal(event.Data, &data); err != nil {
		return err
	}

	order, err := model.Find[models.Order](ctx, data.OrderID)
	if err != nil {
		return err
	}

	if order.TaxProvider != taxID || order.TaxReference == "" {
		return nil
	}

	key, err := taxKey(ctx)
	if err != nil {
		return err
	}

	// A calculation is only good for 90 days, so a sale that is paid later is
	// reported when it's placed. Another event may come first...
	sale, err := reportOnce(ctx, client(key), saleLink, order.ID, "/tax/transactions/create_from_calculation", url.Values{
		"calculation": {order.TaxReference},
		"reference":   {order.Number + " " + order.TaxReference},
	})
	if err != nil {
		return err
	}

	switch event.Topic {
	case outbox.OrderWaived:
		_, err = reportOnce(ctx, client(key), waiverLink, order.ID, "/tax/transactions/create_reversal", url.Values{
			"mode":                 {"full"},
			"original_transaction": {sale},
			"reference":            {order.Number + " canceled " + sale},
		})

		return err
	case outbox.OrderRefunded:
	default:
		return nil
	}

	_, err = reportOnce(ctx, client(key), refundLink, data.RefundID, "/tax/transactions/create_reversal", url.Values{
		"mode":                 {"partial"},
		"original_transaction": {sale},
		"reference":            {fmt.Sprintf("%s refund %d %s", order.Number, data.RefundID, sale)},
		// Stripe spreads it over what is left of each line and the delivery...
		"flat_amount": {strconv.FormatInt(-data.Amount, 10)},
	})

	return err
}

// reportOnce makes a tax transaction, unless there is one for this record, and
// returns its ID.
func reportOnce(ctx context.Context, client *httpclient.Client, kind string, recordID int64, path string, form url.Values) (string, error) {
	link, err := model.Query[models.ExternalLink]().WhereEq("module", taxID).WhereEq("kind", kind).WhereEq("local_id", recordID).First(ctx)
	if !db.IsNotFound(err) {
		return link.ExternalID, err
	}

	// The reference never changes, and Stripe takes each one only once...
	created, err := read[struct {
		ID string `json:"id"`
	}](client.Header("Idempotency-Key", form.Get("reference")).Form(form).Post(ctx, apiURL+path))
	if err != nil {
		return "", err
	}

	return created.ID, module.Link(ctx, taxID, kind, created.ID, recordID)
}
