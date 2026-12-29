// Package settings covers how the store delivers, the boxes it uses, and its
// tax rates.
package settings

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/regions"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Index has the delivery rates, and the boxes that parcels go in.
func Index(r *web.Request) *web.Response {
	rates, err := ShippingRates(r)
	if err != nil {
		return web.Fail(err)
	}

	boxes, err := model.Query[models.Box]().OrderBy("name").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Settings/Delivery", inertia.Props{"boxes": boxes, "shipping_rates": rates})
}

// ShippingRates are those of the store that staff are working on.
func ShippingRates(ctx context.Context) ([]models.ShippingRate, error) {
	return model.Query[models.ShippingRate]().WhereEq("store_id", store.Managed(ctx).ID).OrderBy("amount").OrderBy("id").Get(ctx)
}

type boxForm struct {
	Name   string  `json:"name"`
	Length float64 `json:"length"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Unit   string  `json:"unit"`
	Weight int64   `json:"weight_grams"`
}

func (f *boxForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Length, rule.Required, rule.Between(0.01, 999.0)),
		rule.Field(&f.Width, rule.Required, rule.Between(0.01, 999.0)),
		rule.Field(&f.Height, rule.Required, rule.Between(0.01, 999.0)),
		rule.Field(&f.Unit, rule.Required, rule.In("in", "cm")),
		rule.Field(&f.Weight, rule.Min(int64(0))),
	)
}

func SaveBox(r *web.Request) *web.Response {
	box, err := found[models.Box](r, "box")
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[boxForm]()
	if err != nil {
		return web.Fail(err)
	}

	box.Name, box.Length, box.Width, box.Height, box.Unit, box.WeightGrams = f.Name, f.Length, f.Width, f.Height, f.Unit, f.Weight

	return respond.Saved(r, models.Save(r, box.ID, &box), "Box saved.")
}

func DestroyBox(r *web.Request) *web.Response {
	return destroy[models.Box](r, "Box deleted.")
}

type shippingForm struct {
	Name            string   `json:"name"`
	Amount          int64    `json:"amount"`
	Countries       []string `json:"countries"`
	Regions         []string `json:"regions"`
	ExcludedRegions []string `json:"excluded_regions"`
	MinimumSubtotal int64    `json:"minimum_subtotal"`
	MinimumWeight   int64    `json:"minimum_weight_grams"`
	MaximumWeight   *int64   `json:"maximum_weight_grams"`
	Active          bool     `json:"active"`
}

func (f *shippingForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Amount, rule.Min(int64(0))),
		rule.Field(&f.MinimumSubtotal, rule.Min(int64(0))),
		rule.Field(&f.MinimumWeight, rule.Min(int64(0))),
		rule.Field(&f.Countries, rule.Each(rule.Regex(`^[A-Za-z]{2}$`))),
		rule.Field(&f.Regions, rule.Each(rule.Max(50))),
		rule.Field(&f.ExcludedRegions, rule.Each(rule.Max(50))),
	)
}

func SaveShippingRate(r *web.Request) *web.Response {
	rate, err := found[models.ShippingRate](r, "shipping_rate")
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[shippingForm]()
	if err != nil {
		return web.Fail(err)
	}

	if f.MaximumWeight != nil && *f.MaximumWeight < f.MinimumWeight {
		return web.Invalid("maximum_weight_grams", "This is less than the smallest weight.")
	}

	for i := range f.Countries {
		f.Countries[i] = strings.ToUpper(f.Countries[i])
	}

	if len(f.Regions) > 0 && len(f.ExcludedRegions) > 0 {
		return web.Invalid("excluded_regions", "This rate is only for the states you filled in above, so leave this empty.")
	}

	if refused := f.useCodes("regions", f.Regions); refused != nil {
		return refused
	}

	if refused := f.useCodes("excluded_regions", f.ExcludedRegions); refused != nil {
		return refused
	}

	if rate.ID == 0 {
		rate.StoreID = store.Managed(r).ID
	}

	rate.Name, rate.Amount, rate.MinimumSubtotal, rate.Active = f.Name, f.Amount, f.MinimumSubtotal, f.Active
	rate.MinimumWeightGrams, rate.MaximumWeightGrams = f.MinimumWeight, f.MaximumWeight
	rate.Countries, rate.Regions = db.NewJSON(f.Countries), db.NewJSON(append([]string{}, f.Regions...))
	rate.ExcludedRegions = db.NewJSON(append([]string{}, f.ExcludedRegions...))

	return respond.Saved(r, models.Save(r, rate.ID, &rate), "Shipping rate saved.")
}

// useCodes turns the states in a field into their codes, or says what is wrong
// with them.
func (f *shippingForm) useCodes(field string, states []string) *web.Response {
	if len(states) > 0 && len(f.Countries) != 1 {
		return web.Invalid(field, "States belong to one country, so fill in just that one under Countries.")
	}

	for i, state := range states {
		states[i] = regions.Code(f.Countries[0], state)
		if !regions.Valid(f.Countries[0], states[i]) {
			return web.Invalid(field, state+" isn't a state or province we know in "+f.Countries[0]+".")
		}
	}

	return nil
}

type taxForm struct {
	Name              string `json:"name"`
	Country           string `json:"country"`
	Region            string `json:"region"`
	RatePPM           int64  `json:"rate_ppm"`
	AppliesToShipping bool   `json:"applies_to_shipping"`
}

func (f *taxForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Country, rule.Required, rule.Regex(`^[A-Za-z]{2}$`)),
		rule.Field(&f.Region, rule.Max(50)),
		rule.Field(&f.RatePPM, rule.Between(int64(0), int64(1_000_000))),
	)
}

func SaveTaxRate(r *web.Request) *web.Response {
	rate, err := found[models.TaxRate](r, "tax_rate")
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[taxForm]()
	if err != nil {
		return web.Fail(err)
	}

	rate.Name, rate.RatePPM, rate.AppliesToShipping = f.Name, f.RatePPM, f.AppliesToShipping
	rate.Country = strings.ToUpper(f.Country)
	rate.Region = regions.Code(rate.Country, f.Region)

	err = models.Save(r, rate.ID, &rate)
	if db.IsUniqueViolation(err) {
		return web.Invalid("name", "This place already has a tax with this name.")
	}

	return respond.Saved(r, err, "Tax rate saved.")
}

func DestroyShippingRate(r *web.Request) *web.Response {
	return destroy[models.ShippingRate](r, "Shipping rate deleted.")
}

func DestroyTaxRate(r *web.Request) *web.Response {
	return destroy[models.TaxRate](r, "Tax rate deleted.")
}

func destroy[T any](r *web.Request, message string) *web.Response {
	record, err := model.FromRoute[T](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, model.Delete(r, &record), message)
}

// found loads the record that a route names, or a new one on routes that
// don't name any.
func found[T any](r *web.Request, param string) (T, error) {
	if r.PathValue(param) == "" {
		var fresh T

		return fresh, nil
	}

	return model.FromRoute[T](r, param)
}
