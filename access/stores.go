package access

import (
	"slices"
	"strconv"
	"strings"
)

// keepTo limits someone to some stores. What is about every store at once is out
// of their reach then.
func (a *Access) keepTo(stores []int64) {
	a.stores = append([]int64{}, stores...)
	for info := range All() {
		if info.EveryStore {
			delete(a.granted, info.ID)
		}
	}
}

// Stores returns the IDs of the only stores that someone works on, or nil when
// they work on all of them.
func (a *Access) Stores() []int64 { return a.stores }

// InStore reports whether someone works on a store.
func (a *Access) InStore(id int64) bool { return a.stores == nil || slices.Contains(a.stores, id) }

// Within is a condition for the store_id of a record: one of the stores that
// someone works on, and the chosen one unless that is 0.
func (a *Access) Within(chosen int64) string {
	switch {
	case chosen != 0 && a.InStore(chosen):
		return "store_id = " + strconv.FormatInt(chosen, 10)
	case chosen != 0 || a.stores != nil && len(a.stores) == 0:
		return "false"
	case a.stores == nil:
		return "true"
	}

	ids := make([]string, len(a.stores))
	for i, id := range a.stores {
		ids[i] = strconv.FormatInt(id, 10)
	}

	return "store_id in (" + strings.Join(ids, ", ") + ")"
}
