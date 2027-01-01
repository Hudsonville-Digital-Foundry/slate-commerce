package catalog

import (
	"regexp"
	"strings"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

var (
	soundsNew         = regexp.MustCompile(`(?i)^(brand[ -]new|new|(factory )?sealed|unopened|unused)\b`)
	soundsOpened      = regexp.MustCompile(`(?i)\b(open|opened|other)\b`)
	soundsRefurbished = regexp.MustCompile(`(?i)\b(refurb|refurbished|renewed|remanufactured)\b`)
)

// ConditionOf says whether a variant is new, used, or refurbished, which are the
// only words that Google and the like know. What staff chose for the product
// counts first. Otherwise it is new, unless it has a condition such as Good, or
// the grade of a card.
func ConditionOf(p models.Product, v models.Variant) string {
	if p.Condition != "" {
		return p.Condition
	}

	for i, option := range p.Options.V {
		if i < len(v.OptionValues.V) && strings.EqualFold(strings.TrimSpace(option.Name), models.ConditionOption) {
			return read(v.OptionValues.V[i])
		}
	}

	return models.ConditionNew
}

func read(condition string) string {
	condition = strings.TrimSpace(condition)

	switch {
	case soundsRefurbished.MatchString(condition):
		return models.ConditionRefurbished
	case condition == "", soundsNew.MatchString(condition) && !soundsOpened.MatchString(condition):
		return models.ConditionNew
	}

	return models.ConditionUsed
}
