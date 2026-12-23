#!/bin/sh
# Checks that after.sql finds what breaks a release, and nothing else. Needs a
# Postgres server in DATABASE_URL.
set -eu
export PGOPTIONS="-c client_min_messages=warning"

here=$(cd "$(dirname "$0")" && pwd)
psql "$DATABASE_URL" -qX -v ON_ERROR_STOP=1 -c 'drop database if exists slate_compatibility' -c 'create database slate_compatibility'
query=$(expr "$DATABASE_URL" : '.*\(?.*\)' || true)
sql() { psql "${DATABASE_URL%/*}/slate_compatibility$query" -qAtX -v ON_ERROR_STOP=1 "$@"; }

# expect PROBLEMS CHANGES tries the changes on a release's tables.
expect() {
    found=$(sql -c "drop schema if exists before cascade; drop schema public cascade; create schema public;
        create table shelves (id bigint primary key);
        create table mugs (
            id bigint generated always as identity primary key, name varchar(20) not null, handle text not null unique,
            size integer not null default 1, note text, details json
        );
        insert into mugs (name, handle, details) values ('Blue', 'blue', '{}'), ('Red', 'red', '{}')" \
        -f "$here/before.sql" -c "$2" -f "$here/after.sql")
    [ "$found" = "$1" ] || { printf 'After: %s\nexpected: %s\nfound: %s\n' "$2" "$1" "$found"; exit 1; }
}

expect '' 'create table cups (id bigint primary key, name text not null unique)'
expect '' "alter table mugs add color text unique, add weight integer not null default 0; update mugs set color = 'c' || id"
expect '' 'alter table mugs add shelf_id bigint references shelves; create index on mugs (name)'
expect '' 'alter table mugs add weight integer not null default 0 check (weight >= 0)'
expect '' 'alter table mugs alter size type bigint, alter name type text'
expect '' "insert into mugs (name, handle) values ('Green', 'green')"

expect 'The table mugs is gone.' 'drop table mugs'
expect 'The column mugs.note is gone.' 'alter table mugs rename note to remark'
expect 'The column mugs.size changed from integer to text.' 'alter table mugs alter size drop default, alter size type text, alter size set default 1'
expect 'The column mugs.name changed from character varying(20) to character varying(10).' 'alter table mugs alter name type varchar(10)'
expect 'The column mugs.note became required.' "update mugs set note = ''; delete from before.data_mugs; alter table mugs alter note set not null"
expect "The column mugs.name may be null now, which the release can't read." 'alter table mugs alter name drop not null'
expect 'The column mugs.size lost its default.' 'alter table mugs alter size drop default'
expect "The new column mugs.color is required and has no default, so the release can't add rows." \
    "alter table mugs add color text not null default ''; alter table mugs alter color drop default"
expect 'A new limit on mugs can refuse what the release saves: unique btree (name).' 'create unique index on mugs (name)'
expect 'A new limit on mugs can refuse what the release saves: CHECK ((size > 0)).' 'alter table mugs add check (size > 0)'
expect 'A limit on mugs is gone, which the release may count on: unique btree (handle).' 'alter table mugs drop constraint mugs_handle_key'
expect '1 rows of mugs were changed or deleted.' "update mugs set size = 2 where handle = 'red'"
expect '2 rows of mugs were changed or deleted.' 'delete from mugs'

echo "The check finds what it should."
