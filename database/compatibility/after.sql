-- Lists what the new migrations did to a release's tables that the release
-- can't live with.
create temporary view now as select * from before.columns();
create temporary view surviving as
    select o.*, n.type as new_type, n.required as new_required, n.has_default as new_default
    from before.old_columns o join now n using ("table", "column");

create temporary table problems (problem text);

insert into problems
select distinct format('The table %s is gone.', "table")
from before.old_columns where "table" not in (select "table" from now);

insert into problems
select format('The column %s.%s is gone.', "table", "column")
from before.old_columns o
where "table" in (select "table" from now) and not exists (
    select from now n where n."table" = o."table" and n."column" = o."column"
);

-- These hold everything that the old type did, and read the same...
insert into problems
select format('The column %s.%s changed from %s to %s.', "table", "column", type, new_type)
from surviving
where type <> new_type and not (
    (type like 'character varying%' and new_type in ('text', 'character varying'))
    or (type like 'character varying(%' and new_type like 'character varying(%'
        and substring(new_type from '\d+')::int > substring(type from '\d+')::int)
    or (type = 'smallint' and new_type in ('integer', 'bigint'))
    or (type = 'integer' and new_type = 'bigint')
);

insert into problems
select format('The column %s.%s became required.', "table", "column") from surviving where new_required and not required
union all
select format('The column %s.%s may be null now, which the release can''t read.', "table", "column") from surviving where required and not new_required
union all
select format('The column %s.%s lost its default.', "table", "column") from surviving where new_required and has_default and not new_default
union all
select format('The new column %s.%s is required and has no default, so the release can''t add rows.', "table", "column")
from now n
where required and not has_default and "table" in (select "table" from before.old_columns) and not exists (
    select from before.old_columns o where o."table" = n."table" and o."column" = n."column"
);

-- The release leaves new columns at null or their default. A limit on only new
-- columns accepted that for the rows there were, and unique ones accept null...
insert into problems
select format('A new limit on %s can refuse what the release saves: %s.', "table", definition)
from before.limits() l
where "table" in (select "table" from before.old_columns)
    and not exists (select from before.old_limits o where o."table" = l."table" and o.definition = l.definition)
    and not exists (
        select from now n
        where n."table" = l."table" and n."column" = any (l.columns) and not n.required and not n.has_default
            and not exists (select from before.old_columns o where o."table" = n."table" and o."column" = n."column")
    )
    and (is_unique or exists (
        select from before.old_columns o where o."table" = l."table" and o."column" = any (l.columns)
    ));

insert into problems
select format('A limit on %s is gone, which the release may count on: %s.', "table", definition)
from before.old_limits o
where is_unique and "table" in (select "table" from now)
    and not exists (select from before.limits() l where l."table" = o."table" and l.definition = o.definition);

do $$
declare
    name text;
    kept text;
    changed bigint;
begin
    for name, kept in
        select "table", string_agg(format('%I::text', "column"), ', ') from surviving where type = new_type group by "table"
    loop
        execute format(
            'select count(*) from (select %s from before.%I except all select %s from public.%I) as missing',
            kept, 'data_' || name, kept, name
        ) into changed;

        if changed > 0 then
            insert into problems values (format('%s rows of %s were changed or deleted.', changed, name));
        end if;
    end loop;
end $$;

select problem from problems order by problem;
