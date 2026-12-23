#!/bin/sh
# Installs a store from a local registry, then backs it up, updates it, breaks
# it and restores it. Needs Docker and an image called slate:
#   docker build -t slate . && deploy/test.sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
image=localhost:5555/slate

export SLATE_IMAGE=$image SLATE_RELEASES="file://$work/releases" SLATE_DIR="$work/store" SLATE_PORT=8123
export SLATE_DOMAIN=shop.example.com SLATE_STORE_NAME="Robin's Shop" SLATE_CURRENCY=usd SLATE_HTTPS=no

finish() {
    code=$?
    [ "$code" = 0 ] || (cd "$work/store" 2>/dev/null && docker compose logs --tail 40) || true
    (cd "$work/store" 2>/dev/null && docker compose down --volumes > /dev/null 2>&1) || true
    docker rm -f slate-test-registry > /dev/null 2>&1 || true
    rm -rf "$work"
    [ "$code" = 0 ] && echo "The installer works." || echo "Failed."
    exit "$code"
}
trap finish EXIT

step() { printf '\n== %s\n' "$*"; }
expect() { [ "$2" = "$3" ] || { echo "$1: expected \"$3\", got \"$2\""; exit 1; }; }
sql() { (cd "$work/store" && docker compose exec -T db psql -qAtU slate -c "$1"); }
files() { (cd "$work/store" && docker compose exec -T slate sh -c "$1"); }
answers() { curl -fsS -o /dev/null -w '%{http_code}' -H 'Host: shop.example.com' http://127.0.0.1:8123/login; }

docker run -d --name slate-test-registry -p 127.0.0.1:5555:5000 registry:2 > /dev/null
printf 'FROM slate\nENTRYPOINT ["false"]\n' | docker build -q -t "$image:v0.0.3" - > /dev/null
for version in v0.0.1 v0.0.2 v0.0.3; do
    [ "$version" = v0.0.3 ] || docker tag slate "$image:$version"
    docker push -q "$image:$version" > /dev/null
    mkdir -p "$work/releases/download/$version"
    cp "$here/compose.yaml" "$here/slate" "$work/releases/download/$version/"
done

step Install
SLATE_VERSION=v0.0.1 sh "$here/install.sh" < /dev/null
cd "$work/store"
expect "Sign-in page" "$(answers)" 200
expect "Permissions of .env" "$(stat -c %a .env)" 600
SLATE_VERSION=v0.0.1 sh "$here/install.sh" < /dev/null && { echo "It installed twice."; exit 1; }

step Convert videos
files 'nice -n 19 ffmpeg -v error -f lavfi -i testsrc2=d=1 -c:v libx264 -pix_fmt yuv420p -c:a aac /tmp/video.mp4'
files 'ffmpeg -v error -i /tmp/video.mp4 -c:v libwebp_anim /tmp/video.webp && ffmpeg -v error -i /tmp/video.mp4 -c:v libwebp -frames:v 1 /tmp/cover.webp'
for part in libwebp_anim zscale tonemap; do
    files "{ ffmpeg -v error -encoders; ffmpeg -v error -filters; } | grep -qw $part" || { echo "ffmpeg has no $part"; exit 1; }
done
expect "Video" "$(files 'ffprobe -v error -show_entries stream=codec_name -of csv=p=0 /tmp/video.mp4')" h264

step Measure within the limits of a container
printf 'services:\n  slate:\n    mem_limit: 512m\n    cpus: 0.5\n' > compose.override.yaml
docker compose up -d --wait slate
tries=0
until [ "$(sql "select count(*) from system_samples where own_cpu >= 0 and own_memory > 0 and memory_limit = 536870912 and cpu_limit = 0.5")" != 0 ]; do
    tries=$((tries + 1))
    [ "$tries" -lt 30 ] || { sql "select * from system_samples"; echo "The monitor doesn't see the limits."; exit 1; }
    sleep 2
done
rm compose.override.yaml
docker compose up -d --wait slate

step Back up
sql "insert into collections (title, handle, description, created_at, updated_at) values ('Kept', 'kept', '', now(), now())"
files 'mkdir -p storage/app/public && echo kept > storage/app/public/kept.txt'
key=$(grep ^APP_KEY= .env)
./slate backup
backup=$(ls backups/slate-*.tar.gz)
expect "Permissions of the backup" "$(stat -c %a "$backup")" 600

step Update
sleep 1
./slate update v0.0.2
expect "Version" "$(grep ^SLATE_VERSION= .env)" SLATE_VERSION=v0.0.2
expect "Sign-in page" "$(answers)" 200
./slate update v0.0.1 && { echo "It went back to an older version."; exit 1; }

step Update to a version that fails
sleep 1
./slate update v0.0.3 && { echo "A broken version was installed."; exit 1; }
expect "Version" "$(grep ^SLATE_VERSION= .env)" SLATE_VERSION=v0.0.2
expect "Sign-in page" "$(answers)" 200

step Restore
echo broken > "$work/broken.tar.gz"
./slate restore "$work/broken.tar.gz" --yes && { echo "It restored a broken file."; exit 1; }
sql "delete from collections"
files 'rm storage/app/public/kept.txt'
sed -i 's/^APP_KEY=.*/APP_KEY=lost/' .env
./slate restore "$backup" --yes
expect "Version" "$(grep ^SLATE_VERSION= .env)" SLATE_VERSION=v0.0.1
expect "Key" "$(grep ^APP_KEY= .env)" "$key"
expect "Collection" "$(sql 'select title from collections')" Kept
expect "File" "$(files 'cat storage/app/public/kept.txt')" kept
expect "Sign-in page" "$(answers)" 200

step Keep the newest backup
sleep 1
./slate backup --keep 1
expect "Backups" "$(ls backups/slate-*.tar.gz | wc -l | tr -d ' ')" 1
expect "Leftovers" "$(find . -name '.*.??????' | wc -l | tr -d ' ')" 0
