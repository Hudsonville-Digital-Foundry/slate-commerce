package catalog

import (
	"slices"
	"strconv"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const (
	maxRules      = 30
	maxRuleValues = 100
	maxRuleValue  = 255
)

// condition is a part of a query's where clause.
type condition struct {
	sql  string
	args []any
}

func join(conditions []condition, with string) condition {
	parts, args := make([]string, len(conditions)), []any{}
	for i, c := range conditions {
		parts[i] = c.sql
		args = append(args, c.args...)
	}

	return condition{"(" + strings.Join(parts, " "+with+" ") + ")", args}
}

// subject is what rules look at: a product p and its variants v.
type subject struct {
	// product and variant are the columns that rules can look at. Tags are
	// separate, because they are a list.
	product, variant map[string]string
	tags             string
	// variants selects those of p that can be sold.
	variants string
}

var ours = subject{
	product: map[string]string{
		models.RuleTitle: "p.title", models.RuleProductType: "p.product_type", models.RuleVendor: "p.vendor",
	},
	variant: map[string]string{
		models.RuleVariantTitle: "v.title", models.RulePrice: "v.price", models.RuleCompareAtPrice: "v.compare_at_price",
		models.RuleWeight: "v.weight_grams",
		// What isn't counted or is made to order never runs out...
		models.RuleStock: `(case when v.track_inventory and not v.made_to_order then coalesce((
			select sum(l.available) from sellable_levels l join locations o on o.id = l.location_id
			where l.variant_id = v.id and o.sells_online and o.deleted_at is null), 0) else 1000000000 end)`,
	},
	tags:     "p.tags",
	variants: "variants v where v.product_id = p.id and v.deleted_at is null",
}

// synced is a product that Slate keeps the same in several systems. Not all of
// what a collection can look at is known about those.
var synced = subject{
	product: map[string]string{
		models.RuleTitle: "coalesce(p.fields->>'title', '')", models.RuleProductType: "coalesce(p.fields->>'product_type', '')",
		models.RuleVendor: "coalesce(p.fields->>'vendor', '')",
	},
	variant: map[string]string{
		models.RulePrice: "coalesce(nullif(v.fields->>'price', '')::bigint, 0)",
		models.RuleStock: `coalesce((select sum(greatest(s.quantity, 0)) from sync_stocks s where s.sync_variant_id = v.id),
			case when exists (select 1 from sync_records r where r.sync_variant_id = v.id and r.tracked) then 0 else 1000000000 end)`,
	},
	tags:     "to_jsonb(string_to_array(coalesce(p.fields->>'tags', ''), E'\\n'))",
	variants: "sync_variants v where v.sync_product_id = p.id",
}

// SyncedRules checks rules about products of the sync engine, and turns them
// into a condition for a sync_products p. Without rules, every product fits.
func SyncedRules(rules []models.CollectionRule, anyRule bool) (tidied []models.CollectionRule, sql string, args []any, err error) {
	if tidied, err = synced.tidy(rules); err != nil || len(tidied) == 0 {
		return tidied, "true", nil, err
	}

	found, err := synced.fits(tidied, anyRule)

	return tidied, found.sql, found.args, err
}

// tidy checks rules, and leaves out empty and repeated values.
func (s subject) tidy(rules []models.CollectionRule) ([]models.CollectionRule, error) {
	if len(rules) > maxRules {
		return nil, &Problem{"rules", "There can be up to 30 rules."}
	}

	tidied := make([]models.CollectionRule, len(rules))

	for i, rule := range rules {
		values := []string{}
		for _, value := range rule.Values {
			if value = strings.TrimSpace(value); value != "" && !slices.Contains(values, value) {
				values = append(values, value)
			}
		}
		rule.Values = values

		if _, err := s.compile(rule); err != nil {
			return nil, err
		}

		tidied[i] = rule
	}

	return tidied, nil
}

// compile turns a rule into a condition for a product p or its variant v.
func (s subject) compile(rule models.CollectionRule) (condition, error) {
	if len(rule.Values) > maxRuleValues || slices.ContainsFunc(rule.Values, func(v string) bool { return len(v) > maxRuleValue }) {
		return condition{}, &Problem{"rules", "A rule can have up to 100 values of up to 255 letters."}
	}

	if s.product[rule.Field]+s.variant[rule.Field] == "" && rule.Field != models.RuleTag {
		return condition{}, unknownRule()
	}

	switch rule.Field {
	case models.RuleTag:
		return s.compileTag(rule)
	case models.RuleTitle, models.RuleProductType, models.RuleVendor:
		return compileText(s.product[rule.Field], rule)
	case models.RuleVariantTitle:
		return compileText(s.variant[rule.Field], rule)
	case models.RuleCompareAtPrice:
		// Shoppers only see a price from before when it was higher...
		switch rule.Operator {
		case models.RuleIsSet:
			return condition{"coalesce(v.compare_at_price, 0) > v.price", nil}, nil
		case models.RuleIsNotSet:
			return condition{"coalesce(v.compare_at_price, 0) <= v.price", nil}, nil
		}

		return compileNumber(s.variant[rule.Field], rule)
	case models.RulePrice, models.RuleWeight, models.RuleStock:
		return compileNumber(s.variant[rule.Field], rule)
	}

	return condition{}, unknownRule()
}

func unknownRule() error { return &Problem{"rules", "Choose what each rule looks at."} }

func (s subject) compileTag(rule models.CollectionRule) (condition, error) {
	if len(rule.Values) == 0 {
		return condition{}, &Problem{"rules", "Enter a tag for each rule that looks at tags."}
	}

	keys, args := make([]string, len(rule.Values)), make([]any, len(rule.Values))
	for i, value := range rule.Values {
		keys[i], args[i] = "slate_tag_key(?)", value
	}
	sql := "slate_tag_keys(" + s.tags + ") && array[" + strings.Join(keys, ", ") + "]"

	switch rule.Operator {
	case models.RuleIs:
		return condition{sql, args}, nil
	case models.RuleIsNot:
		return condition{"not " + sql, args}, nil
	}

	return condition{}, unknownRule()
}

func compileText(column string, rule models.CollectionRule) (condition, error) {
	if len(rule.Values) == 0 {
		return condition{}, &Problem{"rules", "Enter what each rule has to find."}
	}

	var sql string
	times := 1

	switch rule.Operator {
	case models.RuleIs, models.RuleIsNot:
		sql = "lower(" + column + ") = lower(?::text)"
	case models.RuleContains, models.RuleContainsNot:
		sql = "strpos(lower(" + column + "), lower(?::text)) > 0"
	case models.RuleStartsWith:
		sql = "starts_with(lower(" + column + "), lower(?::text))"
	case models.RuleEndsWith:
		sql, times = "right(lower("+column+"), length(lower(?::text))) = lower(?::text)", 2
	default:
		return condition{}, unknownRule()
	}

	options := make([]condition, len(rule.Values))
	for i, value := range rule.Values {
		options[i] = condition{sql, slices.Repeat([]any{value}, times)}
	}

	whole := join(options, "or")
	if rule.Operator == models.RuleIsNot || rule.Operator == models.RuleContainsNot {
		whole.sql = "not " + whole.sql
	}

	return whole, nil
}

func compileNumber(column string, rule models.CollectionRule) (condition, error) {
	if len(rule.Values) != 1 {
		return condition{}, &Problem{"rules", "Enter one number for each rule about a price, a weight, or stock."}
	}

	number, err := strconv.ParseInt(rule.Values[0], 10, 64)
	if err != nil || number < 0 {
		return condition{}, &Problem{"rules", "Enter a number that is 0 or more."}
	}

	comparison, ok := map[string]string{
		models.RuleIs: "=", models.RuleIsNot: "is distinct from", models.RuleMoreThan: ">", models.RuleLessThan: "<",
	}[rule.Operator]
	if !ok {
		return condition{}, unknownRule()
	}

	return condition{column + " " + comparison + " ?::bigint", []any{number}}, nil
}

// fits is true for a product p that the rules find.
func (s subject) fits(rules []models.CollectionRule, anyRule bool) (condition, error) {
	var product, variant []condition

	for _, rule := range rules {
		compiled, err := s.compile(rule)
		if err != nil {
			return condition{}, err
		}

		if _, ok := s.variant[rule.Field]; ok {
			variant = append(variant, compiled)
		} else {
			product = append(product, compiled)
		}
	}

	with := "and"
	if anyRule {
		with = "or"
	}

	// When all rules have to hold, one variant has to fit all of those about
	// variants: a small shirt under $20, and not any small shirt that also comes
	// in a cheaper size...
	if len(variant) > 0 {
		one := join(variant, with)
		one.sql = "exists (select 1 from " + s.variants + " and " + one.sql + ")"
		product = append(product, one)
	}

	return join(product, with), nil
}
