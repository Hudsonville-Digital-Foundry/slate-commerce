// Package lots has the admin pages for single cards that are bought or sold
// together.
package lots

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/lots"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/money"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const path = "/admin/singles/lots"

func Index(r *web.Request) *web.Response {
	found, err := model.Query[models.Lot]().WhereRaw(access.From(r).Within(0)).OrderBy("status").OrderByDesc("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}

	totals, err := lots.TotalsOf(r, found.Items())
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Singles/Lots", inertia.Props{"lots": found, "totals": totals})
}

func Show(r *web.Request) *web.Response {
	lot, err := model.Query[models.Lot]().With("order").FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}

	cards, err := cardsOf(lot).Paginate(r, r.Page(100))
	if err != nil {
		return web.Fail(err)
	}

	copies, err := copiesOf(r, cards.Items())
	if err != nil {
		return web.Fail(err)
	}

	totals, err := lots.TotalsOf(r, []models.Lot{lot})
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.Query[singles.Filter]()
	if err != nil {
		return web.Fail(err)
	}

	found, matches, err := search(r, lot, f)
	if err != nil {
		return web.Fail(err)
	}

	games, err := singles.Games(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Singles/Lot", inertia.Props{
		"lot": lot, "cards": cards, "copies": copies, "totals": totals[lot.ID], "games": games, "conditions": card.Conditions,
		"filters": f, "found": found, "matches": matches,
	})
}

const shown = 20

// search finds cards in the store's stock to put in a lot, and how many match.
func search(r *web.Request, lot models.Lot, f singles.Filter) ([]models.CardVariant, int, error) {
	f.Show = ""
	if lot.Status != models.LotOpen || f == (singles.Filter{}) {
		return []models.CardVariant{}, 0, nil
	}

	matches, err := f.Query().Count(r)
	if err != nil {
		return nil, 0, err
	}

	found, err := f.Query().With("card", "variant.levels").
		OrderByRaw("(select concat(c.name, c.set_name, c.number) from cards c where c.id = card_variants.card_id)").
		OrderBy("card_id").OrderBy("id").Limit(shown).Get(r)

	return found, matches, err
}

func cardsOf(lot models.Lot) *model.Builder[models.LotCard] {
	return model.Query[models.LotCard]().WhereEq("lot_id", lot.ID).With("variant.product", "location").
		OrderByRaw("(select p.title from variants v join products p on p.id = v.product_id where v.id = lot_cards.variant_id)").OrderBy("id")
}

// copiesOf says which card each variant is.
func copiesOf(r *web.Request, cards []models.LotCard) (map[int64]models.CardVariant, error) {
	ids := make([]int64, len(cards))
	for i, c := range cards {
		ids[i] = c.VariantID
	}

	found, err := model.Query[models.CardVariant]().WhereIn("variant_id", ids).With("card").Get(r)

	copies := map[int64]models.CardVariant{}
	for _, v := range found {
		copies[v.VariantID] = v
	}

	return copies, err
}

type form struct {
	Name    string `json:"name"`
	Buyer   string `json:"buyer"`
	Note    string `json:"note"`
	Cost    int64  `json:"cost"`
	Percent int64  `json:"percent"`
	Price   *int64 `json:"price"`
}

func (f form) lot() models.Lot {
	return models.Lot{Name: f.Name, Buyer: f.Buyer, Note: f.Note, Cost: f.Cost, Percent: f.Percent, Price: f.Price}
}

func Store(r *web.Request) *web.Response {
	f, err := r.JSON[form]()
	if err != nil {
		return web.Fail(err)
	}

	lot := f.lot()
	lot.StoreID = store.Managed(r).ID
	err = lots.Save(r, &lot)

	return respond.Moved(r, err, page(lot), "Lot created. Now put cards in it.")
}

func page(lot models.Lot) string { return path + "/" + strconv.FormatInt(lot.ID, 10) }

func Update(r *web.Request) *web.Response {
	current, err := model.FromRoute[models.Lot](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[form]()
	if err != nil {
		return web.Fail(err)
	}

	lot := f.lot()
	lot.ID = current.ID

	return respond.Saved(r, lots.Save(r, &lot), "Lot saved.")
}

func Destroy(r *web.Request) *web.Response {
	lot, err := model.FromRoute[models.Lot](r)
	if err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, lots.Delete(r, lot.ID, &models.CurrentUser(r).ID), path, "Lot deleted. Its cards are back on sale.")
}

type cardsForm struct {
	lots.Rule
	// VariantID is the one card to add, or 0 for all that the rule picks.
	VariantID int64 `json:"variant_id"`
	Quantity  int64 `json:"quantity"`
}

// StoreCards puts cards of the store in a lot.
func StoreCards(r *web.Request) *web.Response {
	lot, err := model.FromRoute[models.Lot](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[cardsForm]()
	if err != nil {
		return web.Fail(err)
	}

	count, err := put(r, lot.ID, f)
	if err != nil {
		return problems.Fail(err)
	}

	switch count {
	case 0:
		return web.Invalid("search", "No more cards on sale match this.")
	case 1:
		return respond.Saved(r, nil, "1 card was added to the lot.")
	}

	return respond.Saved(r, nil, fmt.Sprintf("%d cards were added to the lot.", count))
}

func put(r *web.Request, lotID int64, f cardsForm) (int64, error) {
	userID := &models.CurrentUser(r).ID
	if f.VariantID == 0 {
		return lots.PutMatching(r, lotID, f.Rule, userID)
	}

	if f.Quantity < 1 {
		return 0, &lots.Problem{Field: "quantity", Message: "Enter how many to add."}
	}

	short, err := lots.Put(r, lotID, []lots.Wanted{{VariantID: f.VariantID, Quantity: f.Quantity}}, userID)
	for _, s := range short {
		f.Quantity -= s.Missing
	}

	return f.Quantity, err
}

type quantity struct {
	Quantity int64 `json:"quantity"`
}

func UpdateCard(r *web.Request) *web.Response {
	lot, err := model.FromRoute[models.Lot](r)
	if err != nil {
		return web.Fail(err)
	}

	c, err := model.Query[models.LotCard]().WhereEq("lot_id", lot.ID).FromRouteBy(r, "card", "id")
	if err != nil {
		return web.Fail(err)
	}

	q, err := r.JSON[quantity]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, lots.SetQuantity(r, lot.ID, c.ID, q.Quantity, &models.CurrentUser(r).ID), "Lot saved.")
}

// ExportCards is a list of the cards to send to a buyer. It has the store's
// prices and not the market's, which may not be passed on.
func ExportCards(r *web.Request) *web.Response {
	lot, err := model.FromRoute[models.Lot](r)
	if err != nil {
		return web.Fail(err)
	}

	cards, err := cardsOf(lot).WhereGt("quantity", 0).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	copies, err := copiesOf(r, cards)
	if err != nil {
		return web.Fail(err)
	}

	var file bytes.Buffer
	out := csv.NewWriter(&file)
	rows := [][]string{{"Game", "Set", "Name", "Number", "Condition", "Finish", "Language", "Grader", "Grade", "Cert Number", "Quantity", "Price", "SKU", "Location"}}

	for _, c := range cards {
		v := copies[c.VariantID]
		if v.Card == nil {
			continue
		}

		rows = append(rows, []string{
			safe(v.Card.GameName), safe(v.Card.SetName), safe(v.Card.Name), safe(v.Card.Number), card.ConditionName(v.Condition), safe(v.Finish),
			card.LanguageName(v.Card.Language), safe(v.Grader), safe(v.Grade), safe(v.CertNumber), strconv.FormatInt(c.Quantity, 10),
			money.Decimal(c.Variant.Price, store.From(r).Currency), safe(c.Variant.SKU), safe(c.Location.Name),
		})
	}

	if err := out.WriteAll(rows); err != nil {
		return web.Fail(err)
	}

	return web.Attachment(fmt.Sprintf("lot-%d.csv", lot.ID), &file)
}

// safe keeps a spreadsheet from running text as a formula.
func safe(text string) string {
	if text != "" && (text[0] == '=' || text[0] == '+' || text[0] == '-' || text[0] == '@') {
		return "'" + text
	}

	return text
}

func StoreSale(r *web.Request) *web.Response {
	lot, err := model.FromRoute[models.Lot](r)
	if err != nil {
		return web.Fail(err)
	}

	sale, err := r.JSON[lots.Sale]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, lots.Sell(r, lot.ID, sale, &models.CurrentUser(r).ID), "Sold. The cards are out of your stock.")
}

func DestroySale(r *web.Request) *web.Response {
	lot, err := model.FromRoute[models.Lot](r)
	if err != nil {
		return web.Fail(err)
	}

	missing, err := lots.Unsell(r, lot.ID, &models.CurrentUser(r).ID)

	message := "The sale is undone, and the cards are back in the lot."
	if missing > 0 {
		message = fmt.Sprintf("The sale is undone, but %d of the cards aren't in stock anymore.", missing)
	}

	return respond.Saved(r, err, message)
}

type copyForm struct {
	Name string `json:"name"`
}

func StoreCopy(r *web.Request) *web.Response {
	lot, err := model.FromRoute[models.Lot](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[copyForm]()
	if err != nil {
		return web.Fail(err)
	}

	made, short, err := lots.Copy(r, lot.ID, f.Name, &models.CurrentUser(r).ID)

	missing := int64(0)
	for _, s := range short {
		missing += s.Missing
	}

	message := "Copied, with everything in stock."
	if missing > 0 {
		message = fmt.Sprintf("Copied, but %d cards of the first lot aren't in stock now.", missing)
	}

	return respond.Moved(r, err, page(made), message)
}

type tradeInForm struct {
	// LotID is 0 for a new lot.
	LotID int64 `json:"lot_id"`
}

// MayUse refuses the lot of a store that someone doesn't work on. A new one has no
// ID yet.
func MayUse(r *web.Request, id int64) error {
	theirs, err := model.Query[models.Lot]().WhereEq("id", id).WhereRaw(access.From(r).Within(0)).Exists(r)
	if err != nil {
		return err
	}

	return auth.Allow(id == 0 || theirs)
}

// StoreTradeIn puts the cards of a trade-in in a lot.
func StoreTradeIn(r *web.Request) *web.Response {
	tradeIn, err := model.FromRoute[models.TradeIn](r)
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[tradeInForm]()
	if err != nil {
		return web.Fail(err)
	}

	if err := MayUse(r, f.LotID); err != nil {
		return web.Fail(err)
	}

	lot, sold, err := lots.PutTradeIn(r, f.LotID, tradeIn.ID, &models.CurrentUser(r).ID)

	message := "The cards are in the lot, and what you paid for them is in its cost."
	if sold > 0 {
		message = fmt.Sprintf("The cards are in the lot, except %d that aren't in stock anymore.", sold)
	}

	return respond.Moved(r, err, page(lot), message)
}
