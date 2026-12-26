package reports

import "github.com/hudsonville-digital-foundry/slate-commerce/models"

// Permission is something that staff may be allowed.
type Permission string

const (
	viewOrders    Permission = "orders.view"
	viewProducts  Permission = "products.view"
	viewInventory Permission = "inventory.view"
	viewCustomers Permission = "customers.view"
	viewDiscounts Permission = "discounts.view"
	viewSales     Permission = "sales.view"
	Manage        Permission = "reports.manage"
)

// Viewer is who looks at a report, or gets it by email.
type Viewer struct {
	UserID int64
	Can    func(Permission) bool
	// Stores are the only ones that they may see, or nil for all.
	Stores []int64
}

func (v Viewer) may(needs Permission) bool { return needs == "" || v.Can(needs) }

// ViewerOf says what a member of staff may see.
func ViewerOf(user models.User) Viewer {
	return Viewer{UserID: user.ID, Can: func(p Permission) bool {
		switch p {
		case viewOrders, viewInventory, viewSales:
			return true
		}

		return user.Role != models.RoleFulfillment
	}}
}
