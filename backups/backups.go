// Package backups decides when the server makes a backup, and copies it to
// other places.
//
// Slate can't make one itself, because it has no access to Docker. It asks
// deploy/slate, the same way as for an update. That makes the file, and hands
// it to the commands backups:record and backups:copy, which know the places.
package backups

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/outbox"
	"github.com/hudsonville-digital-foundry/slate-commerce/pause"
	"github.com/hudsonville-digital-foundry/slate-commerce/updates"
)

const (
	// patience is how long a backup may take before it counts as missed.
	patience = 3 * time.Hour
	// A copy says every few seconds how far it is, so after this long it isn't
	// going on anymore.
	silence = 10 * time.Minute
	most    = 90
	// forget is when a backup that is nowhere anymore leaves the list.
	forget = 30 * 24 * time.Hour
)

// Problem is something that staff have to correct in a form.
type Problem struct{ Field, Message string }

func (p *Problem) Error() string { return p.Message }

// Load returns the settings, or suggestions when nobody saved any yet.
func Load(ctx context.Context) (models.BackupSettings, error) {
	settings, err := model.Query[models.BackupSettings]().OrderBy("id").First(ctx)
	if db.IsNotFound(err) {
		return models.BackupSettings{EveryHours: 24, Hour: 2, Keep: 14}, nil
	}

	return settings, err
}

// Plan is what someone fills in about when to make backups.
type Plan struct {
	// Whether the server makes backups by itself.
	Enabled bool `json:"enabled"`
	// How many hours there are between two backups: 24, 12, 6, or 3.
	EveryHours int `json:"every_hours"`
	// The hour of the first backup of the day, from 0 to 23.
	Hour     int    `json:"hour"`
	TimeZone string `json:"time_zone"`
	// How many backups stay on the server, from 1 to 90.
	Keep int `json:"keep"`
}

// Save changes when backups are made.
func Save(ctx context.Context, p Plan) error {
	zone, err := time.LoadLocation(p.TimeZone)

	switch {
	case err != nil || p.TimeZone == "" || zone == time.Local:
		return &Problem{"time_zone", "Choose a time zone."}
	case !slices.Contains([]int{24, 12, 6, 3}, p.EveryHours):
		return &Problem{"every_hours", "Choose how often to make one."}
	case p.Hour < 0 || p.Hour > 23:
		return &Problem{"hour", "Choose a time."}
	case p.Keep < 1 || p.Keep > most:
		return &Problem{"keep", "Keep between 1 and " + strconv.Itoa(most) + "."}
	}

	// Whatever was due under the old plan doesn't count anymore...
	values := db.Values{
		"enabled": p.Enabled, "every_hours": p.EveryHours, "hour": p.Hour, "time_zone": p.TimeZone, "keep": p.Keep,
		"next_at": nil, "due_at": nil, "told_at": nil,
	}
	if p.Enabled {
		values["next_at"] = next(p.EveryHours, p.Hour, zone, date.Now(ctx))
	}

	_, _, err = model.UpdateOrCreate[models.BackupSettings](ctx, db.Values{"id": 1}, values)

	return err
}

// next is the first moment after another that a backup is due.
func next(every, hour int, zone *time.Location, after time.Time) time.Time {
	day := after.In(zone)

	for days := 0; ; days++ {
		for h := hour % every; h < 24; h += every {
			if at := time.Date(day.Year(), day.Month(), day.Day()+days, h, 0, 0, 0, zone); at.After(after) {
				return at
			}
		}
	}
}

// Start asks the server for a backup now.
func Start(ctx context.Context) error {
	settings, err := Load(ctx)
	if err != nil {
		return err
	}

	state, err := look(ctx, settings)
	if err != nil {
		return err
	}
	if state.Backup.Busy() {
		return updates.ErrBusy
	}

	return updates.From(ctx).BackUp(ctx, settings.Keep)
}

// Work asks for the backup that is due, and tells staff when one is missing.
func Work(ctx context.Context) error {
	// Someone may make backups by hand and never save a schedule. They hear about
	// problems too, and this row is where Slate remembers that it told them...
	saved, err := model.Query[models.BackupSettings]().Exists(ctx)
	if err != nil {
		return err
	}
	if !saved {
		now := date.Now(ctx)
		if _, err := db.Exec(ctx, "insert into backup_settings (id, time_zone, created_at, updated_at) values (1, '', ?, ?) on conflict (id) do nothing", now, now); err != nil {
			return err
		}
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		settings, err := model.Query[models.BackupSettings]().LockForUpdate().SkipLocked().First(ctx)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}

		now := date.Now(ctx)
		if settings.Enabled && settings.NextAt != nil && !settings.NextAt.After(now) {
			err := updates.From(ctx).BackUp(ctx, settings.Keep)
			if errors.Is(err, updates.ErrBusy) {
				// Such as with an update, so it's tried again in a minute...
				return nil
			}
			if err != nil && !errors.Is(err, updates.ErrNoUpdater) {
				return err
			}

			zone, err := time.LoadLocation(settings.TimeZone)
			if err != nil {
				return err
			}

			values := db.Values{"next_at": next(settings.EveryHours, settings.Hour, zone, now)}

			// One that never came stays due, or a frequent schedule would push the
			// moment ahead each time before anyone hears about it...
			came := settings.DueAt == nil
			if !came {
				if came, err = model.Query[models.Backup]().Where("made_at", ">=", *settings.DueAt).Exists(ctx); err != nil {
					return err
				}
			}
			if came {
				values["due_at"] = now
			}

			return model.Update(ctx, &settings, values)
		}

		return watch(ctx, settings)
	})
}

// Failure says that backups need someone's attention.
type Failure struct {
	Reason string `json:"reason"`
}

// watch tells staff once when something is wrong, and again only after it was
// right in between.
func watch(ctx context.Context, settings models.BackupSettings) error {
	state, err := look(ctx, settings)
	if err != nil || state.Backup.Busy() {
		return err
	}

	switch trouble := state.Trouble; {
	case trouble == "" && settings.ToldAt != nil:
		return model.Update(ctx, &settings, db.Values{"told_at": nil})
	case trouble != "" && settings.ToldAt == nil:
		if err := model.Update(ctx, &settings, db.Values{"told_at": date.Now(ctx)}); err != nil {
			return err
		}

		return outbox.Publish(ctx, outbox.BackupFailed, Failure{trouble})
	}

	return nil
}

// State is how backups are going.
type State struct {
	// Backup is what the server is doing now, or how the last one went.
	Backup *updates.Backup `json:"backup"`
	// Trouble says what is wrong, or is empty.
	Trouble string `json:"trouble"`
	// Safe is whether the last backup is in every place, and there is one that
	// someone can still open without this server.
	Safe bool `json:"safe"`
	// Unsaved is whether copies are encrypted, and no owner has said yet that
	// they keep the recovery key somewhere else.
	Unsaved bool `json:"unsaved"`
	// HasKey is whether there is a recovery key. Copies may still need it when
	// their place is gone, or doesn't encrypt new ones anymore.
	HasKey bool `json:"has_key"`
}

// Look finds out whether backups work.
func Look(ctx context.Context) (State, error) {
	settings, err := Load(ctx)
	if err != nil {
		return State{}, err
	}

	return look(ctx, settings)
}

func look(ctx context.Context, settings models.BackupSettings) (State, error) {
	server, err := updates.From(ctx).Server(ctx)
	if err != nil {
		return State{}, err
	}
	state := State{Backup: server.Backup}

	recent, err := Recent(ctx, 1)
	if err != nil {
		return state, err
	}
	places, err := Places(ctx)
	if err != nil {
		return state, err
	}

	keys, err := model.Query[models.BackupKey]().Get(ctx)
	if err != nil {
		return state, err
	}
	state.HasKey = len(keys) > 0
	state.Unsaved = slices.ContainsFunc(places, func(p Place) bool { return p.Encrypted }) &&
		slices.ContainsFunc(keys, func(k models.BackupKey) bool { return k.SavedAt == nil })

	now := date.Now(ctx)
	moving := false

	if len(recent) > 0 {
		last := recent[0]
		state.Safe = len(places) > 0 && !state.Unsaved

		for _, place := range places {
			at := slices.IndexFunc(last.Copies, func(c models.BackupCopy) bool { return c.BackupPlaceID == place.ID })
			if at < 0 {
				// Someone added the place since...
				state.Safe = false
				continue
			}

			switch c := last.Copies[at]; c.Status {
			case models.CopyRunning:
				state.Safe = false
				moving = moving || now.Sub(c.UpdatedAt) < silence
			case models.CopyFailed:
				state.Safe = false
				state.Trouble = cmp.Or(state.Trouble, "The last backup couldn't be copied to "+place.Label()+". "+c.Problem)
			}
		}
	}

	// The server doesn't say how far a copy is, only that it's busy...
	if b := state.Backup; b.Busy() && b.State == updates.Copying && !moving && now.Sub(b.SeenAt) > silence {
		b.Stuck = true
	}

	if state.Backup.Busy() || pause.On(ctx) {
		state.Trouble = ""

		return state, nil
	}

	switch b := state.Backup; {
	case b != nil && b.Stuck:
		state.Trouble = "The server started a backup and never finished it. It may have restarted halfway."
	case b != nil && b.State == updates.Failed:
		state.Trouble = cmp.Or(state.Trouble, b.Message)
	case settings.Enabled && !server.Listens:
		state.Trouble = "Backups are on, but the server doesn't take requests from the admin. To change that, run ./slate admin-updates on in Slate's folder on the server."
	case settings.Enabled && settings.DueAt != nil && now.Sub(*settings.DueAt) > patience && (len(recent) == 0 || recent[0].MadeAt.Before(*settings.DueAt)):
		state.Trouble = "The server didn't make the last backup that was due. The file updates.log in Slate's folder on the server may say why."
	}

	return state, nil
}

// Recent lists the newest backups, with their copies.
func Recent(ctx context.Context, count int) ([]models.Backup, error) {
	return model.Query[models.Backup]().With("copies").OrderByDesc("made_at").OrderByDesc("id").Limit(count).Get(ctx)
}

// Record notes a backup that the server made. The names are of all that are
// still there. It returns the places that get a copy, which is nowhere for a
// paused store, because they belong to the real one.
func Record(ctx context.Context, name string, size int64, names []string) ([]int64, error) {
	if _, _, err := model.UpdateOrCreate[models.Backup](ctx, db.Values{"name": name}, db.Values{"size": size, "made_at": date.Now(ctx), "on_server": true}); err != nil {
		return nil, err
	}

	gone := model.Query[models.Backup]().WhereEq("on_server", true).WhereNotIn("name", append(slices.Clip(names), name))
	if _, err := gone.Update(ctx, db.Values{"on_server": false}); err != nil {
		return nil, err
	}

	_, err := db.Exec(ctx, `delete from backups where not on_server and made_at < ?
		and id not in (select backup_id from backup_copies where status = ?)`, date.Now(ctx).Add(-forget), models.CopyDone)
	if err != nil || pause.On(ctx) {
		return nil, err
	}

	places, err := Places(ctx)
	ids := make([]int64, len(places))
	for i, place := range places {
		ids[i] = place.ID
	}

	return ids, err
}
