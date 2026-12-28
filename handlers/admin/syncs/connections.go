package syncs

import (
	"context"
	"net/http"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/problems"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

const connectionsPath = "/admin/sync/connections/"

func page(c models.SyncConnection) string { return connectionsPath + strconv.FormatInt(c.ID, 10) }

func CreateConnection(r *web.Request) *web.Response {
	connected, err := model.Query[models.SyncConnection]().Exists(r)
	if err != nil {
		return web.Fail(err)
	}

	systems := module.From(r).Connectors()
	for i, info := range systems {
		systems[i] = info.At(store.First(r).URL)
	}

	return inertia.Render("Admin/Sync/Create", inertia.Props{"systems": systems, "first": !connected})
}

type connectionForm struct {
	Connector string            `json:"connector"`
	Name      string            `json:"name"`
	Settings  map[string]string `json:"settings"`
}

func StoreConnection(r *web.Request) *web.Response {
	f, err := r.JSON[connectionForm]()
	if err != nil {
		return web.Fail(err)
	}

	c, err := syncing.Connect(store.Managing(r), f.Connector, f.Name, f.Settings)

	return respond.Moved(r, err, page(c), "Connection added. Nothing changes there until you say so.")
}

func EditConnection(r *web.Request) *web.Response {
	c, err := model.FromRoute[models.SyncConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}

	info, _, ok := module.From(r).Connector(c.Connector)
	if !ok {
		return web.Abort(http.StatusNotFound)
	}

	rows, err := describe(r, c)
	if err != nil {
		return web.Fail(err)
	}

	locations, err := model.Query[models.SyncLocation]().WhereEq("sync_connection_id", c.ID).OrderBy("name").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	places, err := model.Query[models.SyncPlace]().OrderBy("name").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	values, stored := info.Visible(c.Settings.Value)

	return inertia.Render("Admin/Sync/Connection", inertia.Props{
		"connection": rows[0], "info": info.At(store.First(r).URL), "values": values, "stored": stored, "locations": locations, "places": places,
		"signs_in": signsIn(r, c), "adding": syncing.AddingTo(c), "kinds": inertia.Defer(func(ctx context.Context) (any, error) { return syncing.KindsOf(ctx) }),
	})
}

func signsIn(ctx context.Context, c models.SyncConnection) bool {
	client, err := syncing.Open(ctx, c)
	if err != nil {
		return false
	}

	_, ok := client.(connector.Authorizer)

	return ok
}

func UpdateConnection(r *web.Request) *web.Response {
	c, err := model.FromRoute[models.SyncConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[connectionForm]()
	if err != nil {
		return web.Fail(err)
	}

	_, err = syncing.Configure(r, c, f.Name, f.Settings)

	return respond.Saved(r, err, "Connection saved.")
}

func DestroyConnection(r *web.Request) *web.Response {
	c, err := model.FromRoute[models.SyncConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Moved(r, syncing.Remove(r, c), "/admin/sync", c.Name+" is disconnected. Everything in it stays as it is.")
}

type switches struct {
	Enabled *bool `json:"enabled"`
	Sends   *bool `json:"sends"`
	// Chosen limits sending to the products that staff chose.
	Chosen bool  `json:"chosen"`
	Orders *bool `json:"orders"`
}

// UpdateSwitches turns parts of a connection on or off.
func UpdateSwitches(r *web.Request) *web.Response {
	c, err := model.FromRoute[models.SyncConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[switches]()
	if err != nil {
		return web.Fail(err)
	}

	message := ""

	switch {
	case f.Enabled != nil:
		message = c.Name + " is paused."
		if *f.Enabled {
			message = c.Name + " is syncing again."
		}
		err = syncing.Pause(r, c, !*f.Enabled)
	case f.Sends != nil:
		message = "Slate only reads from " + c.Name + " now."
		if *f.Sends {
			message = "Slate has started to send changes to " + c.Name + "."
			if f.Chosen {
				message = "Slate has started to send the products you chose to " + c.Name + ". It leaves everything else there alone."
			}
		}
		err = syncing.Send(r, c, *f.Sends, f.Chosen)
	case f.Orders != nil:
		message = "Slate stops copying orders from " + c.Name + ". The ones it has stay."
		if *f.Orders {
			message = "Slate copies orders from " + c.Name + "."
		}
		err = syncing.CopyOrders(r, c, *f.Orders)
	}

	return respond.Saved(r, err, message)
}

// StoreApproval lets changes through that were held back.
func StoreApproval(r *web.Request) *web.Response {
	c, err := model.FromRoute[models.SyncConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, syncing.Approve(r, c), "Approved. The changes are on their way.")
}

type readForm struct {
	Everything bool `json:"everything"`
}

// StoreRead makes a connection look for changes now.
func StoreRead(r *web.Request) *web.Response {
	c, err := model.FromRoute[models.SyncConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[readForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, syncing.CheckNow(r, c, f.Everything), "Slate is checking "+c.Name+".")
}

type placesForm struct {
	Places []syncing.Place `json:"places"`
}

func UpdatePlaces(r *web.Request) *web.Response {
	c, err := model.FromRoute[models.SyncConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}

	f, err := r.JSON[placesForm]()
	if err != nil {
		return web.Fail(err)
	}

	return respond.Saved(r, syncing.SetPlaces(r, c, f.Places), "Locations saved. Slate reads the stock again before it sends any.")
}

// CreateSignIn sends the owner to the other system.
func CreateSignIn(r *web.Request) *web.Response {
	c, err := model.FromRoute[models.SyncConnection](r, "connection")
	if err != nil {
		return web.Fail(err)
	}

	address, err := syncing.StartSignIn(r, c)
	if err != nil {
		return problems.Fail(err)
	}

	return web.Redirect(address)
}

// StoreSignIn is where the other system sends the owner back to.
func StoreSignIn(r *web.Request) *web.Response {
	c, err := syncing.FinishSignIn(r, r.URL.Query())
	if err != nil {
		if c.ID == 0 {
			return web.Fail(err)
		}

		inertia.Flash(r, "problem", err.Error())

		return web.Redirect(page(c))
	}

	return respond.Moved(r, nil, page(c), "Signed in. Slate only reads from "+c.Name+" until you say otherwise.")
}
