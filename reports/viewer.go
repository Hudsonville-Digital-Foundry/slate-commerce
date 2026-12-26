package reports

import (
	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Viewer is who looks at a report, or gets it by email.
type Viewer struct {
	UserID int64
	Can    func(...access.Permission) bool
	// Stores are the only ones that they may see, or nil for all.
	Stores []int64
}

func (v Viewer) may(needs access.Permission) bool { return needs == "" || v.Can(needs) }

// ViewerOf says what a member of staff may see.
func ViewerOf(user models.User, may *access.Access) Viewer {
	return Viewer{UserID: user.ID, Can: may.Can, Stores: may.Stores()}
}
