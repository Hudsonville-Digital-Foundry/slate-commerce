package marketing

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const maxConditions = 10

// What a segment can look at, and how it compares that.
const (
	fieldOrders        = "orders"
	fieldSpent         = "spent"
	fieldLastOrder     = "last_order"
	fieldCustomerSince = "customer_since"
	fieldProduct       = "product"
	fieldCountry       = "country"
	fieldTag           = "tag"

	atLeast = "at_least"
	atMost  = "at_most"
	within  = "within"
	before  = "before"
	is      = "is"
	isNot   = "is_not"
)

var country = regexp.MustCompile(`^[A-Z]{2}$`)

// settled is a condition for the orders o that customers c placed in a store.
func settled(storeID int64) string {
	return fmt.Sprintf("o.customer_id = c.id and o.store_id = %d and o.paid_at is not null and o.status <> 'canceled'", storeID)
}

// filter is a part of a query's where clause.
type filter struct {
	sql  string
	args []any
}

// compile turns a condition into a filter for customers named c.
func compile(condition models.Condition, storeID int64, now time.Time) (filter, error) {
	settled := settled(storeID)
	field, value := condition.Field, strings.TrimSpace(condition.Value)
	unknown := &Problem{"conditions", "Choose what each condition looks at."}

	switch field {
	case fieldOrders, fieldSpent:
		number, err := strconv.ParseInt(value, 10, 64)
		if err != nil || number < 0 {
			return filter{}, &Problem{"conditions", "Enter a number that is 0 or more."}
		}

		amount := "(select count(*) from orders o where " + settled + ")"
		if field == fieldSpent {
			amount = "(select coalesce(sum(o.total - o.refunded_total), 0) from orders o where " + settled + ")"
		}

		switch condition.Operator {
		case atLeast:
			return filter{amount + " >= ?", []any{number}}, nil
		case atMost:
			return filter{amount + " <= ?", []any{number}}, nil
		}

	case fieldLastOrder, fieldCustomerSince:
		days, err := strconv.Atoi(value)
		if err != nil || days < 1 || days > 3650 {
			return filter{}, &Problem{"conditions", "Enter a number of days from 1 to 3650."}
		}

		moment := "c.created_at"
		if field == fieldLastOrder {
			moment = "(select max(o.placed_at) from orders o where " + settled + ")"
		}

		switch condition.Operator {
		case within:
			return filter{moment + " >= ?", []any{now.AddDate(0, 0, -days)}}, nil
		case before:
			return filter{moment + " < ?", []any{now.AddDate(0, 0, -days)}}, nil
		}

	case fieldProduct:
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id < 1 {
			return filter{}, &Problem{"conditions", "Choose a product."}
		}

		return either(condition.Operator, "exists (select 1 from orders o join order_items i on i.order_id = o.id where "+settled+" and i.product_id = ?)", id)

	case fieldCountry:
		code := strings.ToUpper(value)
		if !country.MatchString(code) {
			return filter{}, &Problem{"conditions", "Enter a country's code of two letters, such as US."}
		}

		return either(condition.Operator, "exists (select 1 from customer_addresses a where a.customer_id = c.id and a.country = ?)", code)

	case fieldTag:
		if value == "" {
			return filter{}, &Problem{"conditions", "Enter a tag."}
		}

		return either(condition.Operator, "exists (select 1 from jsonb_array_elements_text(c.tags) t where lower(t) = lower(?))", value)
	}

	return filter{}, unknown
}

func either(operator, sql string, arg any) (filter, error) {
	switch operator {
	case is:
		return filter{sql, []any{arg}}, nil
	case isNot:
		return filter{"not " + sql, []any{arg}}, nil
	}

	return filter{}, &Problem{"conditions", "Choose what each condition looks at."}
}

// audience is the subscribers of the store that ctx is about who meet all conditions, as customers named c.
func audience(ctx context.Context, conditions []models.Condition) (filter, error) {
	storeID := store.From(ctx).ID
	whole := filter{sql: "from customers c where " + agreed(storeID, "c") + " and c.email is not null and not " + suppressed(storeID, "c.email")}

	sql, args, err := Matching(ctx, conditions)
	whole.sql += sql
	whole.args = args

	return whole, err
}

// Matching adds conditions to a query's where clause, for customers named c.
// What they ordered is about the store that ctx is about.
func Matching(ctx context.Context, conditions []models.Condition) (sql string, args []any, err error) {
	if len(conditions) > maxConditions {
		return "", nil, &Problem{"conditions", "A segment can have up to 10 conditions."}
	}

	for _, condition := range conditions {
		part, err := compile(condition, store.From(ctx).ID, date.Now(ctx))
		if err != nil {
			return "", nil, err
		}

		sql += " and " + part.sql
		args = append(args, part.args...)
	}

	return sql, args, nil
}

// Count is how many subscribers meet all conditions now.
func Count(ctx context.Context, conditions []models.Condition) (int64, error) {
	who, err := audience(ctx, conditions)
	if err != nil {
		return 0, err
	}

	return db.SelectOne[int64](ctx, "select count(*) "+who.sql, who.args...)
}

// Subscribers counts the people who agreed to marketing emails.
func Subscribers(ctx context.Context) (int64, error) { return Count(ctx, nil) }

func SaveSegment(ctx context.Context, segment models.MarketingSegment) error {
	if len(segment.Conditions.V) == 0 {
		return &Problem{"conditions", "Add at least one condition."}
	}

	if _, err := audience(ctx, segment.Conditions.V); err != nil {
		return err
	}

	segment.StoreID = store.From(ctx).ID

	return models.Save(ctx, segment.ID, &segment)
}

// DeleteSegment keeps campaigns that were sent to it, and refuses while one
// still has to be.
func DeleteSegment(ctx context.Context, segment models.MarketingSegment) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		uses, err := model.Query[models.MarketingCampaign]().WhereEq("marketing_segment_id", segment.ID).LockForUpdate().Get(ctx)
		if err != nil {
			return err
		}

		for _, campaign := range uses {
			if campaign.Status == models.CampaignDraft || campaign.Status == models.CampaignScheduled {
				return &Problem{"segment", `"` + campaign.Name + `" is for this segment. Choose another one there first.`}
			}
		}

		_, err = model.Query[models.MarketingCampaign]().WhereIn("id", model.Keys(uses)).Update(ctx, db.Values{"marketing_segment_id": nil})
		if err != nil {
			return err
		}

		return model.Delete(ctx, &segment)
	})
}
