#!/bin/sh
# Checks that this version's migrations leave what the last release reads and
# writes working, as AGENTS.md explains. It upgrades the last release's demo
# store and compares. Needs Go, and a Postgres server in DATABASE_URL.
#
#   check.sh            for the next version
#   check.sh v0.2.0     for the version that is being released
#
# A test version such as v0.1.0-beta.1 doesn't count as a release. As long as
# there are only those, it checks that a store with the newest one can update.
#
# When the next version is a new major one, put its number in next-major here,
# such as v1. It may break the rule. Remove the file after that release.
#
# If a problem it reports is harmless, add that line to accepted.txt here, with
# the reason in a comment that starts with #.
set -eu
export PGOPTIONS="-c client_min_messages=warning"

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
releasing=${1:-}
work=$(mktemp -d)

major() { version=${1#v}; echo "${version%%.*}"; }
notice() { echo "${GITHUB_ACTIONS:+::notice::}$*"; }
address() { printf '%s/%s%s' "${DATABASE_URL%/*}" "$1" "$(expr "$DATABASE_URL" : '.*\(?.*\)' || true)"; }
finish() {
    git -C "$root" worktree remove --force "$work/release" 2> /dev/null || true
    rm -rf "$work"
}
trap finish EXIT

# sort -V alone puts v0.1.0 before v0.1.0-beta.1.
earlier=$( (git -C "$root" tag --list 'v[0-9]*.[0-9]*.[0-9]*'; echo "$releasing") | grep . | sed 's/-/~/' | sort -Vu | sed 's/~/-/' |
    if [ -n "$releasing" ]; then sed "/^$releasing\$/,\$d"; else cat; fi)
last=$(echo "$earlier" | grep -v -e - | tail -n 1)
test_version=
if [ -z "$last" ]; then
    last=$(echo "$earlier" | tail -n 1)
    test_version=yes
fi

if [ -z "$last" ]; then
    notice "There is no release yet that the migrations could break."
    exit 0
fi

next=$releasing
if [ -z "$next" ] && [ -f "$here/next-major" ]; then next=$(cat "$here/next-major"); fi

if [ -n "$next" ] && [ "$(major "$next")" != "$(major "$last")" ]; then
    notice "$next is a new major version after $last, so its migrations may break what $last uses."
    exit 0
fi

sql() { database=$1; shift; psql "$(address "$database")" -qAtX -v ON_ERROR_STOP=1 "$@"; }
# slate FOLDER DATABASE COMMAND...
slate() {
    (
        cd "$1"
        database=$(address "$2")
        shift 2
        env DATABASE_URL="$database" APP_ENV=local APP_URL=http://localhost:8000 LOG_CHANNEL=stderr \
            APP_KEY="base64:$(head -c 32 /dev/zero | base64)" "$work/$(basename "$PWD")-slate" "$@" >&2
    )
}

for database in slate_upgraded slate_fresh; do
    psql "$DATABASE_URL" -qX -v ON_ERROR_STOP=1 -c "drop database if exists $database" -c "create database $database"
done

git -C "$root" worktree add -q --detach "$work/release" "$last"
ln -s "$root" "$work/next"
for version in release next; do (cd "$work/$version/" && go build -o "$work/$version-slate" .); done

echo "Upgrading the demo store of $last..."
slate "$work/release" slate_upgraded migrate --force
slate "$work/release" slate_upgraded db:seed demo
sql slate_upgraded -f "$here/before.sql"
if ! slate "$work/next" slate_upgraded migrate --force; then
    echo "${GITHUB_ACTIONS:+::error::}The migrations fail on a store that has $last. Was a migration of $last renamed?"
    exit 1
fi
slate "$work/next" slate_fresh migrate --force
if [ -n "$test_version" ]; then : > "$work/found"; else sql slate_upgraded -f "$here/after.sql" > "$work/found"; fi
while read -r problem; do
    grep -qxF -- "$problem" "$here/accepted.txt" 2> /dev/null || echo "$problem"
done < "$work/found" > "$work/problems"

# A released migration doesn't run again, so a change to one never arrives...
for database in slate_upgraded slate_fresh; do
    [ "$database" = slate_upgraded ] || sql "$database" -f "$here/before.sql"
    sql "$database" -c 'select * from before.columns() order by 1, 2' > "$work/$database"
done
diff "$work/slate_upgraded" "$work/slate_fresh" > "$work/difference" ||
    { echo "A store that is updated differs from a new one. Was a migration of $last edited?"; sed 's/^/    /' "$work/difference"; } >> "$work/problems"

if [ -s "$work/problems" ] && [ -n "$test_version" ]; then
    echo "${GITHUB_ACTIONS:+::error::}A store that has the test version $last can't update properly:"
    sed 's/^/  - /' "$work/problems"
    echo "See \"Migrations and updates\" in AGENTS.md."
    exit 1
fi

if [ -s "$work/problems" ]; then
    echo "${GITHUB_ACTIONS:+::error::}These migrations break $last, which runs next to this version during an update and after ./slate rollback:"
    sed 's/^/  - /' "$work/problems"
    echo "See \"Migrations and updates\" in AGENTS.md."
    exit 1
fi

if [ -n "$test_version" ]; then
    echo "A store that has the test version $last can update."
else
    echo "The migrations leave everything that $last uses working."
fi
