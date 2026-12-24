package ebay

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/card"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
)

// eBay's numbers for single trading cards.
const (
	cardCategory     = "183454"
	cardCategoryName = "Toys & Hobbies > Collectible Card Games > CCG Individual Cards"

	graded   = "LIKE_NEW"
	ungraded = "USED_VERY_GOOD"

	cardCondition = "40001"
	cardGrader    = "27501"
	cardGrade     = "27502"
	cardCert      = "27503"
	otherGrader   = "2750123"
)

// A damaged card has no place in eBay's list, so staff choose.
var cardConditions = map[string]string{
	card.NearMint: "400010", card.LightlyPlayed: "400015", card.ModeratelyPlayed: "400016", card.HeavilyPlayed: "400017",
}

var graders = map[string]string{
	"PSA": "275010", "BGS": "275013", "CGC": "275015", "SGC": "275016", "TAG": "2750115", "ACE": "2750119",
}

// The number of a grade ends in its place in this list.
var grades = []string{
	"10", "9.5", "9", "8.5", "8", "7.5", "7", "6.5", "6", "5.5", "5", "4.5", "4", "3.5", "3", "2.5", "2", "1.5", "1",
}

var gameNames = map[string]string{
	"magic": "Magic: The Gathering", "pokemon": "Pokémon TCG", "yugioh": "Yu-Gi-Oh! TCG",
}

func (Module) DescribeCard(c connector.CardCopy) connector.ListingDetails {
	details := connector.ListingDetails{
		CategoryID: cardCategory, CategoryName: cardCategoryName, ConditionDetails: map[string]string{}, Specifics: map[string]string{},
	}

	finish := c.Finish
	if finish == card.Normal {
		finish = "Regular"
	}

	for name, value := range map[string]string{
		"Game": cmp.Or(gameNames[c.Card.Game.ID], c.Card.Game.Name), "Card Name": c.Card.Name, "Set": c.Card.SetName, "Card Number": c.Card.Number,
		"Rarity": c.Card.Rarity, "Language": card.LanguageName(c.Card.Language), "Finish": finish,
	} {
		if value != "" {
			details.Specifics[name] = value
		}
	}

	if c.Grader != "" {
		details.Condition = graded
		details.ConditionDetails[cardGrader] = cmp.Or(graders[strings.ToUpper(c.Grader)], otherGrader)

		// Some graders put a word next to the number...
		number, _, _ := strings.Cut(c.Grade, " ")
		if at := slices.Index(grades, strings.TrimSuffix(number, ".0")); at >= 0 {
			details.ConditionDetails[cardGrade] = cardGrade + strconv.Itoa(at)
		}

		if c.CertNumber != "" {
			details.ConditionDetails[cardCert] = c.CertNumber
		}
	} else if id, ok := cardConditions[c.Condition]; ok {
		details.Condition = ungraded
		details.ConditionDetails[cardCondition] = id
	}

	return details
}
