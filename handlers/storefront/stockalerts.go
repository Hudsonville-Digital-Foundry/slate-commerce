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

type copyAlert struct {
	Email     string `json:"email"`
	ProductID int64  `json:"product_id"`
	marketing.Wish
}

func (c *copyAlert) Rules() validation.Rules {
	return validation.For(c,
		rule.Field(&c.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&c.ProductID, rule.Required),
		rule.Field(&c.Grader, rule.Max(50)),
	)
}

// StoreCopyAlert remembers someone who wants to hear when the store gets a copy
// that is good enough for them.
func StoreCopyAlert(r *web.Request) *web.Response {
	c, err := r.Validate[copyAlert]()
	if err != nil {
		return web.Fail(err)
	}

	if err := marketing.AskForCopy(r, c.Email, c.ProductID, c.Wish); err != nil {
		return problems.Fail(err)
	}

	return web.NoContent()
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
