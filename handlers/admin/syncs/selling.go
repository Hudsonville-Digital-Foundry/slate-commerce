package syncs

import (
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

const soldAtOnce = 50

// IndexSelling lists products with the systems they are for sale in.
func IndexSelling(r *web.Request) *web.Response {
	selection, err := r.Query[syncing.Selection]()
	if err != nil {
		return web.Fail(err)
	}

	products, err := syncing.Selling(r, selection, r.Page(soldAtOnce))
	if err != nil {
		return web.Fail(err)
	}

	all, err := model.Query[models.SyncConnection]().OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	rows, err := describe(r, all...)
	if err != nil {
		return web.Fail(err)
	}
	rows = slices.DeleteFunc(rows, func(c connectionRow) bool { return !c.Traits.Creates || c.Connector == syncing.SlateConnector })

	kinds, err := syncing.KindsOf(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Sync/Selling", inertia.Props{
		"products": products.WithQueryString(), "connections": rows, "filters": selection, "kinds": kinds,
	})
}

type sellingForm struct {
	// ProductIDs are the ones that were ticked. Without any, this is about
	// everything that the selection finds.
	ProductIDs []int64           `json:"product_ids"`
	Everything bool              `json:"everything"`
	Selection  syncing.Selection `json:"selection"`
	Choices    []sellingChoice   `json:"choices"`
	// Anyway adds a product that looks like one that is there already.
	Anyway bool `json:"anyway"`
}

type sellingChoice struct {
	ConnectionID int64  `json:"connection_id"`
	Choice       string `json:"choice"`
}

func (f *sellingForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ProductIDs, rule.Max(1000)), rule.Field(&f.Choices, rule.Required.Message("Choose where to sell them.")))
}

// StoreSelling says in which systems products should be for sale.
func StoreSelling(r *web.Request) *web.Response {
	f, err := r.Validate[sellingForm]()
	if err != nil {
		return web.Fail(err)
	}

	if f.Everything {
		f.ProductIDs = nil
	} else if len(f.ProductIDs) == 0 {
		return web.Invalid("product_ids", "Choose at least one product.")
	}

	choices := map[int64]string{}
	for _, c := range f.Choices {
		choices[c.ConnectionID] = c.Choice
	}

	offered, err := syncing.Offer(r, f.Selection, f.ProductIDs, choices, f.Anyway && len(f.ProductIDs) == 1)
	if err != nil {
		return problems.Fail(err)
	}

	connections, err := model.Query[models.SyncConnection]().OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	var said []string
	for _, c := range connections {
		if result, ok := offered[c.ID]; ok {
			said = append(said, outcome(c, choices[c.ID], result))
		}
	}

	return respond.Saved(r, nil, strings.Join(said, " "))
}

func outcome(c models.SyncConnection, choice string, result syncing.Offered) string {
	products := "1 product"
	if result.Products != 1 {
		products = fmt.Sprintf("%d products", result.Products)
	}

	var said string

	switch choice {
	case syncing.SellThere:
		said = c.Name + ": " + products + " chosen."
		if !c.Writes() {
			said = c.Name + ": " + products + " chosen. They go there once you let Slate send."
		}
	case syncing.DontSellThere:
		said = c.Name + ": " + products + " taken offline or kept out."
		if result.Staying > 0 {
			said = fmt.Sprintf("%s: %s kept out. %d of them are there already and stay, because Slate can't take anything offline in %s.", c.Name, products, result.Staying, c.Name)
		}
	default:
		said = c.Name + ": " + products + " left to your rules."
	}

	if result.Alike > 0 {
		said += fmt.Sprintf(" %d left out, because %s seems to have the same product already. Look under Matches, or open them one by one.", result.Alike, c.Name)
	}
	if result.NoSKU > 0 {
		said += fmt.Sprintf(" %d can't be added before every version has a SKU of its own.", result.NoSKU)
	}

	return said
}

// UpdateAdditions changes which products a connection gets by itself.
func UpdateAdditions(r *web.Request) *web.Response {
	c, err := model.FromRoute[models.SyncConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[syncing.Adding]()
	if err != nil {
		return web.Fail(err)
	}

	message := map[string]string{
		syncing.AddsNothing: "Slate only adds the products you choose to " + c.Name + ".",
		syncing.AddsNew:     "Saved. New products that fit go to " + c.Name + " by themselves from now on.",
		syncing.AddsAll:     "Saved. Slate adds every product that " + c.Name + " doesn't have.",
	}[f.Mode]

	return respond.Saved(r, syncing.SetAdding(r, c, f), message)
}

// StoreAdditionCount says how many products rules would find, before they are
// saved.
func StoreAdditionCount(r *web.Request) *web.Response {
	c, err := model.FromRoute[models.SyncConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[syncing.Adding]()
	if err != nil {
		return web.Fail(err)
	}

	found, err := syncing.CountFitting(r, c, f.Rules, f.AnyRule)
	if err != nil {
		return problems.Fail(err)
	}

	return web.JSON(found)
}

// IndexChannels asks the other system where its products can be for sale.
func IndexChannels(r *web.Request) *web.Response {
	c, err := model.FromRoute[models.SyncConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}

	channels, err := syncing.Channels(r, c)
	if err != nil {
		return problems.Fail(err)
	}

	return web.JSON(map[string]any{"channels": channels})
}
