package syncing

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/connector"
	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/module"
	"github.com/hudsonville-digital-foundry/slate-commerce/store"
)

// Problem is something about the setup that staff have to correct.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Configure saves what staff filled in about a connection, and creates it for
// the store that ctx is about when the ID is zero. An empty secret keeps the
// one that is stored.
func Configure(ctx context.Context, c models.SyncConnection, name string, values map[string]string) (models.SyncConnection, error) {
	info, found, ok := module.From(ctx).Connector(c.Connector)
	if !ok {
		return c, &Problem{"connector", "Choose what to connect."}
	}

	if c.ID == 0 && found.Traits().Single {
		exists, err := model.Query[models.SyncConnection]().WhereEq("connector", c.Connector).Exists(ctx)
		if err != nil {
			return c, err
		}
		if exists {
			return c, &Problem{"connector", info.Name + " is connected already."}
		}
	}

	settings, err := info.Fill(c.Settings.Value, values)
	if problem, ok := errors.AsType[*module.Problem](err); ok {
		return c, &Problem{"settings." + problem.Key, problem.Message}
	}

	changed, before := !maps.Equal(settings, c.Settings.Value), c.Name
	reprices := found.Traits().Lists && !connector.SamePrices(settings, c.Settings.Value)

	c.Settings = crypt.NewEncrypted(settings)
	c.Name = cmp.Or(strings.TrimSpace(name), c.Name, info.Name)
	c.DueAt = date.Now(ctx)

	created := c.ID == 0
	if created {
		c.StoreID = models.FirstStore
		if c.Connector != SlateConnector {
			c.StoreID = store.From(ctx).ID
		}
		c.Secrets, c.CopiesOrders = crypt.NewEncrypted(map[string]string{}), true
		c.AddsLive = c.Connector != SlateConnector
		// Nothing is sent to a marketplace before someone lists it, which is
		// allowance enough...
		c.Sends = found.Traits().Lists
		if err := model.Create(ctx, &c); err != nil {
			return c, err
		}
	}

	client, err := Open(ctx, c)
	if err != nil {
		return c, err
	}

	if _, signsIn := client.(connector.Authorizer); signsIn && c.Account == "" {
		return c, model.Save(ctx, &c)
	}

	if err := verify(ctx, &c, client); err != nil {
		if created {
			return c, errors.Join(err, model.Delete(ctx, &c))
		}

		return c, err
	}

	if changed {
		// A setting can change what the fields hold, so everything is read
		// again...
		c.FullReadAt, c.FullReadStartedAt = nil, nil
	}

	c.Failures, c.LastError, c.Enabled = 0, "", true

	// The client may have stored a token while it was checked...
	stored, err := model.Find[models.SyncConnection](ctx, c.ID)
	if err != nil {
		return c, err
	}
	c.Secrets = stored.Secrets

	if c.Name != before {
		if _, err := model.Query[models.Order]().WhereEq("sync_connection_id", c.ID).Update(ctx, db.Values{"origin": c.Name}); err != nil {
			return c, err
		}
	}

	if err := model.Save(ctx, &c); err != nil || !reprices {
		return c, err
	}

	return c, reprice(ctx, c.ID)
}

// reprice sends the prices of everything that is listed on a marketplace again.
func reprice(ctx context.Context, connectionID int64) error {
	ids, err := model.Query[models.SyncRecord]().WhereEq("sync_connection_id", connectionID).WhereNotNull("sync_variant_id").WhereEq("missing", false).
		Distinct().Pluck[int64](ctx, "sync_product_id")
	if err != nil {
		return err
	}

	return changing(ctx, nil, func(ctx context.Context, e *engine) error {
		for _, id := range ids {
			f, err := e.family(ctx, id)
			if err != nil {
				if err := ignoreMissing(err); err != nil {
					return err
				}

				continue
			}

			for _, r := range f.records {
				if r.SyncConnectionID == connectionID && r.SyncVariantID != nil {
					delete(r.Agreed.V, connector.Price)
				}
			}

			f.settle()

			if err := f.save(ctx); err != nil {
				return err
			}
		}

		return nil
	})
}

// Connect adds a connection. With the first one, Slate's own catalog joins in
// as the source of truth for everything it has, so that it becomes the one
// place where a store is kept. Every other system is only read until someone
// allows more.
func Connect(ctx context.Context, connectorID, name string, values map[string]string) (models.SyncConnection, error) {
	connected, err := model.Query[models.SyncConnection]().Exists(ctx)
	if err != nil {
		return models.SyncConnection{}, err
	}

	c, err := Configure(ctx, models.SyncConnection{Connector: connectorID}, name, values)
	if err != nil || connected {
		return c, err
	}

	slate := c
	if connectorID != SlateConnector {
		if slate, err = Configure(ctx, models.SyncConnection{Connector: SlateConnector}, "", nil); err != nil {
			return c, err
		}
	}

	_, found, _ := module.From(ctx).Connector(SlateConnector)

	var rules []Rule
	for _, field := range found.Traits().Reads {
		rules = append(rules, Rule{Field: field, Mode: models.SyncTwoWays, ConnectionID: &slate.ID})
	}

	if err := SetRules(ctx, rules); err != nil {
		return c, err
	}

	// Changed rules stop everything from being sent...
	if err := change(ctx, c.ID, db.Values{"sends": c.Sends}); err != nil {
		return c, err
	}

	return c, change(ctx, slate.ID, db.Values{"sends": true, "creates": true})
}

// verify makes sure that an account can be reached, and that it is the one it
// was before.
func verify(ctx context.Context, c *models.SyncConnection, client connector.Client) error {
	profile, err := client.Check(ctx)
	if err != nil {
		return &Problem{"settings", "These settings don't work: " + explain(err)}
	}

	if ours := store.First(ctx).Currency; profile.Currency != "" && profile.Currency != ours {
		return &Problem{"settings", fmt.Sprintf("%s sells in %s, but this store sells in %s.", profile.Name, profile.Currency, ours)}
	}

	if c.Account != "" && profile.ID != c.Account {
		return &Problem{"settings", "This is another account than before. Add it as a new connection instead."}
	}

	taken, err := model.Query[models.SyncConnection]().WhereEq("connector", c.Connector).WhereEq("account", profile.ID).WhereNe("id", c.ID).Exists(ctx)
	if err != nil {
		return err
	}
	if taken {
		return &Problem{"settings", profile.Name + " is connected already."}
	}

	c.Account = profile.ID

	return nil
}

const signInState = "sign_in_state"

func redirect(ctx context.Context) string { return store.First(ctx).URL + "/admin/sync/authorized" }

// StartSignIn returns the address where the owner lets Slate into an account.
func StartSignIn(ctx context.Context, c models.SyncConnection) (string, error) {
	state, verifier := rand.Text(), rand.Text()+rand.Text()

	// The address holds a hash of the verifier...
	secrets := maps.Clone(c.Secrets.Value)
	if secrets == nil {
		secrets = map[string]string{}
	}
	secrets[connector.SignInVerifier] = verifier
	c.Secrets = crypt.NewEncrypted(secrets)

	client, err := Open(ctx, c)
	if err != nil {
		return "", err
	}

	authorizer, ok := client.(connector.Authorizer)
	if !ok {
		return "", &Problem{"settings", c.Name + " needs no sign-in."}
	}

	err = changeSecrets(ctx, c.ID, func(_ context.Context, secrets map[string]string) error {
		secrets[signInState], secrets[connector.SignInVerifier] = state, verifier

		return nil
	})

	return authorizer.AuthorizeURL(redirect(ctx), strconv.FormatInt(c.ID, 10)+"."+state), err
}

// FinishSignIn handles the owner's return from the other system.
func FinishSignIn(ctx context.Context, query url.Values) (models.SyncConnection, error) {
	id, state, _ := strings.Cut(query.Get("state"), ".")
	connectionID, _ := strconv.ParseInt(id, 10, 64)

	c, err := model.Find[models.SyncConnection](ctx, connectionID)
	if err != nil {
		return c, err
	}

	expected := c.Secrets.Value[signInState]
	if expected == "" || subtle.ConstantTimeCompare([]byte(expected), []byte(state)) != 1 {
		return c, &Problem{"settings", "This sign-in was started somewhere else or has been used. Try again."}
	}

	if query.Get("code") == "" {
		return c, &Problem{"settings", "The other system didn't let Slate in."}
	}

	// Nothing is saved before it is clear that this is the right account.
	// Otherwise the next sync would write to the wrong one...
	secrets := maps.Clone(c.Secrets.Value)
	delete(secrets, signInState)

	client, err := open(ctx, c, func(ctx context.Context, renew func(ctx context.Context, secrets map[string]string) error) error {
		return renew(ctx, secrets)
	})
	if err != nil {
		return c, err
	}

	authorizer, ok := client.(connector.Authorizer)
	if !ok {
		return c, &Problem{"settings", c.Name + " needs no sign-in."}
	}

	if err := authorizer.Authorize(ctx, query.Get("code"), redirect(ctx)); err != nil {
		return c, &Problem{"settings", "The sign-in didn't work: " + explain(err)}
	}
	delete(secrets, connector.SignInVerifier)

	if err := verify(ctx, &c, client); err != nil {
		return c, err
	}

	if err := changeSecrets(ctx, c.ID, func(_ context.Context, stored map[string]string) error {
		clear(stored)
		maps.Copy(stored, secrets)

		return nil
	}); err != nil {
		return c, err
	}

	return c, change(ctx, c.ID, db.Values{"account": c.Account, "enabled": true, "failures": 0, "last_error": "", "due_at": date.Now(ctx)})
}

func change(ctx context.Context, connectionID int64, values db.Values) error {
	_, err := model.Query[models.SyncConnection]().WhereEq("id", connectionID).Update(ctx, values)

	return err
}

// Pause stops a connection from syncing, or lets it go on.
func Pause(ctx context.Context, c models.SyncConnection, paused bool) error {
	if c.Account == "" && !paused {
		return &Problem{"settings", "Finish setting up " + c.Name + " first."}
	}

	return change(ctx, c.ID, db.Values{"enabled": !paused, "due_at": date.Now(ctx), "failures": 0, "last_error": ""})
}

// CheckNow makes a connection look for changes right away.
func CheckNow(ctx context.Context, c models.SyncConnection, everything bool) error {
	values := db.Values{"due_at": date.Now(ctx), "failures": 0}
	if everything {
		values = afresh(values)
	}

	return change(ctx, c.ID, values)
}

// Send lets Slate write to a connection, or stops it. Whoever allows it has
// seen how much is waiting, so that much is approved. With only set, just the
// products that staff chose for the connection are sent.
func Send(ctx context.Context, c models.SyncConnection, sends, only bool) error {
	if sends {
		unread, err := model.Query[models.SyncConnection]().WhereEq("enabled", true).WhereNull("first_read_at").First(ctx)
		if err == nil {
			return &Problem{"sends", unread.Name + " hasn't been read completely yet. Wait for that, so that you can see what would change."}
		}
		if !db.IsNotFound(err) {
			return err
		}

		if err := settled(ctx); err != nil {
			return err
		}
	}

	return change(ctx, c.ID, db.Values{"sends": sends && !only, "sends_chosen": sends && only, "approved": sends, "held": false})
}

// settled makes sure that nobody allows changes that they can't see yet.
func settled(ctx context.Context) error {
	pending, err := model.Query[models.SyncProduct]().WhereRaw("reseed <> '[]'").Exists(ctx)
	if err != nil || !pending {
		return err
	}

	return &Problem{"sends", "Slate is still working out what your last change means for your products. Try again in a moment."}
}

// Approve lets changes go through that were held back.
func Approve(ctx context.Context, c models.SyncConnection) error {
	if err := settled(ctx); err != nil {
		return err
	}

	return change(ctx, c.ID, db.Values{"approved": true, "held": false})
}

// Rule is how staff want a field to travel.
type Rule struct {
	Field        connector.Field `json:"field"`
	Mode         string          `json:"mode"`
	ConnectionID *int64          `json:"connection_id"`
	// Directions says for each connection how the field travels, and decides
	// the mode. Without them, every connection does what the mode says.
	Directions map[int64]string `json:"directions"`
}

// SetRules changes how fields travel. Fields that aren't mentioned keep their
// rule.
func SetRules(ctx context.Context, rules []Rule) error {
	return changing(ctx, nil, func(ctx context.Context, e *engine) error {
		var described []connector.Field
		stock := false

		for i, rule := range rules {
			field := "rules." + strconv.Itoa(i)

			if !slices.Contains(connector.ProductFields, rule.Field) && !slices.Contains(connector.VariantFields, rule.Field) && rule.Field != connector.Stock {
				return &Problem{field, "This field can't be synced."}
			}

			if rule.Directions == nil && !slices.Contains([]string{models.SyncOff, models.SyncOneWay, models.SyncTwoWays}, rule.Mode) {
				return &Problem{field, "Choose how to sync this field."}
			}

			for _, direction := range rule.Directions {
				if !slices.Contains([]string{models.SyncBoth, models.SyncIn, models.SyncOut, models.SyncNone}, direction) {
					return &Problem{field, "Choose how to sync this field."}
				}
			}

			before, directions := e.rules[rule.Field], e.directionsOf(rule.Field)
			e.adopt(rule)
			after := e.rules[rule.Field]

			if source := after.SyncConnectionID; after.Mode != models.SyncOff {
				if source == nil || !e.traits[*source].CanRead(rule.Field) {
					return &Problem{field, "Choose a source of truth that has this field."}
				}
				if !e.reads(rule.Field, *source) {
					return &Problem{field, "Slate has to take this from its source of truth. Change the direction there, or choose another source."}
				}
			}

			if before.Mode == after.Mode && value64(before.SyncConnectionID) == value64(after.SyncConnectionID) && maps.Equal(directions, e.directionsOf(rule.Field)) {
				continue
			}

			if err := e.saveRule(ctx, rule.Field); err != nil {
				return err
			}

			if rule.Field == connector.Stock {
				stock = true
			} else {
				described = append(described, rule.Field)
			}
		}

		if stock {
			// Every count may be different now, so someone has to look at them
			// before they are sent...
			if _, err := model.Query[models.SyncConnection]().Update(ctx, db.Values{"sends": false, "sends_chosen": false, "approved": false}); err != nil {
				return err
			}

			if err := e.restock(ctx); err != nil {
				return err
			}
		}

		return reseedLater(ctx, described)
	})
}

func reseedLater(ctx context.Context, fields []connector.Field) error {
	if len(fields) == 0 {
		return nil
	}

	_, err := db.Exec(ctx, "update sync_products set reseed = reseed || ?::jsonb", db.NewJSON(fields))

	return err
}

// reseed applies changed rules to the products that are known already.
func reseed(ctx context.Context) error {
	for {
		more := false

		err := changing(ctx, nil, func(ctx context.Context, e *engine) error {
			ids, err := model.Query[models.SyncProduct]().WhereRaw("reseed <> '[]'").OrderBy("id").Limit(50).Pluck[int64](ctx, "id")
			if err != nil {
				return err
			}
			more = len(ids) > 0

			for _, id := range ids {
				f, err := e.family(ctx, id)
				if err != nil {
					return err
				}

				f.takeFromSources(f.product.Reseed.V)
				f.product.Reseed = db.NewJSON([]connector.Field{})
				f.settle()

				if err := f.save(ctx); err != nil {
					return err
				}
			}

			return nil
		})
		if err != nil || !more {
			return err
		}
	}
}

// Place says where a connection's location belongs: to a known place, or to a
// new one with a name. Without either, its stock isn't synced.
type Place struct {
	LocationID int64  `json:"location_id"`
	PlaceID    *int64 `json:"place_id"`
	NewName    string `json:"new_name"`
}

// SetPlaces changes which of a connection's locations stand for which place.
func SetPlaces(ctx context.Context, c models.SyncConnection, places []Place) error {
	return changing(ctx, nil, func(ctx context.Context, e *engine) error {
		used := map[int64]bool{}
		var moved []models.SyncLocation

		for i, p := range places {
			location, err := model.Query[models.SyncLocation]().WhereEq("sync_connection_id", c.ID).Find(ctx, p.LocationID)
			if err != nil {
				return err
			}

			if name := strings.TrimSpace(p.NewName); name != "" {
				place := models.SyncPlace{Name: name}
				if err := model.Create(ctx, &place); err != nil {
					return err
				}

				p.PlaceID = &place.ID
			}

			if p.PlaceID != nil {
				exists, err := model.Query[models.SyncPlace]().WhereEq("id", *p.PlaceID).Exists(ctx)
				if err != nil {
					return err
				}
				if !exists {
					return &Problem{"places." + strconv.Itoa(i), "Choose another place."}
				}

				if used[*p.PlaceID] {
					return &Problem{"places." + strconv.Itoa(i), "Two locations can't stand for the same place."}
				}
				used[*p.PlaceID] = true
			}

			if value64(location.SyncPlaceID) != value64(p.PlaceID) {
				location.SyncPlaceID = p.PlaceID
				moved = append(moved, location)
			}
		}

		if len(moved) == 0 {
			return nil
		}

		ids := make([]int64, len(moved))
		for i, l := range moved {
			ids[i] = l.ID
		}

		if _, err := model.Query[models.SyncLevel]().WhereIn("sync_location_id", ids).Delete(ctx); err != nil {
			return err
		}

		if _, err := model.Query[models.SyncLocation]().WhereIn("id", ids).Update(ctx, db.Values{"sync_place_id": nil}); err != nil {
			return err
		}

		for _, l := range moved {
			if l.SyncPlaceID == nil {
				continue
			}

			if _, err := model.Query[models.SyncLocation]().WhereEq("id", l.ID).Update(ctx, db.Values{"sync_place_id": *l.SyncPlaceID}); err != nil {
				if db.IsUniqueViolation(err) {
					return &Problem{"places", "Choose another place."}
				}

				return err
			}
		}

		if err := dropUnusedPlaces(ctx); err != nil {
			return err
		}

		// The counts at these locations have to be read, and looked at, before
		// anything replaces them...
		return change(ctx, c.ID, afresh(db.Values{"sends": false, "sends_chosen": false, "approved": false, "first_read_at": nil, "due_at": date.Now(ctx)}))
	})
}

// Remove forgets a connection. The other system keeps everything it has.
func Remove(ctx context.Context, c models.SyncConnection) error {
	if err := change(ctx, c.ID, db.Values{"enabled": false}); err != nil {
		return err
	}

	ran, err := Exclusively(ctx, c.ID, func(ctx context.Context) error {
		return changing(ctx, nil, func(ctx context.Context, e *engine) error {
			var orphaned []connector.Field
			for field := range e.rules {
				if e.isSource(field, c.ID) {
					orphaned = append(orphaned, field)
				}
			}

			if err := model.Delete(ctx, &c); err != nil {
				return err
			}

			for _, statement := range []string{
				"delete from sync_variants v where not exists (select 1 from sync_records r where r.sync_variant_id = v.id)",
				"delete from sync_products p where not exists (select 1 from sync_records r where r.sync_product_id = p.id)",
			} {
				if _, err := db.Exec(ctx, statement); err != nil {
					return err
				}
			}

			if err := dropUnusedPlaces(ctx); err != nil {
				return err
			}

			if slices.Contains(orphaned, connector.Stock) {
				delete(e.rules, connector.Stock)

				if err := e.restock(ctx); err != nil {
					return err
				}
			}

			return reseedLater(ctx, orphaned)
		})
	})
	if err == nil && !ran {
		return &Problem{"connection", c.Name + " is syncing right now. It is paused, so try again in a minute."}
	}

	return err
}

// PauseProduct leaves a product alone in every connection, or stops doing so.
func PauseProduct(ctx context.Context, productID int64, paused bool) error {
	return changing(ctx, nil, func(ctx context.Context, e *engine) error {
		f, err := e.family(ctx, productID)
		if err != nil {
			return err
		}

		f.product.Paused = paused
		f.settle()

		if err := f.save(ctx); err != nil {
			return err
		}

		return e.settleStock(ctx, f.variantIDs())
	})
}

// Retry sends what failed about a product again right away.
func Retry(ctx context.Context, productID int64) error {
	return changing(ctx, nil, func(ctx context.Context, _ *engine) error {
		if _, err := db.Exec(ctx, "update sync_records set retry_at = null where sync_product_id = ? and retry_at is not null", productID); err != nil {
			return err
		}

		_, err := db.Exec(ctx, `
			update sync_levels l set retry_at = null from sync_records r
			where r.id = l.sync_record_id and r.sync_product_id = ? and l.retry_at is not null`, productID)

		return err
	})
}

// Match says that two variants which weren't matched by themselves are the
// same. Everything about the second one moves to the first.
func Match(ctx context.Context, variantID, otherID int64) (productID int64, err error) {
	err = changing(ctx, nil, func(ctx context.Context, e *engine) error {
		productID, err = e.join(ctx, variantID, otherID)

		return err
	})
	if db.IsUniqueViolation(err) {
		err = errors.Join(&Problem{"variant_id", "These can't be matched."}, err)
	}

	return productID, err
}

// join makes one variant of two, and one product of theirs.
func (e *engine) join(ctx context.Context, variantID, otherID int64) (int64, error) {
	ours, err := model.Find[models.SyncVariant](ctx, variantID)
	if err != nil {
		return 0, err
	}

	theirs, err := model.Find[models.SyncVariant](ctx, otherID)
	if err != nil {
		return 0, err
	}

	if ours.ID == theirs.ID {
		return 0, &Problem{"variant_id", "Choose another variant."}
	}

	clash, err := db.SelectOne[bool](ctx, `
		select exists (
			select 1 from sync_records a join sync_records b on b.sync_connection_id = a.sync_connection_id
			where a.sync_variant_id = ? and b.sync_variant_id = ?
				and a.external_id is not null and b.external_id is not null and not a.missing and not b.missing
		)`, ours.ID, theirs.ID)
	if err != nil {
		return 0, err
	}
	if clash {
		return 0, &Problem{"variant_id", "One connection has both of these, so they can't be the same."}
	}

	productIDs := []int64{ours.SyncProductID}
	if theirs.SyncProductID != ours.SyncProductID {
		productIDs = append(productIDs, theirs.SyncProductID)
	}
	if err := unite(ctx, productIDs); err != nil {
		return 0, err
	}

	// What is gone in a connection makes room for what is there...
	if _, err := db.Exec(ctx, `
		delete from sync_records a using sync_records b
		where a.sync_connection_id = b.sync_connection_id and a.sync_variant_id = any(?) and b.sync_variant_id = any(?)
			and a.id <> b.id and (a.missing or a.external_id is null)`,
		[]int64{ours.ID, theirs.ID}, []int64{ours.ID, theirs.ID}); err != nil {
		return 0, err
	}

	f, err := e.family(ctx, ours.SyncProductID)
	if err != nil {
		return 0, err
	}

	var moved []*models.SyncRecord

	for _, r := range f.records {
		if value64(r.SyncVariantID) == ours.ID {
			r.Note, r.Unclear = "", ""
		}
		if value64(r.SyncVariantID) != theirs.ID {
			continue
		}

		r.SyncVariantID, r.Note, r.Unclear = &ours.ID, "", ""
		moved = append(moved, r)

		seen := r.Seen.V
		r.Seen.V, r.Agreed.V = connector.Fields{}, connector.Fields{}

		for _, field := range connector.VariantFields {
			if now, ok := seen[field]; ok {
				f.receive(r, field, f.variant(ours.ID).Fields.V, now)
			}
		}
	}

	f.variants = slices.DeleteFunc(f.variants, func(v *models.SyncVariant) bool { return v.ID == theirs.ID })
	if len(productIDs) > 1 {
		f.takeFromSources(connector.ProductFields)
	}
	f.settle()

	counts, unclear, err := takeLevels(ctx, moved)
	if err != nil {
		return 0, err
	}

	if err := f.save(ctx); err != nil {
		return 0, err
	}

	if _, err := model.Query[models.SyncVariant]().WhereEq("id", theirs.ID).Delete(ctx); err != nil {
		return 0, err
	}

	return f.product.ID, e.countAgain(ctx, counts, unclear)
}
