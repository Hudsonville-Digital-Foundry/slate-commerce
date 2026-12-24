package storefront

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
)

type signup struct {
	Email string `json:"email"`
}

func (s *signup) Rules() validation.Rules {
	return validation.For(s, rule.Field(&s.Email, rule.Required, rule.Email, rule.Max(255)))
}

// StoreSignup emails someone who wants news from the store, for them to
// confirm it.
func StoreSignup(r *web.Request) *web.Response {
	s, err := r.Validate[signup]()
	if err != nil {
		return web.Fail(err)
	}

	if err := marketing.SignUp(r, s.Email); err != nil {
		return problems.Fail(err)
	}

	return web.NoContent()
}
