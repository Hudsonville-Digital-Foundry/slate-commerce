package shopify

import (
	"context"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

// Group is one of the things that fill a Shopify collection. A product belongs
// to the collection when at least one of its groups takes it.
type Group struct {
	// Any says that one of the conditions is enough.
	Any        bool
	Conditions []Condition
	// Refused says why Slate can't have this group.
	Refused string
}

// Condition is in Shopify's words, either those of its API or those that
// people see, such as GREATER_THAN or "Greater Than".
type Condition struct {
	Field, Relation string
	Values          []string
	// All says that every value has to fit. Otherwise one is enough.
	All bool
}

var ruleFields = map[string]string{
	"tag": "tag", "title": "title", "type": "product_type", "vendor": "vendor", "variant title": "variant_title",
	"price": "price", "variant price": "price",
	"compare at price": "compare_at_price", "variant compare at price": "compare_at_price",
	"weight": "weight", "variant weight": "weight",
	"inventory stock": "stock", "variant inventory": "stock",
}

var ruleOperators = map[string]string{
	"equals": "is", "tagged with": "is", "not equals": "is_not", "does not equal": "is_not", "not tagged with": "is_not",
	"contains": "contains", "does not contain": "contains_not", "not contains": "contains_not",
	"starts with": "starts_with", "ends with": "ends_with", "greater than": "more_than", "less than": "less_than",
	"is set": "is_set", "is not empty": "is_set", "is not set": "is_not_set", "is empty": "is_not_set",
}

var sorts = map[string]string{
	"alpha asc": "title", "alphabet": "title", "alpha desc": "-title", "alphabet descending": "-title",
	"price asc": "price", "price": "price", "price desc": "-price", "price descending": "-price",
	"created": "oldest", "created desc": "newest", "created descending": "newest",
}

func words(text string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.ReplaceAll(text, "_", " "))), " ")
}

// Sort is what Slate calls one of Shopify's orders, or empty when it has no
// such order.
func Sort(order string) string { return sorts[words(order)] }

// Rules turns what fills a Shopify collection into Slate's rules, or says why
// that can't be done.
func Rules(groups []Group, currency string) (rules []connector.CollectionRule, anyRule bool, refused string) {
	groups = slices.DeleteFunc(slices.Clone(groups), func(g Group) bool { return g.Refused == "" && len(g.Conditions) == 0 })

	for _, group := range groups {
		found, anyOf, refused := group.rules(currency)
		if refused != "" {
			return nil, false, refused
		}

		if len(groups) > 1 && len(found) > 1 && !anyOf {
			return nil, false, "it combines several sets of conditions"
		}

		rules, anyRule = append(rules, found...), anyOf || len(groups) > 1
	}

	return rules, anyRule && len(rules) > 1, ""
}

func (g Group) rules(currency string) (rules []connector.CollectionRule, anyRule bool, refused string) {
	if g.Refused != "" {
		return nil, false, g.Refused
	}

	alone := len(g.Conditions) == 1
	anyRule = g.Any

	for _, c := range g.Conditions {
		rule, refused := c.rule(currency)
		if refused != "" {
			return nil, false, refused
		}

		// Slate's rules want one of several values, or none of them...
		together := c.All == (rule.Operator == "is_not" || rule.Operator == "contains_not")
		if len(rule.Values) < 2 || together {
			rules = append(rules, rule)

			continue
		}

		// ...so anything else takes a rule for each value.
		if alone {
			anyRule = !c.All
		} else if anyRule == c.All {
			return nil, false, "it mixes conditions that all have to be true with ones where any is enough"
		}
		for _, value := range rule.Values {
			rules = append(rules, connector.CollectionRule{Field: rule.Field, Operator: rule.Operator, Values: []string{value}})
		}
	}

	return rules, anyRule, ""
}

func (c Condition) rule(currency string) (rule connector.CollectionRule, refused string) {
	field, known := ruleFields[words(strings.ReplaceAll(c.Field, "-", " "))]
	operator, understood := ruleOperators[words(c.Relation)]
	if !known || !understood {
		return rule, "Slate has no rule for \"" + strings.TrimSpace(c.Field+" "+words(c.Relation)) + "\""
	}

	rule = connector.CollectionRule{Field: field, Operator: operator, Values: c.Values}

	if operator == "is_set" || operator == "is_not_set" {
		rule.Values = nil

		return rule, ""
	}

	if len(c.Values) == 0 {
		return rule, "a condition about \"" + c.Field + "\" has no value"
	}

	var read func(string) string
	switch field {
	case "price", "compare_at_price":
		read = func(text string) string { return connector.Money(text, currency) }
	case "weight":
		read = grams
	case "stock":
		read = whole
	default:
		return rule, ""
	}

	rule.Values = make([]string, len(c.Values))
	for i, value := range c.Values {
		if rule.Values[i] = read(value); rule.Values[i] == "" {
			return rule, "Slate can't read \"" + value + "\" as a " + strings.ReplaceAll(field, "_", " ")
		}
	}

	return rule, ""
}

func whole(text string) string {
	number, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil {
		return ""
	}

	return strconv.FormatInt(number, 10)
}

// grams reads a weight that says its unit, such as "1.5 kg".
func grams(text string) string {
	amount, unit, _ := strings.Cut(strings.TrimSpace(text), " ")

	each, ok := map[string]float64{
		"g": 1, "grams": 1, "kg": 1000, "kilograms": 1000, "oz": 28.349523125, "ounces": 28.349523125, "lb": 453.59237, "pounds": 453.59237,
	}[strings.ToLower(strings.TrimSpace(unit))]

	number, err := strconv.ParseFloat(amount, 64)
	if err != nil || !ok || number < 0 {
		return ""
	}

	return strconv.FormatInt(int64(math.Round(number*each)), 10)
}

type collection struct {
	ID, Handle, Title, DescriptionHTML, SortOrder string
	SEO                                           struct{ Title, Description string }
	Image                                         *struct{ URL, AltText string }
	Sources                                       []collectionSource
}

type collectionSource struct {
	ID, Kind  string
	Inclusion *struct {
		MatchType  string
		Conditions []collectionCondition
		Selections selections
	}
	Exclusion *struct {
		Conditions []struct{ Type string }
		Selections struct{ Nodes []struct{ Type string } }
	}
}

type selections struct {
	PageInfo page
	Nodes    []struct {
		Product *struct{ ID, Handle string }
	}
}

type collectionCondition struct {
	Type, MatchType                                                                          string
	TagRelation, TextRelation, PriceRelation, CompareRelation, StockRelation, WeightRelation string
	Values                                                                                   []string
	Price                                                                                    *struct{ Amount string }
	Stock                                                                                    *int64
	Weight                                                                                   *struct {
		Unit  string
		Value float64
	}
}

const (
	conditionPrefix = "CollectionSourceInclusionCondition"

	collectionSelections = `pageInfo { hasNextPage endCursor } nodes { product { id handle } }`
	collectionFields     = `
		id handle title descriptionHtml sortOrder seo { title description } image { url altText }
		sources {
			id kind: __typename
			... on CollectionConditionsSource {
				inclusion {
					matchType
					selections(first: 50) { ` + collectionSelections + ` }
					conditions {
						type: __typename
						... on CollectionSourceInclusionConditionProductTag { tagRelation: relation matchType values }
						... on CollectionSourceInclusionConditionProductTitle { textRelation: relation matchType values }
						... on CollectionSourceInclusionConditionProductType { textRelation: relation matchType values }
						... on CollectionSourceInclusionConditionProductVendor { textRelation: relation matchType values }
						... on CollectionSourceInclusionConditionVariantTitle { textRelation: relation matchType values }
						... on CollectionSourceInclusionConditionVariantPrice { priceRelation: relation price: value { amount } }
						... on CollectionSourceInclusionConditionVariantCompareAtPrice { compareRelation: relation price: value { amount } }
						... on CollectionSourceInclusionConditionVariantInventory { stockRelation: relation stock: value }
						... on CollectionSourceInclusionConditionVariantWeight { weightRelation: relation weight: value { unit value } }
					}
				}
				exclusion {
					conditions { type: __typename }
					selections(first: 1) { nodes { type: __typename } }
				}
			}
		}`
)

// ReadCollections only reads. Nothing in Shopify changes.
func (c *client) ReadCollections(ctx context.Context, yield func(connector.Collection) error) error {
	for after := (*string)(nil); ; {
		var found struct {
			Collections struct {
				PageInfo page
				Nodes    []collection
			}
		}

		err := c.query(ctx, `
			query ($after: String) {
				collections(first: 5, after: $after, sortKey: ID) { pageInfo { hasNextPage endCursor } nodes {`+collectionFields+`} }
			}`, vars{"after": after}, &found)
		if err != nil {
			return err
		}

		for _, each := range found.Collections.Nodes {
			described, err := c.describeCollection(ctx, each)
			if err != nil {
				return err
			}

			if err := yield(described); err != nil {
				return err
			}
		}

		if after = &found.Collections.PageInfo.EndCursor; !found.Collections.PageInfo.HasNextPage {
			return nil
		}
	}
}

func (c *client) describeCollection(ctx context.Context, found collection) (connector.Collection, error) {
	described := connector.Collection{
		Handle: found.Handle, Title: found.Title, Description: found.DescriptionHTML, Sort: Sort(found.SortOrder),
		SEOTitle: found.SEO.Title, SEODescription: found.SEO.Description,
	}
	if found.Image != nil {
		described.ImageURL, described.ImageAlt = found.Image.URL, found.Image.AltText
	}

	var groups []Group

	for _, source := range found.Sources {
		if source.Inclusion == nil {
			groups = append(groups, Group{Refused: "it gets products from another collection or an app"})

			continue
		}

		group := Group{Any: source.Inclusion.MatchType == "ANY"}
		if leftOut := source.Exclusion; leftOut != nil && len(leftOut.Conditions)+len(leftOut.Selections.Nodes) > 0 {
			group.Refused = "it leaves out some of the products that its conditions find"
		}
		for _, condition := range source.Inclusion.Conditions {
			group.Conditions = append(group.Conditions, condition.describe())
		}
		groups = append(groups, group)

		picked, err := c.picks(ctx, found.ID, source)
		if err != nil {
			return described, err
		}
		described.Picks = append(described.Picks, picked...)
	}

	described.Rules, described.AnyRule, described.Refused = Rules(groups, c.account.Currency)

	return described, nil
}

func (c collectionCondition) describe() Condition {
	name := strings.TrimPrefix(c.Type, conditionPrefix)
	described := Condition{
		Field: name, Relation: c.TagRelation + c.TextRelation + c.PriceRelation + c.CompareRelation + c.StockRelation + c.WeightRelation,
		Values: c.Values, All: c.MatchType == "ALL",
	}

	if known, ok := map[string]string{
		"ProductTag": "tag", "ProductTitle": "title", "ProductType": "type", "ProductVendor": "vendor", "VariantTitle": "variant title",
		"VariantPrice": "price", "VariantCompareAtPrice": "compare at price", "VariantInventory": "variant inventory", "VariantWeight": "weight",
	}[name]; ok {
		described.Field = known
	}

	switch {
	case c.Price != nil:
		described.Values = []string{c.Price.Amount}
	case c.Stock != nil:
		described.Values = []string{strconv.FormatInt(*c.Stock, 10)}
	case c.Weight != nil:
		described.Values = []string{strconv.FormatFloat(c.Weight.Value, 'f', -1, 64) + " " + c.Weight.Unit}
	}

	return described
}

// picks reads the rest of a long list of products that someone chose.
func (c *client) picks(ctx context.Context, id string, source collectionSource) ([]connector.Pick, error) {
	var picked []connector.Pick

	for chosen := source.Inclusion.Selections; ; {
		for _, node := range chosen.Nodes {
			if node.Product != nil {
				picked = append(picked, connector.Pick{ID: node.Product.ID, Handle: node.Product.Handle})
			}
		}

		if !chosen.PageInfo.HasNextPage {
			return picked, nil
		}

		var found struct {
			Collection *struct{ Sources []collectionSource }
		}

		err := c.query(ctx, `
			query ($id: ID!, $after: String) {
				collection(id: $id) { sources { id ... on CollectionConditionsSource { inclusion { selections(first: 250, after: $after) { `+collectionSelections+` } } } } }
			}`, vars{"id": id, "after": chosen.PageInfo.EndCursor}, &found)
		if err != nil {
			return nil, err
		}

		chosen = selections{}
		if found.Collection != nil {
			for _, other := range found.Collection.Sources {
				if other.ID == source.ID && other.Inclusion != nil {
					chosen = other.Inclusion.Selections
				}
			}
		}
	}
}
