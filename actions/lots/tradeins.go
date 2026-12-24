package lots

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/singles"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// CardsOf returns what a trade-in brought in singles.
func CardsOf(ctx context.Context, tradeInID int64) ([]models.TradeInItem, error) {
	items, err := model.Query[models.TradeInItem]().WhereEq("trade_in_id", tradeInID).OrderBy("position").Get(ctx)
	if err != nil {
		return nil, err
	}

	ids := []int64{}
	for _, item := range items {
		if item.VariantID != nil {
			ids = append(ids, *item.VariantID)
		}
	}

	known, err := singles.Kept().WhereIn("variant_id", ids).Pluck[int64](ctx, "variant_id")
	if err != nil {
		return nil, err
	}

	isCard := map[int64]bool{}
	for _, id := range known {
		isCard[id] = true
	}

	cards := []models.TradeInItem{}
	for _, item := range items {
		if item.VariantID != nil && isCard[*item.VariantID] {
			cards = append(cards, item)
		}
	}

	return cards, nil
}

// PutTradeIn puts the cards that a customer traded in in a lot, or in a new one
// when lotID is 0, and adds what the store paid for them to its cost. It returns
// how many the store sold already.
func PutTradeIn(ctx context.Context, lotID, tradeInID int64, userID *int64) (models.Lot, int64, error) {
	var lot models.Lot
	sold := int64(0)

	err := db.Transaction(ctx, func(ctx context.Context) error {
		tradeIn, err := model.Query[models.TradeIn]().LockForUpdate().Find(ctx, tradeInID)
		if err != nil {
			return err
		}
		if tradeIn.Status != models.TradeInAccepted {
			return &Problem{"lot_id", "The customer hasn't accepted this offer."}
		}
		if tradeIn.LotID != nil {
			return &Problem{"lot_id", "These cards are in a lot already."}
		}

		cards, err := CardsOf(ctx, tradeInID)
		if err != nil {
			return err
		}
		if len(cards) == 0 {
			return &Problem{"lot_id", "This trade-in has no singles."}
		}

		if lotID == 0 {
			created := models.Lot{StoreID: tradeIn.StoreID, Name: "Trade-in " + tradeIn.Number, Percent: 100}
			if err := Save(ctx, &created); err != nil {
				return err
			}
			lotID = created.ID
		}

		return change(ctx, lotID, func(ctx context.Context, found models.Lot) error {
			lot = found
			cost, taken := lot.Cost, int64(0)

			for _, item := range cards {
				level, err := model.Query[models.InventoryLevel]().
					WhereEq("variant_id", *item.VariantID).WhereEq("location_id", tradeIn.LocationID).LockForUpdate().First(ctx)
				if err != nil && !db.IsNotFound(err) {
					return err
				}

				take := min(item.Quantity, max(level.Available(), 0))
				sold += item.Quantity - take
				if take == 0 {
					continue
				}

				c := models.LotCard{VariantID: *item.VariantID, LocationID: tradeIn.LocationID, Quantity: take, Bought: take}
				if err := add(ctx, lot, c, movement(c, lot, models.MovementReserved, 0, take, userID)); err != nil {
					return err
				}

				cost += item.Paid(tradeIn.Payout) * take
				taken += take
			}

			if taken == 0 {
				return &Problem{"lot_id", "None of these cards are in stock anymore."}
			}

			if err := model.Update(ctx, &tradeIn, db.Values{"lot_id": lot.ID}); err != nil {
				return err
			}

			return model.Update(ctx, &lot, db.Values{"cost": cost})
		})
	})

	return lot, sold, err
}
