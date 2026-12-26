package etsy

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/cache"
	"go.laravel.com/date"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

const (
	mostCategories = 20

	whoSpecific       = "who_made"
	whenSpecific      = "when_made"
	supplySpecific    = "is_supply"
	tagsSpecific      = "tags"
	materialsSpecific = "materials"
	existingSpecific  = "listing"

	shippingTerm   = "shipping"
	returnTerm     = "returns"
	processingTerm = "processing"
	renewTerm      = "renew"

	yes = "yes"
	no  = "no"
)

type node struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Children []node `json:"children"`
}

// categories lists every category with the names of the ones above it.
func (c *client) categories(ctx context.Context) ([]connector.Category, error) {
	return cache.Remember(ctx, "etsy:categories", 24*time.Hour, func(ctx context.Context) ([]connector.Category, error) {
		var tree struct {
			Results []node `json:"results"`
		}
		if err := c.do(ctx, call{path: "/seller-taxonomy/nodes"}, &tree); err != nil {
			return nil, err
		}

		found := []connector.Category{}

		var walk func(above string, nodes []node)
		walk = func(above string, nodes []node) {
			for _, n := range nodes {
				name := above + n.Name
				found = append(found, connector.Category{ID: strconv.FormatInt(n.ID, 10), Name: name})
				walk(name+" > ", n.Children)
			}
		}
		walk("", tree.Results)

		return found, nil
	})
}

// words are the parts of a text that can be compared, whether or not there are
// several of something.
func words(text string) []string {
	found := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for i, word := range found {
		if len(word) > 3 {
			found[i] = strings.TrimSuffix(word, "s")
		}
	}

	return found
}

// Categories looks for the words of a text, because Etsy has no search for
// them. The category's own name counts more than those above it.
func (c *client) Categories(ctx context.Context, text string) ([]connector.Category, error) {
	all, err := c.categories(ctx)
	if err != nil {
		return nil, explain(err)
	}

	type match struct {
		connector.Category
		score int
	}
	wanted, matches := words(text), []match{}

	for _, category := range all {
		path := strings.Split(category.Name, " > ")
		own, above := words(path[len(path)-1]), words(category.Name)

		score := 0
		for _, word := range wanted {
			if slices.Contains(own, word) {
				score += 3
			} else if slices.Contains(above, word) {
				score++
			}
		}

		if score > 0 {
			matches = append(matches, match{category, score})
		}
	}

	slices.SortStableFunc(matches, func(a, b match) int { return cmp.Compare(b.score, a.score) })

	found := []connector.Category{}
	for _, m := range matches[:min(len(matches), mostCategories)] {
		found = append(found, m.Category)
	}

	return found, nil
}

type attributeValue struct {
	ID      int64  `json:"value_id"`
	Name    string `json:"name"`
	ScaleID *int64 `json:"scale_id"`
}

type attribute struct {
	ID       int64            `json:"property_id"`
	Name     string           `json:"display_name"`
	Required bool             `json:"is_required"`
	Supports bool             `json:"supports_attributes"`
	Values   []attributeValue `json:"possible_values"`
	Scales   []struct {
		ID   int64  `json:"scale_id"`
		Name string `json:"display_name"`
	} `json:"scales"`
}

// attributes are what Etsy asks in a category. It leaves out what has no
// choices.
func (c *client) attributes(ctx context.Context, categoryID string) ([]attribute, error) {
	var found struct {
		Results []attribute `json:"results"`
	}
	err := c.do(ctx, call{path: "/seller-taxonomy/nodes/" + url.PathEscape(categoryID) + "/properties"}, &found)

	return slices.DeleteFunc(found.Results, func(a attribute) bool { return !a.Supports || len(a.Values) == 0 }), err
}

func (c *client) Requirements(ctx context.Context, categoryID string) (connector.Requirements, error) {
	needed := connector.Requirements{TitleLength: titleLength, Conditions: []connector.Condition{}}

	needed.Specifics = []connector.Specific{
		{ID: whoSpecific, Name: "Who made it?", Required: true, Options: []connector.Choice{
			{ID: "i_did", Name: "I did"}, {ID: "collective", Name: "A member of my shop"}, {ID: "someone_else", Name: "Another company or person"},
		}},
		{ID: whenSpecific, Name: "When was it made?", Required: true, Options: periods(ctx)},
		{ID: supplySpecific, Name: "What is it?", Required: true, Options: []connector.Choice{
			{ID: no, Name: "A finished product"}, {ID: yes, Name: "A supply or tool to make things"},
		}},
	}

	attributes, err := c.attributes(ctx, categoryID)
	if err != nil {
		return needed, explain(err)
	}

	for _, a := range attributes {
		options := make([]connector.Choice, len(a.Values))
		for i, value := range a.Values {
			options[i] = connector.Choice{ID: strconv.FormatInt(value.ID, 10), Name: value.Name}

			for _, scale := range a.Scales {
				if value.ScaleID != nil && *value.ScaleID == scale.ID && len(a.Scales) > 1 {
					options[i].Name += " (" + scale.Name + ")"
				}
			}
		}

		needed.Specifics = append(needed.Specifics, connector.Specific{ID: strconv.FormatInt(a.ID, 10), Name: a.Name, Required: a.Required, Options: options})
	}

	needed.Specifics = append(needed.Specifics,
		connector.Specific{ID: tagsSpecific, Name: "Tags", Several: true, Free: true, Options: []connector.Choice{}},
		connector.Specific{ID: materialsSpecific, Name: "Materials", Several: true, Free: true, Options: []connector.Choice{}},
		connector.Specific{ID: existingSpecific, Name: "Take over an Etsy listing you already have, by its address", Free: true, Options: []connector.Choice{}},
	)

	needed.Terms, err = c.terms(ctx)

	return needed, explain(err)
}

// vintage is how many years old something has to be before Etsy calls it that.
// Etsy's periods move along with it.
const vintage = 20

func newest(ctx context.Context) int { return date.Now(ctx).Year() - vintage + 1 }

func periods(ctx context.Context) []connector.Choice {
	from := newest(ctx)

	choices := []connector.Choice{{ID: "made_to_order", Name: "It's made to order"}, {ID: "2020", Name: "2020 or later"}, {ID: "2010", Name: "2010 to 2019"}}
	if from < 2010 {
		choices = append(choices, connector.Choice{ID: "2005", Name: fmt.Sprintf("%d to 2009", from)})
	}
	choices = append(choices, connector.Choice{ID: "2000", Name: fmt.Sprintf("2000 to %d", min(from-1, 2009))})

	for decade := 1990; decade >= 1900; decade -= 10 {
		choices = append(choices, connector.Choice{ID: strconv.Itoa(decade), Name: strconv.Itoa(decade) + "s"})
	}

	return append(choices, connector.Choice{ID: "1800", Name: "1800s"}, connector.Choice{ID: "1700", Name: "1700s"}, connector.Choice{ID: "before_1700", Name: "Before 1700"})
}

// etsyPeriod is what Etsy calls a period in this year.
func etsyPeriod(ctx context.Context, id string) string {
	switch id {
	case "", "made_to_order", "before_1700":
		return id
	case "2020":
		return fmt.Sprintf("2020_%d", date.Now(ctx).Year())
	case "2010":
		return "2010_2019"
	case "2005":
		return fmt.Sprintf("%d_2009", newest(ctx))
	case "2000":
		return fmt.Sprintf("2000_%d", min(newest(ctx)-1, 2009))
	}

	return id + "s"
}

// terms are the profiles and policies that the shop has.
func (c *client) terms(ctx context.Context) ([]connector.Specific, error) {
	shop, err := c.shop(ctx)
	if err != nil {
		return nil, err
	}

	type choice struct {
		ShippingID int64  `json:"shipping_profile_id"`
		Title      string `json:"title"`

		ReturnID  int64  `json:"return_policy_id"`
		Returns   bool   `json:"accepts_returns"`
		Exchanges bool   `json:"accepts_exchanges"`
		Days      *int64 `json:"return_deadline"`

		ReadinessID int64  `json:"readiness_state_id"`
		Readiness   string `json:"readiness_state"`
		Label       string `json:"processing_days_display_label"`
	}

	terms := []connector.Specific{}

	for _, kind := range []struct {
		id, name, path, missing string
		describe                func(choice) connector.Choice
	}{
		{shippingTerm, "Shipping profile", "/shipping-profiles", "Your Etsy shop has no shipping profile yet. Add one in Etsy's Shop Manager under Settings, and then choose the category again.", func(p choice) connector.Choice {
			return connector.Choice{ID: strconv.FormatInt(p.ShippingID, 10), Name: p.Title}
		}},
		{returnTerm, "Return policy", "/policies/return", "Your Etsy shop has no return policy yet. Add one in Etsy's Shop Manager under Settings, and then choose the category again.", func(p choice) connector.Choice {
			name := "No returns or exchanges"
			switch {
			case p.Returns && p.Exchanges:
				name = "Returns and exchanges"
			case p.Returns:
				name = "Returns"
			case p.Exchanges:
				name = "Exchanges"
			}
			if p.Days != nil && (p.Returns || p.Exchanges) {
				name += fmt.Sprintf(" within %d days", *p.Days)
			}

			return connector.Choice{ID: strconv.FormatInt(p.ReturnID, 10), Name: name}
		}},
		{processingTerm, "Processing profile", "/readiness-state-definitions", "Your Etsy shop has no processing profile yet, which says how soon you ship. Add one in Etsy's Shop Manager under Settings, and then choose the category again.", func(p choice) connector.Choice {
			name := "Ready to ship"
			if p.Readiness == "made_to_order" {
				name = "Made to order"
			}
			if p.Label != "" {
				name += ", " + p.Label
			}

			return connector.Choice{ID: strconv.FormatInt(p.ReadinessID, 10), Name: name}
		}},
	} {
		var found struct {
			Results []choice `json:"results"`
		}
		if err := c.do(ctx, call{path: shop + kind.path}, &found); err != nil && !missing(err) {
			return nil, err
		}
		if len(found.Results) == 0 {
			return nil, &connector.Problem{Message: kind.missing}
		}

		options := []connector.Choice{}
		for _, p := range found.Results {
			options = append(options, kind.describe(p))
		}
		terms = append(terms, connector.Specific{ID: kind.id, Name: kind.name, Required: true, Options: options, Default: options[0].ID})
	}

	return append(terms, connector.Specific{
		ID: renewTerm, Name: "Renew it when it expires, for Etsy's listing fee", Required: true,
		Options: []connector.Choice{{ID: yes, Name: "Yes"}, {ID: no, Name: "No"}}, Default: yes,
	}), nil
}
