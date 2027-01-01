package catalog

import (
	"context"
	"fmt"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Used is something second-hand that came in over the counter.
type Used struct {
	Title       string
	ProductType string
	Condition   string
	Price       int64
	// Ref tells it apart from others with the same title. It becomes the SKU.
	Ref string
}

// AddUsed makes a draft product, so that staff can add pictures before it is
// for sale, and returns its only variant.
func AddUsed(ctx context.Context, used Used) (int64, error) {
	product := Product{
		Title: used.Title, ProductType: used.ProductType, Condition: new(""), Status: models.ProductDraft, Handle: fmt.Sprintf("%s %s", used.Title, used.Ref),
	}
	variant := Variant{SKU: used.Ref, Price: used.Price, TrackInventory: true, RequiresShipping: true, Taxable: true}

	if used.Condition != "" {
		product.Options, variant.OptionValues = []string{models.ConditionOption}, []string{used.Condition}
	} else {
		product.Condition = new(models.ConditionUsed)
	}
	product.Variants = []Variant{variant}

	saved, err := Save(ctx, product)
	if err != nil {
		return 0, err
	}

	return models.Kept[models.Variant]().WhereEq("product_id", saved.ID).Value[int64](ctx, "id")
}
