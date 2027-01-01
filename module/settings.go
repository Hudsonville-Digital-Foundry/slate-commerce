package module

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

// Settings holds what staff filled in on a module's form.
type Settings map[string]string

func (s Settings) On(key string) bool { return s[key] == "true" }

// PPM reads a percentage in millionths, so 12.5 is 125000. The setting must
// have passed CheckPercentages.
func (s Settings) PPM(key string) int64 {
	value, _ := strconv.ParseFloat(strings.TrimSpace(s[key]), 64)

	return int64(math.Round(value * 10_000))
}

// CheckPercentages refuses settings that aren't between 0 and 100.
func (s Settings) CheckPercentages(keys ...string) error {
	for _, key := range keys {
		value, err := strconv.ParseFloat(strings.TrimSpace(s[key]), 64)
		if err != nil || !(value >= 0 && value <= 100) {
			return &Problem{key, "Enter a percentage from 0 to 100, without the percent sign."}
		}
	}

	return nil
}

// Load reads a module's settings, with defaults for what isn't set.
func (r *Registry) Load(ctx context.Context, id string) (Settings, error) {
	m, ok := r.Find(id)
	if !ok {
		return nil, fmt.Errorf("module %q isn't installed", id)
	}

	settings := Settings{}
	for _, setting := range m.Info().Settings {
		settings[setting.Key] = setting.Default
	}

	install, err := find(ctx, id)
	if err != nil {
		return nil, err
	}

	maps.Copy(settings, install.Settings.Value)

	return settings, nil
}

// Load reads the settings of a module.
func Load(ctx context.Context, id string) (Settings, error) {
	return From(ctx).Load(ctx, id)
}

func Enabled(ctx context.Context, id string) (bool, error) {
	on, err := enabledModules(ctx)

	return on[id], err
}

func enabledModules(ctx context.Context) (map[string]bool, error) {
	ids, err := model.Query[models.ModuleInstall]().WhereEq("enabled", true).Pluck[string](ctx, "module")

	on := map[string]bool{}
	for _, id := range ids {
		on[id] = true
	}

	return on, err
}

// Problem is a setting that staff have to correct.
type Problem struct {
	Key     string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Fill combines what staff filled in for one account with what is stored for
// it. An empty secret keeps the stored one, because the form never shows it.
func (i Info) Fill(stored, values map[string]string) (map[string]string, error) {
	settings := map[string]string{}
	for _, field := range i.Settings {
		settings[field.Key] = field.Default
	}
	maps.Copy(settings, stored)

	for _, field := range i.Settings {
		value, given := values[field.Key]
		value = strings.TrimSpace(value)

		if given && (field.Kind != Secret || value != "") {
			settings[field.Key] = value
		}

		switch {
		case field.Required && settings[field.Key] == "":
			return settings, &Problem{field.Key, field.Label + " is required."}
		case field.Kind == Select && !slices.Contains(field.Options, settings[field.Key]):
			return settings, &Problem{field.Key, field.Label + " must be one of the options."}
		}
	}

	return settings, nil
}

// At completes the addresses that the form shows for a store at a URL.
func (i Info) At(storeURL string) Info {
	i.Settings = slices.Clone(i.Settings)

	for at, field := range i.Settings {
		if field.Address != nil {
			i.Settings[at].Address = &Address{field.Address.Label, strings.TrimRight(storeURL, "/") + field.Address.URL}
		}
	}

	i.Addresses = slices.Clone(i.Addresses)
	for at, address := range i.Addresses {
		i.Addresses[at].URL = strings.TrimRight(storeURL, "/") + address.URL
	}

	return i
}

// Visible splits settings into what a form may show, and the names of the
// secrets that are filled in.
func (i Info) Visible(settings map[string]string) (values map[string]string, stored []string) {
	values, stored = map[string]string{}, []string{}

	for _, field := range i.Settings {
		if value := settings[field.Key]; field.Kind != Secret {
			values[field.Key] = value
		} else if value != "" {
			stored = append(stored, field.Key)
		}
	}

	return values, stored
}

// Configure saves a module's settings and switches it on or off. An empty
// secret keeps the one that is stored, because the form never shows it.
func (r *Registry) Configure(ctx context.Context, id string, enabled bool, values Settings) error {
	m, ok := r.Find(id)
	if !ok {
		return fmt.Errorf("module %q isn't installed", id)
	}

	settings, err := r.Load(ctx, id)
	if err != nil {
		return err
	}

	for _, field := range m.Info().Settings {
		value, given := values[field.Key]
		if !given || field.Kind == Secret && value == "" {
			continue
		}

		if field.Kind == Select && !slices.Contains(field.Options, value) {
			return &Problem{field.Key, field.Label + " must be one of the options."}
		}

		settings[field.Key] = value
	}

	if enabled {
		for _, field := range m.Info().Settings {
			if field.Required && settings[field.Key] == "" {
				return &Problem{field.Key, field.Label + " is required."}
			}
		}

		if checker, ok := m.(Checker); ok {
			if err := checker.Check(ctx, settings); err != nil {
				return err
			}
		}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		install, err := find(ctx, id)
		if err != nil {
			return err
		}

		sealed := crypt.NewEncrypted(map[string]string(settings))

		if install.ID == 0 {
			install.Enabled, install.Settings = enabled, sealed

			return model.Create(ctx, &install)
		}

		// Update only writes what differs from the model, so the model keeps its old values here...
		return model.Update(ctx, &install, db.Values{"enabled": enabled, "settings": sealed})
	})
}

func find(ctx context.Context, id string) (models.ModuleInstall, error) {
	install, err := model.Query[models.ModuleInstall]().WhereEq("module", id).First(ctx)
	if db.IsNotFound(err) {
		return models.ModuleInstall{Module: id}, nil
	}

	return install, err
}

// State reads a value that a module remembered, or "".
func State(ctx context.Context, id, key string) (string, error) {
	install, err := find(ctx, id)

	return install.State.V[key], err
}

// Remember keeps a value for a module, such as how far a sync has got.
func Remember(ctx context.Context, id, key, value string) error {
	_, err := db.Exec(ctx, `
		update module_installs set state = jsonb_set(state, array[?::text], to_jsonb(?::text)), updated_at = now()
		where module = ?`, key, value, id)

	return err
}

// Issue records a difference that needs a person, or updates it when it is
// already on the list.
func Issue(ctx context.Context, id, key, message string) error {
	_, _, err := model.UpdateOrCreate[models.SyncIssue](ctx, db.Values{"module": id, "key": key}, db.Values{"message": message})

	return err
}

// Settle takes a difference off the list.
func Settle(ctx context.Context, id, key string) error {
	_, err := model.Query[models.SyncIssue]().WhereEq("module", id).WhereEq("key", key).Delete(ctx)

	return err
}

// Link ties a record in Slate to its counterpart in the module's system.
func Link(ctx context.Context, id, kind, externalID string, localID int64) error {
	_, err := db.Exec(ctx, `
		insert into external_links (module, kind, external_id, local_id, created_at, updated_at)
		values (?, ?, ?, ?, now(), now())
		on conflict (module, kind, local_id) do update set external_id = excluded.external_id, updated_at = now()`,
		id, kind, externalID, localID)

	return err
}

// Links returns every link of a kind, as Slate's ID by external ID.
func Links(ctx context.Context, id, kind string) (map[string]int64, error) {
	links, err := model.Query[models.ExternalLink]().WhereEq("module", id).WhereEq("kind", kind).Get(ctx)

	found := make(map[string]int64, len(links))
	for _, link := range links {
		found[link.ExternalID] = link.LocalID
	}

	return found, err
}

// Unlink forgets a link by its external ID.
func Unlink(ctx context.Context, id, kind, externalID string) error {
	_, err := model.Query[models.ExternalLink]().
		WhereEq("module", id).WhereEq("kind", kind).WhereEq("external_id", externalID).Delete(ctx)

	return err
}
