package storefront

import (
	"fmt"
	"net/http"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	settings "github.com/hudsonville-digital-foundry/slate-commerce/modules/rewards"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

type rewardsAnswer struct {
	Points   int64          `json:"points"`
	Currency string         `json:"currency"`
	Rewards  []reward       `json:"rewards"`
	Changes  []pointsChange `json:"changes"`
}

type reward struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Points int64  `json:"points"`
	Amount int64  `json:"amount"`
}

type pointsChange struct {
	Points     int64     `json:"points"`
	Note       string    `json:"note"`
	HappenedAt time.Time `json:"happened_at"`
}

func ShowRewards(r *web.Request) *web.Response {
	return withRewards(r, func(models.Customer) error { return nil })
}

// withRewards answers with the customer's points as they are after a change.
func withRewards(r *web.Request, change func(customer models.Customer) error) *web.Response {
	return signedIn(r, func(customer models.Customer) *web.Response {
		on, err := module.Enabled(r, settings.ID)
		if err != nil {
			return web.Fail(err)
		}
		if !on {
			return web.Abortf(http.StatusNotFound, "This store has no rewards.")
		}

		if err := change(customer); err != nil {
			return problems.Fail(err)
		}

		if customer, err = model.Find[models.Customer](r, customer.ID); err != nil {
			return web.Fail(err)
		}

		available, err := rewards.Available(r)
		if err != nil {
			return web.Fail(err)
		}

		entries, err := rewards.Entries(r, customer.ID)
		if err != nil {
			return web.Fail(err)
		}

		answer := rewardsAnswer{Points: customer.Points, Currency: store.From(r).Currency, Rewards: []reward{}, Changes: []pointsChange{}}
		for _, a := range available {
			answer.Rewards = append(answer.Rewards, reward{a.ID, a.Name, a.Points, a.Amount})
		}
		for _, e := range entries {
			// What staff write is for staff...
			note := e.Note
			if e.Kind == models.PointsAdjusted {
				note = "Changed by the store"
			}
			answer.Changes = append(answer.Changes, pointsChange{e.Points, note, e.HappenedAt})
		}

		return web.JSON(answer)
	})
}

type redemptionForm struct {
	RewardID int64  `json:"reward_id"`
	Key      string `json:"key"`
}

func (f *redemptionForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.RewardID, rule.Required), rule.Field(&f.Key, rule.Required, rule.Max(100)))
}

// StoreRedemption turns points into store credit. Staff give the other rewards
// in person.
func StoreRedemption(r *web.Request) *web.Response {
	return withRewards(r, func(customer models.Customer) error {
		f, err := r.Validate[redemptionForm]()
		if err != nil {
			return err
		}

		return rewards.Redeem(r, rewards.Redemption{
			CustomerID: customer.ID, RewardID: f.RewardID, AsCredit: true, Key: fmt.Sprintf("customer:%d:%s", customer.ID, f.Key),
		})
	})
}
