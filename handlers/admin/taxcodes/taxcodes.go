// Package taxcodes lists what the store's tax service calls kinds of goods.
package taxcodes

import (
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

func Index(r *web.Request) *web.Response {
	codes, err := module.From(r).TaxCodes(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(codes)
}
