// Package readiness knows what a store still needs before it can open. Home
// lists it, and the guided setup goes through it.
package readiness

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/sites"
	"github.com/hudsonville-digital-foundry/slate-commerce/backups"
	"github.com/hudsonville-digital-foundry/slate-commerce/mailers"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	Details   = "store"
	Email     = "email"
	Products  = "products"
	Delivery  = "delivery"
	Tax       = "tax"
	Payments  = "payments"
	Site      = "site"
	TestOrder = "order"
	Live      = "live"
	Backups   = "backups"
)

// Step is one thing that a store needs. resources/js/lib/setup.ts has its words.
type Step struct {
	ID string `json:"id"`
	// Done says that Slate can see it's taken care of.
	Done bool `json:"done"`
	// Waived says that someone told Slate not to wait for it, because they did it
	// where Slate can't see it, or because this store doesn't need it.
	Waived bool `json:"waived"`
	// Mine says that whoever is signed in may do it.
	Mine bool `json:"mine"`
}

type check struct {
	id    string
	needs access.Permission
	// applies is nil for what every store needs.
	applies func(*store.Store) bool
	done    func(context.Context) (bool, error)
}

var checks = []check{
	{Details, access.ManageStores, isFirst, detailsSaved},
	{Email, access.ManageEmail, nil, sendsEmail},
	{Products, access.EditProducts, nil, sellsSomething},
	{Delivery, access.ManageSettings, nil, delivers},
	{Tax, access.ManageSettings, nil, taxes},
	{Payments, access.ManageModules, nil, takesPayments},
	{Site, access.PublishSite, nil, hasSite},
	{TestOrder, access.ViewOrders, nil, wasPaid},
	{Live, access.ManageModules, inProduction, takesMoney},
	{Backups, access.ManageSystem, nil, backedUp},
}

// Permissions are those that let someone do a part of the setup. Seeing orders
// isn't one, because the people who only pack them have nothing to set up.
func Permissions() []access.Permission {
	permissions := []access.Permission{}
	for _, c := range checks {
		if c.needs != access.ViewOrders {
			permissions = append(permissions, c.needs)
		}
	}

	return permissions
}

// Steps goes through everything that the store staff are working on needs.
func Steps(ctx context.Context) ([]Step, error) {
	ctx = store.Managing(ctx)
	s, may := store.From(ctx), access.From(ctx)

	waived, err := waivedSteps(ctx)
	if err != nil {
		return nil, err
	}

	steps := []Step{}
	for _, c := range checks {
		if c.applies != nil && !c.applies(s) {
			continue
		}

		step := Step{ID: c.id, Waived: waived[c.id], Mine: may.Can(c.needs)}
		if step.Done, err = c.done(ctx); err != nil {
			return nil, err
		}
		steps = append(steps, step)
	}

	return steps, nil
}

// Waive stops waiting for a step in the store that staff are working on.
func Waive(ctx context.Context, step string, userID int64) error {
	_, err := db.Exec(ctx, `insert into setup_waivers (store_id, step, user_id, created_at, updated_at) values (?, ?, ?, now(), now())
		on conflict (store_id, step) do nothing`, store.Managed(ctx).ID, step, userID)

	return err
}

// Unwaive waits for a step again.
func Unwaive(ctx context.Context, step string) error {
	_, err := model.Query[models.SetupWaiver]().WhereEq("store_id", store.Managed(ctx).ID).WhereEq("step", step).Delete(ctx)

	return err
}

func waivedSteps(ctx context.Context) (map[string]bool, error) {
	waivers, err := model.Query[models.SetupWaiver]().WhereEq("store_id", store.From(ctx).ID).Get(ctx)

	waived := map[string]bool{}
	for _, waiver := range waivers {
		waived[waiver.Step] = true
	}

	return waived, err
}

func isFirst(s *store.Store) bool { return s.ID == models.FirstStore }

func inProduction(s *store.Store) bool { return s.Production }

// detailsSaved is false while the installer's answers count, which nobody has
// looked at since.
func detailsSaved(ctx context.Context) (bool, error) {
	row, err := model.Find[models.Store](ctx, models.FirstStore)

	return row.Name != "", err
}

func sendsEmail(ctx context.Context) (bool, error) {
	account, err := mailers.Main(ctx)

	return account.Service != "log", err
}

func sellsSomething(ctx context.Context) (bool, error) {
	return models.OnSale(store.From(ctx).ID).Exists(ctx)
}

func delivers(ctx context.Context) (bool, error) {
	return model.Query[models.ShippingRate]().WhereEq("store_id", store.From(ctx).ID).WhereEq("active", true).Exists(ctx)
}

func taxes(ctx context.Context) (bool, error) {
	service, _, err := module.From(ctx).Tax(ctx)
	if err != nil || service != nil {
		return service != nil, err
	}

	return model.Query[models.TaxRate]().Exists(ctx)
}

func takesPayments(ctx context.Context) (bool, error) {
	options, err := module.From(ctx).Payments(ctx)

	return len(options) > 0, err
}

func hasSite(ctx context.Context) (bool, error) {
	// Slate has no release of a storefront that something else shows.
	if s := store.From(ctx); s.SiteURL != s.URL || s.SiteServer != nil {
		return true, nil
	}

	live, err := sites.Live(ctx, store.From(ctx).ID)

	return live != nil, err
}

func wasPaid(ctx context.Context) (bool, error) {
	return model.Query[models.Order]().WhereEq("store_id", store.From(ctx).ID).WhereEq("source", models.SourceOnline).
		WhereIn("payment_status", []string{models.PaymentPaid, models.PaymentPartiallyRefunded, models.PaymentRefunded}).Exists(ctx)
}

func takesMoney(ctx context.Context) (bool, error) {
	if ready, err := takesPayments(ctx); err != nil || !ready {
		return false, err
	}

	testing, err := module.From(ctx).TestPayments(ctx)
	if err != nil || len(testing) > 0 {
		return false, err
	}

	testTax, err := module.From(ctx).TestTax(ctx)

	return testTax == "", err
}

// backedUp waits for a backup that arrived somewhere else, because settings
// alone don't bring a store back.
func backedUp(ctx context.Context) (bool, error) {
	settings, err := backups.Load(ctx)
	if err != nil || !settings.Enabled {
		return false, err
	}

	state, err := backups.Look(ctx)

	return state.Safe, err
}
