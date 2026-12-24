// Package pricelists holds the prices that business accounts pay.
package pricelists

import (
	"context"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/pricing"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/wholesale"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

func Index(r *web.Request) *web.Response {
	found, err := model.Query[models.PriceList]().With("based_on").OrderBy("name").OrderBy("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	type count struct {
		ID       int64
		Accounts int64
	}

	counts, err := db.Select[count](r, "select price_list_id as id, count(*) as accounts from companies where price_list_id is not null group by price_list_id")
	if err != nil {
		return web.Fail(err)
	}

	accounts := map[int64]int64{}
	for _, c := range counts {
		accounts[c.ID] = c.Accounts
	}

	return inertia.Render("Admin/Wholesale/PriceLists", inertia.Props{"price_lists": found, "accounts": accounts})
}

type form struct {
	Name string `json:"name"`
	// BasedOnID only counts for a new list.
	BasedOnID       *int64 `json:"based_on_id"`
	PercentOff      int64  `json:"percent_off"`
	MinimumOrder    int64  `json:"minimum_order"`
	AllowsDiscounts bool   `json:"allows_discounts"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.BasedOnID, model.Exists[models.PriceList]("id")),
		rule.Field(&f.PercentOff, rule.Between(int64(0), int64(10_000))),
		rule.Field(&f.MinimumOrder, rule.Between(int64(0), int64(1_000_000_000))),
	)
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	list := models.PriceList{Name: f.Name, BasedOnID: f.BasedOnID, PercentOff: f.PercentOff, MinimumOrder: f.MinimumOrder, AllowsDiscounts: f.AllowsDiscounts}
	err = wholesale.SaveList(r, &list)

	return respond.Moved(r, err, "/admin/wholesale/price-lists/"+strconv.FormatInt(list.ID, 10), "Price list added.")
}

func Update(r *web.Request) *web.Response {
	list, err := model.FromRoute[models.PriceList](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	list.Name, list.PercentOff, list.MinimumOrder, list.AllowsDiscounts = f.Name, f.PercentOff, f.MinimumOrder, f.AllowsDiscounts

	return respond.Saved(r, wholesale.SaveList(r, &list), "Price list saved.")
}

func Destroy(r *web.Request) *web.Response {
	list, err := model.FromRoute[models.PriceList](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, wholesale.DeleteList(r, list), "/admin/wholesale/price-lists", "Price list deleted.")
}

type product struct {
	ID       int64     `json:"id"`
	Title    string    `json:"title"`
	Variants []variant `json:"variants"`
}

type variant struct {
	wholesale.Item
	Title string `json:"title"`
	SKU   string `json:"sku"`
	// UsualPrice is what everyone else pays, and OtherwisePrice what one unit
	// costs when the list doesn't set a price for it.
	UsualPrice     int64 `json:"usual_price"`
	OtherwisePrice int64 `json:"otherwise_price"`
	// Tiers are the prices in the end.
	Tiers []pricing.Tier `json:"tiers"`
}

// Show lists the products that the list says something about.
func Show(r *web.Request) *web.Response {
	list, err := model.Query[models.PriceList]().With("based_on").FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	found, err := models.Kept[models.Product]().
		WhereRaw(`id in (select v.product_id from variants v where v.deleted_at is null and (
			exists (select 1 from price_list_prices p where p.variant_id = v.id and p.price_list_id = ?)
			or exists (select 1 from price_list_rules l where l.variant_id = v.id and l.price_list_id = ?)))`, list.ID, list.ID).
		OrderBy("title").OrderBy("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	products, err := describe(r, list, found.Items())
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Wholesale/PriceList", inertia.Props{"price_list": list, "products": products, "page": found})
}

// ShowProduct says what the list has for one product, to change it.
func ShowProduct(r *web.Request) *web.Response {
	list, err := model.FromRoute[models.PriceList](r)
	if err != nil {
		return web.Fail(err)
	}

	found, err := models.Kept[models.Product]().FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	products, err := describe(r, list, []models.Product{found})
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(products[0])
}

func describe(ctx context.Context, list models.PriceList, found []models.Product) ([]product, error) {
	productIDs := make([]int64, len(found))
	for i, p := range found {
		productIDs[i] = p.ID
	}

	variants, err := models.Kept[models.Variant]().WhereIn("product_id", productIDs).OrderBy("position").OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	ids := make([]int64, len(variants))
	for i, v := range variants {
		ids[i] = v.ID
	}

	prices, err := model.Query[models.PriceListPrice]().WhereEq("price_list_id", list.ID).WhereIn("variant_id", ids).OrderBy("quantity").Get(ctx)
	if err != nil {
		return nil, err
	}

	terms, err := pricing.ForList(ctx, list.ID, ids)
	if err != nil {
		return nil, err
	}

	own := map[int64][]pricing.Tier{}
	for _, p := range prices {
		own[p.VariantID] = append(own[p.VariantID], pricing.Tier{Quantity: p.Quantity, Price: p.Price})
	}

	byProduct := map[int64][]variant{}
	for _, v := range variants {
		minimum, inCase := terms.Quantities(v.ID)
		byProduct[v.ProductID] = append(byProduct[v.ProductID], variant{
			Item:  wholesale.Item{VariantID: v.ID, MinimumQuantity: minimum, CaseQuantity: inCase, Prices: append([]pricing.Tier{}, own[v.ID]...)},
			Title: v.Title, SKU: v.SKU, UsualPrice: v.Price, OtherwisePrice: terms.Otherwise(v, minimum), Tiers: terms.Tiers(v),
		})
	}

	products := make([]product, len(found))
	for i, p := range found {
		products[i] = product{ID: p.ID, Title: p.Title, Variants: byProduct[p.ID]}
	}

	return products, nil
}

type itemsForm struct {
	Items []wholesale.Item `json:"items"`
}

func UpdateProduct(r *web.Request) *web.Response {
	list, err := model.FromRoute[models.PriceList](r)
	if err != nil {
		return web.Fail(err)
	}

	found, err := models.Kept[models.Product]().FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Bind[itemsForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, wholesale.SaveProduct(r, list.ID, found.ID, f.Items), "Prices saved.")
}
