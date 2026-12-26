package imports

import (
	"context"
	"errors"
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/access"
	"github.com/hudsonville-digital-foundry/slate-commerce/actions/importer"
	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/handlers/respond"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
	"github.com/hudsonville-digital-foundry/slate-commerce/syncing"
)

func Index(r *web.Request) *web.Response {
	found, err := model.Query[models.Import]().WhereRaw(access.From(r).Within(0)).OrderByDesc("id").Limit(20).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	connections, err := withCollections(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Import", inertia.Props{
		"imports": found, "kinds": importer.Kinds, "parts": importer.WooCommerceParts, "connections": connections,
	})
}

// withCollections finds the connections of the store that staff are working on
// whose system has collections to copy.
func withCollections(ctx context.Context) ([]models.SyncConnection, error) {
	found, err := model.Query[models.SyncConnection]().WhereEq("store_id", store.Managed(ctx).ID).OrderBy("name").Get(ctx)

	return slices.DeleteFunc(found, func(c models.SyncConnection) bool {
		_, err := reader(ctx, c)

		return err != nil
	}), err
}

var errNoCollections = errors.New("this system has no collections that Slate can copy")

func reader(ctx context.Context, c models.SyncConnection) (connector.CollectionReader, error) {
	client, err := syncing.Open(ctx, c)
	if err != nil {
		return nil, err
	}

	if found, ok := client.(connector.CollectionReader); ok {
		return found, nil
	}

	return nil, errNoCollections
}

type collectionsForm struct {
	ConnectionID int64 `json:"connection_id"`
}

func (f *collectionsForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.ConnectionID, rule.Required))
}

func StoreCollections(r *web.Request) *web.Response {
	f, err := r.Validate[collectionsForm]()
	if err != nil {
		return web.Fail(err)
	}

	ctx := store.Managing(r)

	connection, err := model.Query[models.SyncConnection]().WhereEq("store_id", store.From(ctx).ID).Find(ctx, f.ConnectionID)
	if err != nil {
		return web.Fail(err)
	}

	source, err := reader(ctx, connection)
	if err != nil {
		return web.Invalid("connection_id", err.Error())
	}

	// What the other system answered is worth reading, even when it's a refusal...
	if _, err := importer.RunCollections(ctx, connection, source); err != nil {
		return web.Invalid("connection_id", err.Error())
	}

	return respond.Saved(r, nil, "The collections are here. See below for what Slate couldn't copy.")
}

type form struct {
	Kind string      `json:"kind"`
	File *web.Upload `json:"file"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Kind, rule.Required, rule.In(importer.Kinds...)), rule.Field(&f.File, rule.Required))
}

func Store(r *web.Request) *web.Response {
	f, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}

	file, err := f.File.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer file.Close()

	_, err = importer.Run(store.Managing(r), f.Kind, f.File.Name, file)

	return respond.Saved(r, err, "Import finished. See below for what it did.")
}

type wooCommerceForm struct {
	Site   string   `json:"site"`
	Key    string   `json:"key"`
	Secret string   `json:"secret"`
	Parts  []string `json:"parts"`
}

func (f *wooCommerceForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Site, rule.Required, rule.Max(255)),
		rule.Field(&f.Key, rule.Required, rule.Max(255)),
		rule.Field(&f.Secret, rule.Required, rule.Max(255)),
		rule.Field(&f.Parts, rule.Required, rule.Each(rule.In(importer.WooCommerceParts...))),
	)
}

func StoreWooCommerce(r *web.Request) *web.Response {
	f, err := r.Validate[wooCommerceForm]()
	if err != nil {
		return web.Fail(err)
	}

	_, err = importer.Queue(store.Managing(r), importer.Source{Site: f.Site, Key: f.Key, Secret: f.Secret, Parts: f.Parts})

	return respond.Saved(r, err, "The import has started. You can leave this page.")
}
