package marketing

import (
	"context"
	"math"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/inventory"
	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Graded stands in for a condition when someone wants a graded copy.
const Graded = "graded"

// goodEnough is true for a variant v that meets the wish of a copy alert a. A
// grade can have words too, such as Pristine 10.
const goodEnough = `(a.condition = '' or exists (
	select 1 from card_variants cv where cv.variant_id = v.id and case when a.condition = 'graded'
		then cv.grader <> '' and (a.grader = '' or lower(cv.grader) = lower(a.grader))
			and (a.minimum_grade = 0 or nullif(substring(cv.grade from '[0-9]+[.]{0,1}[0-9]*'), '')::numeric * 10 >= a.minimum_grade)
		else cv.grader = '' and array_position(array['nm', 'lp', 'mp', 'hp', 'dmg'], cv.condition::text)
			<= array_position(array['nm', 'lp', 'mp', 'hp', 'dmg'], a.condition::text) end))`

// Wish says which copies of a product someone wants. An empty one is for any.
type Wish struct {
	// Condition is the worst one that will do, or Graded.
	Condition string `json:"condition"`
	// Grader and MinimumGrade narrow graded copies down.
	Grader       string  `json:"grader"`
	MinimumGrade float64 `json:"minimum_grade"`
}

func (w *Wish) check() error {
	w.Grader = strings.TrimSpace(w.Grader)

	switch {
	case w.Condition != "" && w.Condition != Graded && card.ConditionName(w.Condition) == "":
		return &Problem{"condition", "Choose a condition."}
	case w.MinimumGrade < 0 || w.MinimumGrade > 10:
		return &Problem{"minimum_grade", "Choose a grade between 1 and 10."}
	case w.Condition != Graded:
		w.Grader, w.MinimumGrade = "", 0
	}

	return nil
}

// AskForCopy remembers that someone wants one email when the store gets a copy
// of a product that meets their wish. The caller can't tell whether they get no
// marketing emails.
func AskForCopy(ctx context.Context, email string, productID int64, wish Wish) error {
	if _, active, err := running(ctx, models.FlowNewCopy); err != nil {
		return err
	} else if !active {
		return &Problem{"email", "This store doesn't send these emails now."}
	}

	if err := wish.check(); err != nil {
		return err
	}

	onSale, err := models.OnSale(store.From(ctx).ID).WhereEq("id", productID).Exists(ctx)
	if err != nil {
		return err
	}
	if !onSale {
		return &Problem{"product_id", "This product isn't for sale."}
	}

	alert := models.CopyAlert{
		StoreID: store.From(ctx).ID, Email: normalize(email), ProductID: productID, Condition: wish.Condition, Grader: wish.Grader,
		MinimumGrade: int(math.Round(wish.MinimumGrade * 10)),
	}

	have, err := copyFor(ctx, alert)
	if err != nil {
		return err
	}
	if have != 0 {
		return &Problem{"condition", "We have one right now. Take another look at this page."}
	}

	waiting, err := model.Query[models.CopyAlert]().WhereEq("store_id", alert.StoreID).WhereEq("email", alert.Email).WhereNull("notified_at").Count(ctx)
	if err != nil {
		return err
	}
	if waiting >= maxAlerts {
		return &Problem{"email", "This address waits for too many products already."}
	}

	return waitForCopy(ctx, alert)
}

func waitForCopy(ctx context.Context, a models.CopyAlert) error {
	now := date.Now(ctx)
	_, err := db.Exec(ctx, `
		insert into copy_alerts (store_id, email, product_id, condition, grader, minimum_grade, created_at, updated_at) values (?, ?, ?, ?, ?, ?, ?, ?)
		on conflict (store_id, product_id, email, condition, grader, minimum_grade) where notified_at is null do nothing`,
		a.StoreID, a.Email, a.ProductID, a.Condition, a.Grader, a.MinimumGrade, now, now)

	return err
}

// copyFor finds the cheapest variant that someone can buy now and that meets
// their wish, or 0.
func copyFor(ctx context.Context, a models.CopyAlert) (int64, error) {
	found, err := db.Select[int64](ctx, `
		select v.id from variants v
		cross join (select ?::text as condition, ?::text as grader, ?::int as minimum_grade) a
		where v.product_id = ? and `+inventory.BuyableSQL+` and `+goodEnough+`
		order by v.price, v.id limit 1`, a.Condition, a.Grader, a.MinimumGrade, a.ProductID)
	if err != nil || len(found) == 0 {
		return 0, err
	}

	return found[0], nil
}

// enrollCopyAlerts plans an email to everyone whose copy came in.
func enrollCopyAlerts(ctx context.Context) error {
	flow, active, err := running(ctx, models.FlowNewCopy)
	if err != nil || !active {
		return err
	}

	now, storeID := date.Now(ctx), store.From(ctx).ID

	_, err = db.Exec(ctx, `
		with told as (
			update copy_alerts set notified_at = ?, updated_at = ? where id in (
				select a.id from copy_alerts a
				join products p on p.id = a.product_id and p.deleted_at is null and p.status = 'active' and `+models.SoldInSQL("p.id")+`
				where a.store_id = ? and a.notified_at is null
					and exists (select 1 from variants v where v.product_id = p.id and `+inventory.BuyableSQL+` and `+goodEnough+`)
				order by a.id limit ? for update of a skip locked
			) returning id, email
		)
		insert into marketing_messages (store_id, token, email, marketing_flow_id, marketing_flow_step_id, about_id, status, next_attempt_at, created_at, updated_at)
		select ?, replace(gen_random_uuid()::text, '-', ''), email, ?, ?, id, ?, ?, ?, ? from told
		order by id on conflict (marketing_flow_step_id, about_id) do nothing`,
		now, now, storeID, storeID, storeID, enrolled, storeID, flow.ID, flow.Steps[0].ID, models.MessagePlanned, now, now, now)

	return err
}

func copyEmail(ctx context.Context, message models.MarketingMessage) (mail.Mailable, string, error) {
	alert, err := model.Query[models.CopyAlert]().WhereEq("id", message.AboutID).First(ctx)
	if db.IsNotFound(err) {
		return nil, "They don't wait for it anymore.", nil
	}
	if err != nil {
		return nil, "", err
	}

	id, err := copyFor(ctx, alert)
	if err != nil {
		return nil, "", err
	}

	var variant *models.Variant
	if id != 0 {
		if variant, _, err = variantForSale(ctx, id); err != nil {
			return nil, "", err
		}
	}
	if variant == nil {
		// They hear about the next one...
		return nil, "It sold before this was sent. They stay on the list.", waitForCopy(ctx, alert)
	}

	name, err := copyName(ctx, *variant)
	if err != nil {
		return nil, "", err
	}

	return productEmail(ctx, message, *variant, name)
}

// copyName is a product's title and the state of one copy, such as Lightning
// Bolt, PSA 9.
func copyName(ctx context.Context, variant models.Variant) (string, error) {
	held, err := model.Query[models.CardVariant]().WhereEq("variant_id", variant.ID).First(ctx)
	if db.IsNotFound(err) {
		return nameOf(variant), nil
	}
	if err != nil {
		return "", err
	}

	name := variant.Product.Title + ", " + card.ConditionName(held.Condition)
	if held.Grader != "" {
		name = variant.Product.Title + ", " + held.Grader + " " + held.Grade
	}
	if held.Finish != "" && held.Finish != card.Normal {
		name += ", " + held.Finish
	}

	return name, nil
}

func followCopyAlert(ctx context.Context, message models.MarketingMessage) (string, error) {
	alert, err := model.Query[models.CopyAlert]().WhereEq("id", message.AboutID).First(ctx)
	if db.IsNotFound(err) {
		return store.From(ctx).SiteURL, nil
	}
	if err != nil {
		return "", err
	}

	id, err := copyFor(ctx, alert)
	if err != nil {
		return "", err
	}
	if id == 0 {
		return productAddress(ctx, alert.ProductID)
	}

	return variantAddress(ctx, alert.ProductID, id)
}

// MostWantedCopies lists the copies that most people wait for in a store.
func MostWantedCopies(ctx context.Context) ([]Wanted, error) {
	rows, err := db.Select[struct {
		ProductID    int64
		Title        string
		Condition    string
		Grader       string
		MinimumGrade int
		People       int64
	}](ctx, `
		select p.id as product_id, p.title, a.condition, a.grader, a.minimum_grade, count(*) as people
		from copy_alerts a join products p on p.id = a.product_id
		where a.store_id = ? and a.notified_at is null and p.deleted_at is null
		group by p.id, a.condition, a.grader, a.minimum_grade
		order by people desc, p.title, p.id, a.condition, a.grader, a.minimum_grade limit 20`, store.From(ctx).ID)

	wanted := make([]Wanted, len(rows))
	for i, row := range rows {
		wanted[i] = Wanted{row.ProductID, row.Title, describeWish(row.Condition, row.Grader, row.MinimumGrade), row.People}
	}

	return wanted, err
}

func describeWish(condition, grader string, minimumGrade int) string {
	switch {
	case condition == "":
		return "any copy"
	case condition == card.NearMint:
		return card.ConditionName(condition)
	case condition != Graded:
		return card.ConditionName(condition) + " or better"
	case minimumGrade == 0 && grader == "":
		return "any graded copy"
	case minimumGrade == 0:
		return "any grade from " + grader
	}

	if grader == "" {
		grader = "graded"
	}
	wish := grader + " " + strconv.FormatFloat(float64(minimumGrade)/10, 'f', -1, 64)
	if minimumGrade < 100 {
		wish += " or better"
	}

	return wish
}
