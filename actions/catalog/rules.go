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

// onProduct and onVariant are the columns that rules look at, of a product p
// and its variant v. Tags aren't here, because they are a list.
var (
	onProduct = map[string]string{
		models.RuleTitle: "p.title", models.RuleProductType: "p.product_type", models.RuleVendor: "p.vendor",
	}
	onVariant = map[string]string{
		models.RuleVariantTitle: "v.title", models.RulePrice: "v.price", models.RuleCompareAtPrice: "v.compare_at_price",
		models.RuleWeight: "v.weight_grams",
		// What isn't counted never runs out...
		models.RuleStock: `(case when v.track_inventory then coalesce((
			select sum(l.on_hand - l.committed) from inventory_levels l join locations o on o.id = l.location_id
			where l.variant_id = v.id and o.sells_online and o.deleted_at is null), 0) else 1000000000 end)`,
	}
)

// tidy checks rules, and leaves out empty and repeated values.
func tidy(rules []models.CollectionRule) ([]models.CollectionRule, error) {
	if len(rules) > maxRules {
		return nil, &Problem{"rules", "A collection can have up to 30 rules."}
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

		if _, err := compile(rule); err != nil {
			return nil, err
		}

		tidied[i] = rule
	}

	return tidied, nil
}

// compile turns a rule into a condition for a product p or its variant v.
func compile(rule models.CollectionRule) (condition, error) {
	if len(rule.Values) > maxRuleValues || slices.ContainsFunc(rule.Values, func(v string) bool { return len(v) > maxRuleValue }) {
		return condition{}, &Problem{"rules", "A rule can have up to 100 values of up to 255 letters."}
	}

	switch rule.Field {
	case models.RuleTag:
		return compileTag(rule)
	case models.RuleTitle, models.RuleProductType, models.RuleVendor:
		return compileText(onProduct[rule.Field], rule)
	case models.RuleVariantTitle:
		return compileText(onVariant[rule.Field], rule)
	case models.RuleCompareAtPrice:
		// Shoppers only see a price from before when it was higher...
		switch rule.Operator {
		case models.RuleIsSet:
			return condition{"coalesce(v.compare_at_price, 0) > v.price", nil}, nil
		case models.RuleIsNotSet:
			return condition{"coalesce(v.compare_at_price, 0) <= v.price", nil}, nil
		}

		return compileNumber(onVariant[rule.Field], rule)
	case models.RulePrice, models.RuleWeight, models.RuleStock:
		return compileNumber(onVariant[rule.Field], rule)
	}

	return condition{}, unknownRule()
}

func unknownRule() error { return &Problem{"rules", "Choose what each rule looks at."} }

func compileTag(rule models.CollectionRule) (condition, error) {
	if len(rule.Values) == 0 {
		return condition{}, &Problem{"rules", "Enter a tag for each rule that looks at tags."}
	}

	keys, args := make([]string, len(rule.Values)), make([]any, len(rule.Values))
	for i, value := range rule.Values {
		keys[i], args[i] = "slate_tag_key(?)", value
	}
	sql := "slate_tag_keys(p.tags) && array[" + strings.Join(keys, ", ") + "]"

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
func fits(rules []models.CollectionRule, anyRule bool) (condition, error) {
	var product, variant []condition

	for _, rule := range rules {
		compiled, err := compile(rule)
		if err != nil {
			return condition{}, err
		}

		if _, ok := onVariant[rule.Field]; ok {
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
		one.sql = "exists (select 1 from variants v where v.product_id = p.id and v.deleted_at is null and " + one.sql + ")"
		product = append(product, one)
	}

	return join(product, with), nil
}
