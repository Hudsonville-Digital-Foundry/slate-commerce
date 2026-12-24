package ebay

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

const (
	taxonomy = "/commerce/taxonomy/v1"
	// maxOptions limits how many known values a specific suggests, when others
	// are fine too. Some have thousands.
	maxOptions = 300

	shippingTerm = "shipping"
	paymentTerm  = "payment"
	returnTerm   = "returns"
	offersTerm   = "offers"
)

func (c *client) tree(ctx context.Context) (string, error) {
	var tree struct {
		ID string `json:"categoryTreeId"`
	}
	err := c.do(ctx, call{path: taxonomy + "/get_default_category_tree_id", query: url.Values{"marketplace_id": {c.marketplace().id}}, public: true}, &tree)

	return taxonomy + "/category_tree/" + url.PathEscape(tree.ID), err
}

func (c *client) Categories(ctx context.Context, text string) ([]connector.Category, error) {
	tree, err := c.tree(ctx)
	if err != nil {
		return nil, explain(err)
	}

	type category struct {
		ID    string `json:"categoryId"`
		Name  string `json:"categoryName"`
		Level int    `json:"categoryTreeNodeLevel"`
	}
	var found struct {
		Suggestions []struct {
			Category  category   `json:"category"`
			Ancestors []category `json:"categoryTreeNodeAncestors"`
		} `json:"categorySuggestions"`
	}
	if err := c.do(ctx, call{path: tree + "/get_category_suggestions", query: url.Values{"q": {text}}, public: true}, &found); err != nil {
		return nil, explain(err)
	}

	categories := make([]connector.Category, len(found.Suggestions))
	for i, s := range found.Suggestions {
		slices.SortFunc(s.Ancestors, func(a, b category) int { return cmp.Compare(a.Level, b.Level) })

		names := []string{}
		for _, ancestor := range s.Ancestors {
			names = append(names, ancestor.Name)
		}

		categories[i] = connector.Category{ID: s.Category.ID, Name: strings.Join(append(names, s.Category.Name), " > ")}
	}

	return categories, nil
}

func (c *client) Requirements(ctx context.Context, categoryID string) (connector.Requirements, error) {
	needed := connector.Requirements{TitleLength: titleLength}

	var err error
	if needed.Conditions, err = c.conditions(ctx, categoryID); err != nil {
		return needed, explain(err)
	}

	if needed.Specifics, err = c.specifics(ctx, categoryID); err != nil {
		return needed, explain(err)
	}

	needed.Terms, err = c.terms(ctx)

	return needed, explain(err)
}

// conditionNames are what eBay's Inventory API calls the numbers that the rest
// of eBay uses.
var conditionNames = map[string]string{
	"1000": "NEW", "1500": "NEW_OTHER", "1750": "NEW_WITH_DEFECTS", "2000": "CERTIFIED_REFURBISHED", "2010": "EXCELLENT_REFURBISHED",
	"2020": "VERY_GOOD_REFURBISHED", "2030": "GOOD_REFURBISHED", "2500": "SELLER_REFURBISHED", "2750": "LIKE_NEW",
	"2990": "PRE_OWNED_EXCELLENT", "3000": "USED_EXCELLENT", "3010": "PRE_OWNED_FAIR", "4000": "USED_VERY_GOOD", "5000": "USED_GOOD",
	"6000": "USED_ACCEPTABLE", "7000": "FOR_PARTS_OR_NOT_WORKING",
}

func (c *client) conditions(ctx context.Context, categoryID string) ([]connector.Condition, error) {
	var found struct {
		Policies []struct {
			CategoryID string `json:"categoryId"`
			Conditions []struct {
				ID          string `json:"conditionId"`
				Name        string `json:"conditionDescription"`
				Descriptors []struct {
					ID         string `json:"conditionDescriptorId"`
					Name       string `json:"conditionDescriptorName"`
					Constraint struct {
						Mode    string `json:"mode"`
						Usage   string `json:"usage"`
						Default string `json:"defaultConditionDescriptorValueId"`
					} `json:"conditionDescriptorConstraint"`
					Values []struct {
						ID   string `json:"conditionDescriptorValueId"`
						Name string `json:"conditionDescriptorValueName"`
					} `json:"conditionDescriptorValues"`
				} `json:"conditionDescriptors"`
			} `json:"itemConditions"`
		} `json:"itemConditionPolicies"`
	}

	err := c.do(ctx, call{
		path: "/sell/metadata/v1/marketplace/" + c.marketplace().id + "/get_item_condition_policies", query: url.Values{"filter": {"categoryIds:{" + categoryID + "}"}}, public: true,
	}, &found)
	if err != nil {
		return nil, err
	}

	conditions := []connector.Condition{}
	for _, policy := range found.Policies {
		if policy.CategoryID != categoryID {
			continue
		}

		for _, condition := range policy.Conditions {
			name, ok := conditionNames[condition.ID]
			if !ok {
				continue
			}

			details := []connector.Specific{}
			for _, d := range condition.Descriptors {
				options := make([]connector.Choice, len(d.Values))
				for i, value := range d.Values {
					options[i] = connector.Choice{ID: value.ID, Name: value.Name}
				}

				details = append(details, connector.Specific{
					ID: d.ID, Name: d.Name, Required: d.Constraint.Usage == "REQUIRED", Options: options, Free: len(options) == 0, Default: d.Constraint.Default,
				})
			}

			conditions = append(conditions, connector.Condition{ID: name, Name: condition.Name, Details: details})
		}
	}

	return conditions, nil
}

// conditionDetails puts what staff filled in about the condition the way that
// eBay wants it.
func (c *client) conditionDetails(ctx context.Context, details connector.ListingDetails) ([]values, error) {
	conditions, err := c.conditions(ctx, details.CategoryID)
	if err != nil {
		return nil, err
	}

	at := slices.IndexFunc(conditions, func(condition connector.Condition) bool { return condition.ID == details.Condition })
	if at < 0 {
		return nil, &connector.Problem{Message: "Choose a condition that eBay has in this category."}
	}

	descriptors := []values{}
	for _, specific := range conditions[at].Details {
		value := strings.TrimSpace(details.ConditionDetails[specific.ID])

		switch {
		case value == "" && specific.Required:
			return nil, &connector.Problem{Message: specific.Name + " is required for this condition."}
		case value == "":
		case specific.Free:
			descriptors = append(descriptors, values{"name": specific.ID, "additionalInfo": value})
		default:
			descriptors = append(descriptors, values{"name": specific.ID, "values": []string{value}})
		}
	}

	return descriptors, nil
}

func (c *client) specifics(ctx context.Context, categoryID string) ([]connector.Specific, error) {
	tree, err := c.tree(ctx)
	if err != nil {
		return nil, err
	}

	var found struct {
		Aspects []struct {
			Name       string `json:"localizedAspectName"`
			Constraint struct {
				Required    bool   `json:"aspectRequired"`
				Mode        string `json:"aspectMode"`
				Usage       string `json:"aspectUsage"`
				Cardinality string `json:"itemToAspectCardinality"`
			} `json:"aspectConstraint"`
			Values []struct {
				Value string `json:"localizedValue"`
			} `json:"aspectValues"`
		} `json:"aspects"`
	}
	if err := c.do(ctx, call{path: tree + "/get_item_aspects_for_category", query: url.Values{"category_id": {categoryID}}, public: true}, &found); err != nil {
		return nil, err
	}

	specifics := make([]connector.Specific, len(found.Aspects))
	for i, a := range found.Aspects {
		free := a.Constraint.Mode != "SELECTION_ONLY"

		options := []connector.Choice{}
		for _, value := range a.Values {
			if free && len(options) == maxOptions {
				break
			}
			options = append(options, connector.Choice{ID: value.Value, Name: value.Value})
		}

		specifics[i] = connector.Specific{
			ID: a.Name, Name: a.Name, Required: a.Constraint.Required, Options: options, Free: free, Several: a.Constraint.Cardinality == "MULTI",
		}
	}

	return specifics, nil
}

// terms are the seller's business policies.
func (c *client) terms(ctx context.Context) ([]connector.Specific, error) {
	terms := []connector.Specific{}

	for _, kind := range []struct{ id, name, path, list string }{
		{shippingTerm, "Shipping policy", "fulfillment_policy", "fulfillmentPolicies"},
		{paymentTerm, "Payment policy", "payment_policy", "paymentPolicies"},
		{returnTerm, "Return policy", "return_policy", "returnPolicies"},
	} {
		// Next to the list are counts and links...
		var answer map[string]any
		if err := c.do(ctx, call{path: "/sell/account/v1/" + kind.path, query: url.Values{"marketplace_id": {c.marketplace().id}}}, &answer); err != nil {
			return nil, err
		}

		options := []connector.Choice{}
		list, _ := answer[kind.list].([]any)
		for _, entry := range list {
			fields, _ := entry.(map[string]any)
			id, _ := fields[strings.TrimSuffix(kind.path, "_policy")+"PolicyId"].(string)
			name, _ := fields["name"].(string)
			options = append(options, connector.Choice{ID: id, Name: name})
		}

		if len(options) == 0 {
			return nil, &connector.Problem{Message: "Your eBay account has no " + strings.ToLower(kind.name) + " yet. Add business policies for shipping, payment and returns at eBay first."}
		}

		terms = append(terms, connector.Specific{ID: kind.id, Name: kind.name, Required: true, Options: options, Default: options[0].ID})
	}

	return append(terms, connector.Specific{
		ID: offersTerm, Name: "Let shoppers make an offer", Required: true, Options: []connector.Choice{{ID: "no", Name: "No"}, {ID: "yes", Name: "Yes"}}, Default: "no",
	}), nil
}
