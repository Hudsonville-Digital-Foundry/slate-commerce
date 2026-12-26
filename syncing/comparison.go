package syncing

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/pagination"
)

const (
	// Prompt is how long a difference may last before it counts as late. Each
	// system is read about once a minute, and another sync service takes its
	// time too.
	Prompt = 15 * time.Minute
	// ComparedDays is how many days the comparison shows.
	ComparedDays    = 14
	differencesKept = 30
)

// differing is everything that a connection doesn't have the way the rules
// say. Slate's own catalog is left out, because the comparison is about
// whether Slate and the other systems come to the same answer.
const differing = `
	select l.sync_record_id, o.sync_place_id, 'stock' as field, greatest(s.quantity, 0)::text as wanted, coalesce(l.quantity::text, '') as found
	from sync_levels l
	join sync_records r on r.id = l.sync_record_id
	join sync_connections c on c.id = r.sync_connection_id and c.connector <> '` + SlateConnector + `' and c.first_read_at is not null
	join sync_locations o on o.id = l.sync_location_id
	join sync_stocks s on s.sync_variant_id = r.sync_variant_id and s.sync_place_id = o.sync_place_id
	where l.waiting
	union all
	select r.id, null, f.field, left(coalesce(coalesce(v.fields, p.fields)->>f.field, ''), 200), left(coalesce(r.seen->>f.field, ''), 200)
	from sync_records r
	join sync_connections c on c.id = r.sync_connection_id and c.connector <> '` + SlateConnector + `' and c.first_read_at is not null
	join sync_products p on p.id = r.sync_product_id
	left join sync_variants v on v.id = r.sync_variant_id
	cross join lateral jsonb_array_elements_text(r.waiting) f(field)
	where r.waiting <> '[]'`

// Compare keeps track of when each connection started to differ from what the
// rules say, and when it stopped. It works the same whether Slate or another
// service brings them together, so that people can see if Slate would have
// done the same.
func Compare(ctx context.Context) error {
	_, err := exclusively(ctx, "comparison", func(ctx context.Context) error {
		now := date.Now(ctx)

		_, err := db.Exec(ctx, `
			with differing as (`+differing+`), ended as (
				update sync_differences d set ended_at = ?, updated_at = ?
				where d.ended_at is null and not exists (
					select 1 from differing x
					where x.sync_record_id = d.sync_record_id and x.field = d.field and coalesce(x.sync_place_id, 0) = coalesce(d.sync_place_id, 0)
				)
			)
			insert into sync_differences as d (sync_record_id, sync_place_id, field, wanted, found, started_at, created_at, updated_at)
			select sync_record_id, sync_place_id, field, wanted, found, ?, ?, ? from differing
			on conflict (sync_record_id, coalesce(sync_place_id, 0), field) where ended_at is null
			do update set wanted = excluded.wanted, found = excluded.found, updated_at = excluded.updated_at
			where (d.wanted, d.found) is distinct from (excluded.wanted, excluded.found)`, now, now, now, now, now)

		return err
	})

	return err
}

// ComparisonFilter narrows a comparison down. Zero values mean everything.
type ComparisonFilter struct {
	Connection int64  `json:"connection"`
	Field      string `json:"field"`
	// Show is "late" for differences that are over but took too long.
	Show string `json:"show"`
}

const compared = `
	from sync_differences d
	join sync_records r on r.id = d.sync_record_id
	where (?::bigint = 0 or r.sync_connection_id = ?) and (?::text = '' or d.field = ?)`

func (f ComparisonFilter) args() []any { return []any{f.Connection, f.Connection, f.Field, f.Field} }

// ComparedHour counts the differences that started within one hour. The
// browser adds the hours up to days, because it knows the time zone.
type ComparedHour struct {
	StartedAt time.Time `json:"started_at"`
	// Prompt ended in time, Late ended too, Open didn't yet, and Lasting is
	// the part of Open that is late already.
	Prompt  int `json:"prompt"`
	Late    int `json:"late"`
	Open    int `json:"open"`
	Lasting int `json:"lasting"`
	// Longest is in seconds.
	Longest int64 `json:"longest"`
}

func Compared(ctx context.Context, f ComparisonFilter) ([]ComparedHour, error) {
	now := date.Now(ctx)
	limit := int64(Prompt.Seconds())

	return db.Select[ComparedHour](ctx, `
		select started_at, count(*) filter (where ended and seconds <= ?) as prompt, count(*) filter (where ended and seconds > ?) as late,
			count(*) filter (where not ended) as open, count(*) filter (where not ended and seconds > ?) as lasting, max(seconds) as longest
		from (
			select date_trunc('hour', d.started_at) as started_at, d.ended_at is not null as ended,
				extract(epoch from coalesce(d.ended_at, ?) - d.started_at)::bigint as seconds
			`+compared+` and d.started_at >= ?
		) differences group by started_at order by started_at desc`,
		append(append([]any{limit, limit, limit, now}, f.args()...), now.AddDate(0, 0, -ComparedDays))...)
}

// Difference is one value that a connection doesn't have, or didn't.
type Difference struct {
	ID           int64      `json:"id"`
	ProductID    int64      `json:"product_id"`
	Title        string     `json:"title"`
	ConnectionID int64      `json:"connection_id"`
	Place        string     `json:"place"`
	Field        string     `json:"field"`
	Wanted       string     `json:"wanted"`
	Found        string     `json:"found"`
	StartedAt    time.Time  `json:"started_at"`
	EndedAt      *time.Time `json:"ended_at"`
}

// Differences lists what is late, the longest first.
func Differences(ctx context.Context, f ComparisonFilter, page pagination.Page) (*pagination.Paginator[Difference], error) {
	now := date.Now(ctx)
	condition, args := " and d.ended_at is null and d.started_at < ?", []any{now.Add(-Prompt)}

	if f.Show == "late" {
		condition, args = " and d.ended_at - d.started_at > ?::bigint * interval '1 second' and d.started_at >= ?",
			[]any{int64(Prompt.Seconds()), now.AddDate(0, 0, -ComparedDays)}
	}

	args = append(f.args(), args...)

	total, err := db.SelectOne[int](ctx, "select count(*)"+compared+condition, args...)
	if err != nil {
		return nil, err
	}

	found, err := db.Select[Difference](ctx, `
		select d.id, r.sync_product_id as product_id, coalesce(p.fields->>'title', '') as title, r.sync_connection_id as connection_id,
			coalesce(o.name, '') as place, d.field, d.wanted, d.found, d.started_at, d.ended_at
		from (select d.id `+compared+condition+`
			order by coalesce(d.ended_at, ?) - d.started_at desc, d.id limit ? offset ?) page
		join sync_differences d on d.id = page.id
		join sync_records r on r.id = d.sync_record_id
		join sync_products p on p.id = r.sync_product_id
		left join sync_places o on o.id = d.sync_place_id
		order by coalesce(d.ended_at, ?) - d.started_at desc, d.id`, append(args, now, page.Size, page.Offset(), now)...)
	if err != nil {
		return nil, err
	}

	return pagination.New(found, total, page), nil
}
