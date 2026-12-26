package module

import (
	"context"
	"errors"
	"slices"
)

// Industry is a kind of store that has a use for a module.
type Industry string

const (
	// Core modules are useful to any store.
	Core       Industry = "core"
	Games      Industry = "games"
	Secondhand Industry = "secondhand"
	Repairs    Industry = "repairs"
	Printing   Industry = "printing"
	Wholesale  Industry = "wholesale"
)

// IndustryTab describes an industry to staff.
type IndustryTab struct {
	ID          Industry `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
}

// Industries lists the tabs of the Modules page in their order.
var Industries = []IndustryTab{
	{Core, "Core", "Payments, tax, shipping, and other things that any store can use."},
	{Games, "Game stores", "For shops that sell games and trading cards, take trade-ins, and host game nights."},
	{Secondhand, "Secondhand", "For shops that buy from their customers, or sell things for them."},
	{Repairs, "Repair shops", "For shops that fix what people bring in."},
	{Printing, "3D printing", "For shops that print what they sell."},
	{Wholesale, "Wholesale", "For selling to other businesses at their own prices."},
}

// FindIndustry looks up a tab by its ID.
func FindIndustry(id Industry) (IndustryTab, bool) {
	i := slices.IndexFunc(Industries, func(tab IndustryTab) bool { return tab.ID == id })
	if i < 0 {
		return IndustryTab{}, false
	}

	return Industries[i], true
}

// In reports whether a module belongs to an industry.
func (i Info) In(industry Industry) bool {
	if len(i.Industries) == 0 {
		return industry == Core
	}

	return slices.Contains(i.Industries, industry)
}

// SwitchOn switches a module on with the settings that it has. It does nothing
// when the module is on already.
func (r *Registry) SwitchOn(ctx context.Context, id string) error {
	on, err := Enabled(ctx, id)
	if err != nil || on {
		return err
	}

	return r.Configure(ctx, id, true, nil)
}

// SwitchOnIndustry switches on every module of an industry. It returns the
// names of those that it switched on, and of those that need someone to fill in
// or correct their settings first.
func (r *Registry) SwitchOnIndustry(ctx context.Context, industry Industry) (switched, waiting []string, err error) {
	on, err := enabledModules(ctx)
	if err != nil {
		return nil, nil, err
	}

	for _, m := range r.modules {
		info := m.Info()
		if on[info.ID] || !info.In(industry) || r.Connects(info.ID) {
			continue
		}

		err := r.Configure(ctx, info.ID, true, nil)
		if _, wrong := errors.AsType[*Problem](err); wrong {
			waiting = append(waiting, info.Name)
			continue
		}
		if err != nil {
			return switched, waiting, err
		}

		switched = append(switched, info.Name)
	}

	return switched, waiting, nil
}
