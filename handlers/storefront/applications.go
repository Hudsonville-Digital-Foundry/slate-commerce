package storefront

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/wholesale"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/forms"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

type applicationForm struct {
	Name           string        `json:"name"`
	Email          string        `json:"email" transform:"lowercase"`
	Address        forms.Address `json:"address"`
	Website        string        `json:"website"`
	TaxCertificate string        `json:"tax_certificate"`
	Message        string        `json:"message"`
}

func (f *applicationForm) Rules() validation.Rules {
	return validation.For(f,
		// It becomes the company in their address, which has less room...
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Website, rule.Max(255)),
		rule.Field(&f.TaxCertificate, rule.Max(255)),
		rule.Field(&f.Message, rule.Max(5000)),
	)
}

// StoreApplication takes the application of a business that wants an account.
func StoreApplication(r *web.Request) *web.Response {
	f, err := r.Validate[applicationForm]()
	if err != nil {
		return web.Fail(err)
	}

	email := strings.TrimSpace(f.Email)

	if _, err := rate.Attempt(r, "wholesale-application:"+email, rate.PerHour(3)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "We have your application already."))
		}

		return web.Fail(err)
	}

	err = wholesale.Apply(r, models.CompanyApplication{
		Name: strings.TrimSpace(f.Name), Email: email, Address: db.NewJSON(f.Address.Tidy()), Website: strings.TrimSpace(f.Website),
		TaxCertificate: strings.TrimSpace(f.TaxCertificate), Message: strings.TrimSpace(f.Message),
	})
	if errors.Is(err, wholesale.ErrClosed) {
		return web.Abortf(http.StatusNotFound, "This store doesn't take applications for business accounts.")
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
