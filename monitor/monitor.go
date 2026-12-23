// Package monitor measures what the machines that run Slate have left, and
// counts what the background work still has to do.
//
// Every process of an installation measures itself and saves a sample, so the
// admin shows all of them, wherever they run.
package monitor

import (
	"context"
	"os"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
)

const (
	every = 15 * time.Second
	// SilentAfter is when a process counts as gone. It leaves room for a few
	// samples that a busy database held up.
	SilentAfter = time.Minute
	keptFor     = 7 * 24 * time.Hour
)

// Work is a kind of background work that the admin follows.
type Work struct {
	Name string `json:"name"`
	// Path is the admin page that shows more about it.
	Path  string                                    `json:"path"`
	Count func(ctx context.Context) (Counts, error) `json:"-"`
}

type Counts struct {
	Waiting int `json:"waiting"`
	Running int `json:"running"`
	// Failed counts what gave up and needs a person, not what is tried again.
	Failed int `json:"failed"`
	// Oldest is since when the first in line could have started.
	Oldest *time.Time `json:"oldest"`
}

// Monitor measures the process that it is in.
type Monitor struct {
	work    []Work
	storage string
	meter   meter

	mu       sync.Mutex
	process  models.SystemProcess
	previous *counters
}

func From(ctx context.Context) *Monitor { return laravel.ServicesOf[*Monitor](ctx) }

type Package struct{ Work []Work }

func (p Package) Register(app *laravel.Registrar) error {
	m := laravel.Builder[Monitor](app)
	m.work, m.storage, m.meter = p.Work, app.Config().App.StoragePath(), meter{root: "/"}

	app.Ticks(laravel.Tick{
		Name: "monitor", Every: every, Jitter: time.Second, Immediately: true,
		Run: func(ctx context.Context) error { return From(ctx).Sample(ctx) },
	})

	return nil
}

// Sample saves what the process and its machine use now.
func (m *Monitor) Sample(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := date.Now(ctx)

	if err := m.register(ctx, now); err != nil {
		return err
	}

	sample := models.SystemSample{SystemProcessID: m.process.ID, CreatedAt: now}

	// What can't be measured here stays empty, and the admin says so...
	if current, err := m.meter.read(); err == nil {
		current.usage(m.previous, &sample)
		m.previous = &current
	}

	if used, total, err := diskSpace(m.storage); err == nil {
		sample.Disk, sample.DiskLimit = &used, &total
	}

	return model.Create(ctx, &sample)
}

func (m *Monitor) register(ctx context.Context, now time.Time) error {
	if m.process.ID != 0 {
		changed, err := model.Query[models.SystemProcess]().WhereEq("id", m.process.ID).Update(ctx, db.Values{"seen_at": now})
		if err != nil || changed > 0 {
			return err
		}
	}

	host, err := os.Hostname()
	if err != nil {
		return err
	}

	kind := models.SystemServer
	if current, ok := laravel.CurrentHost(ctx); ok && !current.IsServer() {
		kind = models.SystemWorker
	}

	process := models.SystemProcess{Host: host, Kind: kind, StartedAt: now, SeenAt: now}
	if err := model.Create(ctx, &process); err != nil {
		return err
	}

	m.process = process

	return nil
}

// WorkCounts is a kind of work with what it has to do.
type WorkCounts struct {
	Work
	Counts
}

func (m *Monitor) Work(ctx context.Context) ([]WorkCounts, error) {
	counted := make([]WorkCounts, len(m.work))

	for i, work := range m.work {
		counts, err := work.Count(ctx)
		if err != nil {
			return nil, err
		}

		counted[i] = WorkCounts{work, counts}
	}

	return counted, nil
}

// Prune forgets old samples, and the processes that they were of.
func Prune(ctx context.Context) error {
	before := date.Now(ctx).Add(-keptFor)

	if _, err := model.Query[models.SystemSample]().WhereLt("created_at", before).Delete(ctx); err != nil {
		return err
	}

	_, err := model.Query[models.SystemProcess]().WhereLt("seen_at", before).Delete(ctx)

	return err
}
