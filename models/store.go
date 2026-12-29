package models

import (
	"time"

	"go.laravel.com/model"
)

// FirstStore is the store that every installation starts with. Whatever doesn't
// name a store is its.
const FirstStore int64 = 1

// Store is one of the stores that an installation runs. The first one has no URL
// or Email, because those are the installation's own. Its other fields are empty
// until staff change them, and the environment has them until then. Package store
// has the settings of any store.
type Store struct {
	model.Model

	ID   int64  `json:"id"`
	Name string `json:"name"`
	// URL is where Slate answers for the store, without a trailing slash.
	URL *string `json:"url"`
	// SiteURL is where shoppers browse, if Slate doesn't host that.
	SiteURL string `json:"site_url"`
	// Email is what the store's emails come from, and ReplyTo where answers go.
	Email   string `json:"email"`
	ReplyTo string `json:"reply_to"`
	// PriceListID is what everyone pays there, except business accounts with a
	// list of their own. Without it, products have their usual price.
	PriceListID *int64 `json:"price_list_id"`
	// StaffNeedSecondStep says that nobody works in the admin with only a
	// password. It only counts on the first store, for the staff of all of them.
	StaffNeedSecondStep bool      `json:"-"`
	CreatedAt           time.Time `json:"-"`
	UpdatedAt           time.Time `json:"-"`
}

// SoldIn leaves out products that a store doesn't sell.
func SoldIn(storeID int64) func(q *model.Builder[Product]) *model.Builder[Product] {
	return func(q *model.Builder[Product]) *model.Builder[Product] {
		return q.WhereRaw(SoldInSQL("products.id"), storeID, storeID)
	}
}

// SoldInSQL is a condition that a store sells the product with an ID. It takes
// the store twice.
func SoldInSQL(productID string) string {
	return `(exists (select 1 from product_store s where s.product_id = ` + productID + ` and s.store_id = ?)
		or ? = 1 and not exists (select 1 from product_store s where s.product_id = ` + productID + `))`
}

// OnSale finds the products that shoppers of a store can see.
func OnSale(storeID int64) *model.Builder[Product] {
	return Kept[Product]().WhereEq("status", ProductActive).Scope(SoldIn(storeID))
}

// SetupWaiver is a step of a store's setup that Slate doesn't wait for, because
// someone said that it's taken care of. Package readiness has the steps.
type SetupWaiver struct {
	model.Model

	ID        int64
	StoreID   int64
	Step      string
	UserID    *int64
	CreatedAt time.Time
	UpdatedAt time.Time
}
