package storefront

import (
	"errors"
	"net/http"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/texts"
)

// codePhone is where a customer gets their codes to sign in with.
type codePhone struct {
	Phone string `json:"phone"`
	// Sent says that a code is on its way to a number that isn't confirmed yet.
	Sent bool `json:"sent"`
}

func ShowCodePhone(r *web.Request) *web.Response {
	return withCodePhone(r, func(*models.Customer) (bool, error) { return false, nil })
}

func withCodePhone(r *web.Request, change func(customer *models.Customer) (sent bool, err error)) *web.Response {
	return signedIn(r, func(customer models.Customer) *web.Response {
		number, err := texts.UpdatesNumber(r)
		if err != nil {
			return web.Fail(err)
		}
		// Someone can still take their number off a store that stopped texting...
		if number == "" && r.Method != http.MethodDelete {
			return web.Abortf(http.StatusNotFound, "This store doesn't text codes.")
		}

		sent, err := change(&customer)
		if err != nil {
			return problems.Fail(err)
		}

		return web.JSON(codePhone{customer.CodePhone, sent})
	})
}

// StoreCodePhone texts a code to a number, to find out whether it is theirs.
func StoreCodePhone(r *web.Request) *web.Response {
	return withCodePhone(r, func(customer *models.Customer) (bool, error) {
		f, err := r.Validate[textsForm]()
		if err != nil {
			return false, err
		}

		// Anyone can make an account and type any number, and some numbers earn
		// money for each text that they get...
		for key, limit := range map[string]rate.Limit{
			"code-phone:" + strconv.FormatInt(customer.ID, 10):       rate.PerDay(5),
			"code-phones:" + strconv.FormatInt(store.From(r).ID, 10): rate.PerHour(100),
		} {
			if _, err := rate.Attempt(r, key, limit); err != nil {
				if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
					return false, tooMany.On("phone", "That's a lot of codes. Try again later.")
				}

				return false, err
			}
		}

		return true, texts.SendCode(r, codeOwner(customer), f.Phone)
	})
}

func codeOwner(customer *models.Customer) string {
	return "customer:" + strconv.FormatInt(customer.ID, 10)
}

type codeForm struct {
	Code string `json:"code"`
}

func (f *codeForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Code, rule.Required, rule.Max(20)))
}

func UpdateCodePhone(r *web.Request) *web.Response {
	return withCodePhone(r, func(customer *models.Customer) (bool, error) {
		f, err := r.Validate[codeForm]()
		if err != nil {
			return false, err
		}

		phone, err := texts.CheckCode(r, codeOwner(customer), f.Code)
		if err != nil {
			return false, err
		}

		return false, model.Update(r, customer, db.Values{"code_phone": phone})
	})
}

func DestroyCodePhone(r *web.Request) *web.Response {
	return withCodePhone(r, func(customer *models.Customer) (bool, error) {
		return false, model.Update(r, customer, db.Values{"code_phone": ""})
	})
}
