// Package alerts knows which emails each member of staff wants about the store.
package alerts

import (
	"context"
	"slices"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
)

const (
	Orders       = "orders"
	LowStock     = "low_stock"
	Repairs      = "repairs"
	Applications = "applications"
	Sync         = "sync"
	Backups      = "backups"
)

// Kind is something that staff can get an email about.
type Kind struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Help string `json:"help"`

	topics []string
	// desk is the module that has to be on, or empty.
	desk string
	// needs is what someone has to be allowed to see.
	needs access.Permission
}

// Kinds lists everything that staff can choose.
var Kinds = []Kind{
	{ID: Orders, Name: "New orders", Help: "When someone orders online, or a colleague enters an order for them.", topics: []string{outbox.OrderPaid, outbox.OrderOwed}, needs: access.ViewOrders},
	{
		ID: LowStock, Name: "Low stock", Help: "When something drops to " + strconv.Itoa(models.LowStock) + " or fewer. Slate waits a little, so a busy moment is one email instead of twenty.",
		topics: []string{outbox.StockLow}, needs: access.ViewInventory,
	},
	{ID: Repairs, Name: "Repairs", Help: "When a colleague takes one in, and when a customer answers an estimate.", topics: []string{outbox.RepairReceived, outbox.RepairAnswered}, desk: "repairs", needs: access.ViewRepairs},
	{ID: Applications, Name: "Wholesale applications", Help: "When a business asks for an account.", topics: []string{outbox.ApplicationReceived}, desk: "wholesale", needs: access.ViewWholesale},
	{ID: Sync, Name: "Sync stopped", Help: "When a system you sync with hasn't worked for 15 minutes, or needs you to sign in again. You'll hear when it's back, too.", topics: []string{outbox.SyncStopped, outbox.SyncResumed}, needs: access.ViewSync},
	{ID: Backups, Name: "Backup problems", Help: "When a backup that was due isn't there, or couldn't be copied to its other places. You get one email, not one every night.", topics: []string{outbox.BackupFailed}, needs: access.ManageSystem},
}

// Topics are the events that alerts are about.
func Topics() (topics []string) {
	for _, kind := range Kinds {
		topics = append(topics, kind.topics...)
	}

	return topics
}

func about(topic string) (Kind, bool) {
	at := slices.IndexFunc(Kinds, func(k Kind) bool { return slices.Contains(k.topics, topic) })
	if at < 0 {
		return Kind{}, false
	}

	return Kinds[at], true
}

// Offered lists what someone can choose from.
func Offered(ctx context.Context, user models.User) ([]Kind, error) {
	may, err := access.Of(ctx, user)
	if err != nil {
		return nil, err
	}

	var offered []Kind

	for _, kind := range Kinds {
		if kind.desk != "" {
			on, err := module.Enabled(ctx, kind.desk)
			if err != nil {
				return nil, err
			}
			if !on {
				continue
			}
		}

		if may.Can(kind.needs) {
			offered = append(offered, kind)
		}
	}

	return offered, nil
}

// Chosen lists the kinds that someone wants. Until they choose, owners hear
// about new orders, stopped syncs, and backup problems, and nobody else gets anything.
func Chosen(user models.User) []string {
	switch {
	case user.Alerts != nil:
		return user.Alerts.V
	case user.Role == models.RoleOwner:
		return []string{Orders, Sync, Backups}
	}

	return []string{}
}

// Wants reports whether someone gets an email about an event. Those who haven't
// accepted their invitation yet don't.
func Wants(ctx context.Context, user models.User, topic string) (bool, error) {
	kind, known := about(topic)
	if !known || user.InvitedAt != nil || !slices.Contains(Chosen(user), kind.ID) {
		return false, nil
	}

	may, err := access.Of(ctx, user)

	return err == nil && may.Can(kind.needs), err
}

// Choose saves which alerts someone wants. What they weren't offered, because its
// module is off, stays as it was.
func Choose(ctx context.Context, user models.User, wanted []string) error {
	offered, err := Offered(ctx, user)
	if err != nil {
		return err
	}

	chosen, before := []string{}, Chosen(user)
	for _, kind := range Kinds {
		from := before
		if slices.ContainsFunc(offered, func(k Kind) bool { return k.ID == kind.ID }) {
			from = wanted
		}

		if slices.Contains(from, kind.ID) {
			chosen = append(chosen, kind.ID)
		}
	}

	return model.Update(ctx, &user, db.Values{"alerts": db.NewJSON(chosen)})
}

// Listening names everyone who wants an email about an event, by their ID. Each
// gets a delivery of their own, so one bad address holds up nobody else.
func Listening(ctx context.Context, topic string) ([]string, error) {
	if _, known := about(topic); !known {
		return nil, nil
	}

	users, err := model.Query[models.User]().OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}

	var names []string
	for _, user := range users {
		wants, err := Wants(ctx, user, topic)
		if err != nil {
			return nil, err
		}
		if wants {
			names = append(names, strconv.FormatInt(user.ID, 10))
		}
	}

	return names, nil
}
