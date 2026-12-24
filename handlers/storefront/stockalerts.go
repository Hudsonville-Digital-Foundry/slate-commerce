package storefront

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
)

type stockAlert struct {
	Email     string `json:"email"`
	VariantID int64  `json:"variant_id"`
}

func (s *stockAlert) Rules() validation.Rules {
	return validation.For(s,
		rule.Field(&s.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&s.VariantID, rule.Required),
	)
}

// StoreStockAlert remembers someone who wants to hear when a variant is back.
func StoreStockAlert(r *web.Request) *web.Response {
	s, err := r.Validate[stockAlert]()
	if err != nil {
		return web.Fail(err)
	}

	if err := marketing.AskForStock(r, s.Email, s.VariantID); err != nil {
		return problems.Fail(err)
	}

	return web.NoContent()
}
