package storefront

import (
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/texts"
)

type textsAnswer struct {
	Status string `json:"status"`
	Phone  string `json:"phone"`
	// Number is the store's, and Keyword what a phone has to reply.
	Number  string `json:"number"`
	Keyword string `json:"keyword"`
	Wording string `json:"wording"`
}

func ShowTexts(r *web.Request) *web.Response {
	return withTexts(r, func(models.Customer) error { return nil })
}

// withTexts answers with whether the customer gets texts after a change.
func withTexts(r *web.Request, change func(customer models.Customer) error) *web.Response {
	return signedIn(r, func(customer models.Customer) *web.Response {
		provider, err := texts.Service(r)
		if err != nil {
			return web.Fail(err)
		}
		if provider == nil || !marketing.Reaches(r) {
			return web.Abortf(http.StatusNotFound, "This store doesn't send texts.")
		}

		if err := change(customer); err != nil {
			return problems.Fail(err)
		}

		settings, err := texts.LoadSettings(r)
		if err != nil {
			return web.Fail(err)
		}

		answer := textsAnswer{Keyword: settings.Keyword, Wording: texts.Wording(r, settings)}
		if answer.Number, err = provider.Number(r); err != nil {
			return web.Fail(err)
		}
		if answer.Status, answer.Phone, err = texts.StatusOf(r, customer.ID); err != nil {
			return web.Fail(err)
		}

		return web.JSON(answer)
	})
}

type textsForm struct {
	Phone string `json:"phone"`
}

func (f *textsForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Phone, rule.Required, rule.Max(30)))
}

// StoreTexts asks a phone to confirm that it wants texts.
func StoreTexts(r *web.Request) *web.Response {
	return withTexts(r, func(customer models.Customer) error {
		f, err := r.Validate[textsForm]()
		if err != nil {
			return err
		}

		return texts.Invite(r, customer.ID, f.Phone)
	})
}

func DestroyTexts(r *web.Request) *web.Response {
	return withTexts(r, func(customer models.Customer) error { return texts.StopFor(r, customer.ID) })
}
