-- Remembers the tables of a release and what is in them, for after.sql.
create schema before;

create function before.columns() returns table (
    "table" text, "column" text, type text, required boolean, has_default boolean
) language sql stable as $$
    select c.relname, a.attname, format_type(a.atttypid, a.atttypmod), a.attnotnull,
        a.atthasdef or a.attidentity <> '' or a.attgenerated <> ''
    from pg_attribute a join pg_class c on c.oid = a.attrelid
    where c.relnamespace = 'public'::regnamespace and c.relkind in ('r', 'p') and a.attnum > 0 and not a.attisdropped
$$;

-- What the database refuses, in a form that doesn't depend on names.
create function before.limits() returns table (
    "table" text, columns text[], is_unique boolean, definition text
) language sql stable as $$
    select c.relname,
        array(select a.attname::text from pg_attribute a where a.attrelid = i.indrelid and a.attnum = any (i.indkey) and a.attnum > 0),
        true, regexp_replace(pg_get_indexdef(i.indexrelid), '^.* USING ', 'unique ')
    from pg_index i join pg_class c on c.oid = i.indrelid
    where c.relnamespace = 'public'::regnamespace and i.indisunique
    union all
    select c.relname,
        array(select a.attname::text from pg_attribute a where a.attrelid = o.conrelid and a.attnum = any (o.conkey)),
        false, pg_get_constraintdef(o.oid)
    from pg_constraint o join pg_class c on c.oid = o.conrelid
    where c.relnamespace = 'public'::regnamespace and o.contype in ('c', 'f', 'x')
$$;

create table before.old_columns as select * from before.columns();
create table before.old_limits as select * from before.limits();

do $$
declare name text;
begin
    for name in select distinct "table" from before.old_columns loop
        execute format('create table before.%I as table public.%I', 'data_' || name, name);
    end loop;
end $$;
