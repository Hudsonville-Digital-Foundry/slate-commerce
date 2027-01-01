package catalog

import (
	"testing"

	"go.laravel.com/db"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

func TestConditionOf(t *testing.T) {
	for value, want := range map[string]string{
		"New": "new", "new in box": "new", "Brand New": "new", "Sealed": "new", "Factory sealed": "new",
		"Like New": "used", "Good": "used", "Near Mint": "used", "PSA 10 (12345678)": "used", "New (open box)": "used", "Newish": "used",
		"Refurbished": "refurbished", "Certified refurbished": "refurbished",
	} {
		v := models.Variant{OptionValues: db.NewJSON([]string{"Foil", value})}
		p := models.Product{Options: db.NewJSON([]models.Option{{Name: "Finish"}, {Name: "condition"}})}

		if got := ConditionOf(p, v); got != want {
			t.Errorf("%q is %s, not %s", value, got, want)
		}

		if p.Condition = models.ConditionRefurbished; ConditionOf(p, v) != models.ConditionRefurbished {
			t.Errorf("%q counts for more than what staff chose", value)
		}
	}

	if got := ConditionOf(models.Product{}, models.Variant{}); got != models.ConditionNew {
		t.Errorf("a product without a condition is %s", got)
	}
}
