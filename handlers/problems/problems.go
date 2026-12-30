// Package problems turns what an action refuses into a message next to the
// form field it is about.
package problems

import (
	"cmp"
	"errors"

	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/accounts"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/articles"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/catalog"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/checkout"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/consignment"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/credit"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/events"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/guides"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/images"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/lots"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/orders"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/parts"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/plans"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/prints"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/redirects"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/repairs"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/secondstep"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/sites"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/stores"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/subscriptions"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/tcgplayer"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/tradeins"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/wholesale"
	"github.com/hudsonville-digital-foundry/slate-commerce/backups"
	"github.com/hudsonville-digital-foundry/slate-commerce/mailers"
	"github.com/hudsonville-digital-foundry/slate-commerce/marketing"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/reports"
	"github.com/hudsonville-digital-foundry/slate-commerce/social"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
	"github.com/hudsonville-digital-foundry/slate-commerce/texts"
	"github.com/hudsonville-digital-foundry/slate-commerce/wallet"
)

func Fail(err error) *web.Response {
	if p, ok := errors.AsType[*catalog.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*images.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*backups.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*secondstep.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*singles.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*tcgplayer.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*lots.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*checkout.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*credit.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*texts.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*rewards.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*tradeins.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*consignment.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*repairs.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*parts.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*prints.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*guides.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*articles.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*events.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*wallet.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*accounts.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*orders.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*module.Problem](err); ok {
		return web.Invalid(cmp.Or(p.Key, "enabled"), p.Message)
	}

	if p, ok := errors.AsType[*sites.Problem](err); ok {
		return web.Invalid("site", p.Message)
	}

	if p, ok := errors.AsType[*syncing.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*importer.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*redirects.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*stores.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*marketing.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*wholesale.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*plans.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*subscriptions.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*social.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*reports.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if p, ok := errors.AsType[*reports.Hidden](err); ok {
		return web.Invalid("question", p.Error())
	}

	if p, ok := errors.AsType[*mailers.Problem](err); ok {
		return web.Invalid(p.Field, p.Message)
	}

	if errors.Is(err, importer.ErrFile) {
		return web.Invalid("file", err.Error())
	}

	return web.Fail(err)
}
