// Package monitor shows what the installation uses and what it is busy with.
package monitor

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/monitor"
)

// span is how far back the charts go, and how much time each point covers.
type span struct{ reach, step time.Duration }

var spans = map[string]span{
	"hour": {time.Hour, time.Minute},
	"day":  {24 * time.Hour, 15 * time.Minute},
	"week": {7 * 24 * time.Hour, 2 * time.Hour},
}

type filters struct {
	Range string `json:"range"`
}

func Show(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}

	shown, ok := spans[f.Range]
	if !ok {
		f.Range, shown = "hour", spans["hour"]
	}

	processes, err := running(r)
	if err != nil {
		return web.Fail(err)
	}

	points, err := history(r, shown)
	if err != nil {
		return web.Fail(err)
	}

	database, err := db.SelectOne[databaseUse](r, `select pg_database_size(current_database()) as size,
		(select count(*) from pg_stat_activity where backend_type = 'client backend') as connections,
		current_setting('max_connections')::int as connection_limit`)
	if err != nil {
		return web.Fail(err)
	}

	work, err := monitor.From(r).Work(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Admin/Monitor", inertia.Props{
		"processes": processes, "history": points, "database": database, "work": work, "filters": f,
		"now": date.Now(r), "span": map[string]int{"reach": int(shown.reach.Seconds()), "step": int(shown.step.Seconds())},
	})
}

type databaseUse struct {
	Size            int64 `json:"size"`
	Connections     int   `json:"connections"`
	ConnectionLimit int   `json:"connection_limit"`
}

type processRow struct {
	ID          int64     `json:"id"`
	Host        string    `json:"host"`
	Kind        string    `json:"kind"`
	StartedAt   time.Time `json:"started_at"`
	CPU         *float64  `json:"cpu"`
	CPULimit    *float64  `json:"cpu_limit"`
	OwnCPU      *float64  `json:"own_cpu"`
	Memory      *int64    `json:"memory"`
	MemoryLimit *int64    `json:"memory_limit"`
	OwnMemory   *int64    `json:"own_memory"`
	Disk        *int64    `json:"disk"`
	DiskLimit   *int64    `json:"disk_limit"`
	// Busy is the share of the CPU that was used over the last five minutes,
	// so that one short job doesn't raise an alarm.
	Busy *float64 `json:"busy"`
}

func running(ctx context.Context) ([]processRow, error) {
	now := date.Now(ctx)

	return db.Select[processRow](ctx, `
		select p.id, p.host, p.kind, p.started_at, s.cpu, s.cpu_limit, s.own_cpu, s.memory, s.memory_limit, s.own_memory, s.disk, s.disk_limit,
			(select avg(cpu / nullif(cpu_limit, 0)) from system_samples where system_process_id = p.id and created_at > ?) as busy
		from system_processes p
		join lateral (select * from system_samples where system_process_id = p.id order by id desc limit 1) s on true
		where p.seen_at > ? order by p.kind, p.host, p.id`, now.Add(-5*time.Minute), now.Add(-monitor.SilentAfter))
}

// point is the share that was used, from 0 to 1.
type point struct {
	At     time.Time `json:"at"`
	CPU    *float64  `json:"cpu"`
	Memory *float64  `json:"memory"`
	Disk   *float64  `json:"disk"`
}

// history averages each process over every step, and keeps the highest of
// them: with several servers, the fullest one is the one to worry about.
func history(ctx context.Context, shown span) ([]point, error) {
	step := int(shown.step.Seconds())

	return db.Select[point](ctx, `
		select at, max(cpu) as cpu, max(memory) as memory, max(disk) as disk from (
			select to_timestamp(floor(extract(epoch from created_at) / ?) * ?) as at,
				avg(cpu / nullif(cpu_limit, 0)) as cpu,
				avg(memory::float8 / nullif(memory_limit, 0)) as memory,
				avg(disk::float8 / nullif(disk_limit, 0)) as disk
			from system_samples where created_at > ? group by 1, system_process_id
		) steps group by at order by at`, step, step, date.Now(ctx).Add(-shown.reach))
}
