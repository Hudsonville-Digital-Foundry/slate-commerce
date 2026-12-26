package listings

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
)

// suggest fills in what Slate knows already, and says whether the marketplace
// recognized a trading card.
func suggest(ctx context.Context, c models.SyncConnection, product models.Product, variantID int64) (connector.ListingDetails, bool, error) {
	details := connector.ListingDetails{Title: product.Title, Specifics: map[string]string{}, ConditionDetails: map[string]string{}, Terms: map[string]string{}}

	held, found, err := cardCopy(ctx, product, variantID)
	if err != nil {
		return details, false, err
	}

	_, provider, _ := module.From(ctx).Connector(c.Connector)
	maxTitle := len(product.Title)
	if provider != nil {
		maxTitle = provider.Traits().TitleLength
	}

	if lister, ok := provider.(connector.CardLister); ok && found {
		state := cardState(held)
		details = lister.DescribeCard(held)
		details.Title, details.Terms = shorten(product.Title, maxTitle-len([]rune(state)))+state, map[string]string{}

		return details, true, nil
	}

	if product.Vendor != "" {
		details.Specifics["Brand"] = product.Vendor
	}

	for _, v := range product.Variants {
		if v.ID != variantID {
			continue
		}

		for i, value := range v.OptionValues.V {
			details.Title += " " + value
			details.Specifics[product.Options.V[i].Name] = value
		}
	}
	details.Title = shorten(details.Title, maxTitle)

	return details, false, nil
}

func shorten(title string, length int) string {
	if letters := []rune(title); len(letters) > length {
		return strings.TrimSpace(string(letters[:max(length, 0)]))
	}

	return title
}

// cardState is what a title says about a copy, without what goes without saying.
func cardState(c connector.CardCopy) string {
	state := ""
	for _, word := range []string{c.Finish, c.Grader, c.Grade, card.ConditionName(c.Condition)} {
		if word != "" && word != card.Normal {
			state += " " + word
		}
	}

	return state
}

// cardCopy is the trading card that a listing is about, if it is one.
func cardCopy(ctx context.Context, product models.Product, variantID int64) (connector.CardCopy, bool, error) {
	known, err := model.Query[models.Card]().WhereEq("product_id", product.ID).First(ctx)
	if db.IsNotFound(err) {
		return connector.CardCopy{}, false, nil
	}
	if err != nil {
		return connector.CardCopy{}, false, err
	}

	ids := []int64{}
	for _, v := range product.Variants {
		if variantID == 0 || v.ID == variantID {
			ids = append(ids, v.ID)
		}
	}

	rows, err := model.Query[models.CardVariant]().WhereEq("card_id", known.ID).WhereIn("variant_id", ids).Get(ctx)
	if err != nil {
		return connector.CardCopy{}, false, err
	}

	// A variant that isn't known as a copy can be in any state...
	if len(rows) < len(ids) {
		rows = append(rows, models.CardVariant{})
	}

	shared := func(value func(models.CardVariant) string) string {
		if len(rows) == 0 || slices.ContainsFunc(rows, func(v models.CardVariant) bool { return value(v) != value(rows[0]) }) {
			return ""
		}

		return value(rows[0])
	}

	return connector.CardCopy{
		Card: card.Card{
			Game: card.Game{ID: known.Game, Name: known.GameName}, SetCode: known.SetCode, SetName: known.SetName, Number: known.Number,
			Name: known.Name, Rarity: known.Rarity, Language: known.Language,
		},
		Condition:  shared(func(v models.CardVariant) string { return v.Condition }),
		Finish:     shared(func(v models.CardVariant) string { return v.Finish }),
		Grader:     shared(func(v models.CardVariant) string { return v.Grader }),
		Grade:      shared(func(v models.CardVariant) string { return v.Grade }),
		CertNumber: shared(func(v models.CardVariant) string { return v.CertNumber }),
	}, true, nil
}
