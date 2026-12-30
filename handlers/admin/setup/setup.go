// Package setup walks whoever sets up a new store through what it needs, one
// page at a time. The forms on those pages are the same as in the rest of the
// admin, and save to the same places.
package setup

import (
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	adminbackups "github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/backups"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/email"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/modules"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/settings"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/stores"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/admin/taxes"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/readiness"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

const (
	path = "/admin/setup"
	// kinds asks what the store sells. A store can be ready without an answer.
	kinds  = "kinds"
	finish = "finish"
)

// theirs are the steps that whoever is signed in can do something about, and
// whether nothing is open anymore, for them or anyone else.
func theirs(r *web.Request) ([]readiness.Step, bool, error) {
	steps, err := readiness.Steps(r)
	ready := !slices.ContainsFunc(steps, open)

	return slices.DeleteFunc(steps, func(s readiness.Step) bool { return !s.Mine }), ready, err
}

func open(s readiness.Step) bool { return !s.Done && !s.Waived }

// Index goes to where someone left off.
func Index(r *web.Request) *web.Response {
	steps, _, err := theirs(r)
	if err != nil {
		return web.Fail(err)
	}

	first := slices.IndexFunc(steps, open)
	untouched := !slices.ContainsFunc(steps, func(s readiness.Step) bool { return !open(s) })

	switch {
	case untouched && access.From(r).Can(access.ManageModules):
		return web.Redirect(path + "/" + kinds)
	case first >= 0:
		return web.Redirect(path + "/" + steps[first].ID)
	default:
		return web.Redirect(path + "/" + finish)
	}
}

func Show(r *web.Request) *web.Response {
	steps, ready, err := theirs(r)
	if err != nil {
		return web.Fail(err)
	}

	step := r.PathValue("step")
	switches := access.From(r).Can(access.ManageModules)

	known := step == finish || step == kinds && switches ||
		slices.ContainsFunc(steps, func(s readiness.Step) bool { return s.ID == step })
	if !known {
		return web.Abort(http.StatusNotFound)
	}

	props, err := propsOf(r, step)
	if err != nil {
		return web.Fail(err)
	}
	props["step"], props["steps"], props["asks_kinds"], props["ready"] = step, steps, switches, ready

	return inertia.Render("Admin/Setup", props)
}

// propsOf has what the form of a step needs.
func propsOf(r *web.Request, step string) (inertia.Props, error) {
	switch step {
	case kinds:
		return kindProps(r)
	case readiness.Details:
		first, err := stores.First(r)

		return inertia.Props{"first": first}, err
	case readiness.Email:
		return email.Sending(r)
	case readiness.Delivery:
		rates, err := settings.ShippingRates(r)

		return inertia.Props{"shipping_rates": rates}, err
	case readiness.Tax:
		props, err := taxes.Props(r)
		if err != nil || !access.From(r).Can(access.ManageModules) {
			return props, err
		}

		props["modules"], err = modules.Rows(r, func(m module.Info) bool { return module.From(r).WorksOutTax(m.ID) })

		return props, err
	case readiness.Payments, readiness.Live:
		rows, err := modules.Rows(r, func(m module.Info) bool { return module.From(r).TakesPayments(m.ID) })
		if err != nil {
			return nil, err
		}

		testing, err := module.From(r).TestPayments(r)
		if err != nil {
			return nil, err
		}

		testTax, err := module.From(r).TestTax(r)
		if err != nil {
			return nil, err
		}

		providers, err := modules.Rows(r, func(m module.Info) bool { return testTax != "" && m.Name == testTax })

		return inertia.Props{"modules": rows, "test_payments": testing, "test_tax": providers}, err
	case readiness.Backups:
		return adminbackups.Props(r)
	case readiness.TestOrder:
		return orderProps(r)
	}

	return inertia.Props{}, nil
}

type kind struct {
	module.IndustryTab
	// On says that at least one of its modules is.
	On bool `json:"on"`
}

func kindProps(r *web.Request) (inertia.Props, error) {
	rows, err := modules.Rows(r, func(module.Info) bool { return true })

	choices := []kind{}
	for _, industry := range module.Industries {
		if industry.ID == module.Core {
			continue
		}

		choices = append(choices, kind{industry, slices.ContainsFunc(rows, func(row modules.Row) bool { return row.Enabled && row.In(industry.ID) })})
	}

	return inertia.Props{"kinds": choices}, err
}

// orderProps finds the last order from the store's own checkout.
func orderProps(r *web.Request) (inertia.Props, error) {
	orders, err := model.Query[models.Order]().WhereEq("store_id", store.Managed(r).ID).WhereEq("source", models.SourceOnline).
		OrderByDesc("id").Limit(1).Get(r)
	if err != nil || len(orders) == 0 {
		return inertia.Props{"order": nil}, err
	}

	return inertia.Props{"order": map[string]any{
		"id": orders[0].ID, "number": orders[0].Number, "payment_status": orders[0].PaymentStatus,
	}}, nil
}

type kindForm struct {
	Kinds []module.Industry `json:"kinds"`
}

// StoreKinds switches on what the chosen kinds of stores have a use for.
func StoreKinds(r *web.Request) *web.Response {
	f, err := r.Validate[kindForm]()
	if err != nil {
		return web.Fail(err)
	}

	switched, waiting := []string{}, []string{}
	for _, id := range f.Kinds {
		industry, known := module.FindIndustry(id)
		if !known || id == module.Core {
			return web.Invalid("kinds", "Choose from the list.")
		}

		on, wait, err := module.From(r).SwitchOnIndustry(r, industry.ID)
		if err != nil {
			return web.Fail(err)
		}

		switched = append(switched, on...)
		for _, name := range wait {
			if !slices.Contains(waiting, name) {
				waiting = append(waiting, name)
			}
		}
	}

	steps, _, err := theirs(r)
	if err != nil {
		return web.Fail(err)
	}

	next := finish
	if len(steps) > 0 {
		next = steps[0].ID
	}

	message := []string{}
	if len(switched) > 0 {
		message = append(message, "Switched on "+modules.List(switched)+".")
	}
	if len(waiting) > 0 {
		message = append(message, "You'll find "+modules.List(waiting)+" under Modules, for when you want to set that up.")
	}
	if len(message) == 0 {
		return web.Redirect(path + "/" + next)
	}

	return respond.Moved(r, nil, path+"/"+next, strings.Join(message, " "))
}

// StoreWaiver stops waiting for a step.
func StoreWaiver(r *web.Request) *web.Response {
	return change(r, func(step string) error { return readiness.Waive(r, step, models.CurrentUser(r).ID) })
}

// DestroyWaiver waits for a step again.
func DestroyWaiver(r *web.Request) *web.Response {
	return change(r, func(step string) error { return readiness.Unwaive(r, step) })
}

func change(r *web.Request, save func(step string) error) *web.Response {
	steps, _, err := theirs(r)
	if err != nil {
		return web.Fail(err)
	}

	step := r.PathValue("step")
	if !slices.ContainsFunc(steps, func(s readiness.Step) bool { return s.ID == step }) {
		return web.Abort(http.StatusNotFound)
	}

	if err := save(step); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}
