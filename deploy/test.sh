#!/bin/sh
# Installs a store from a local registry, then updates it while visitors keep
# loading pages, breaks it, goes back and restores it. Needs Docker and an image
# called slate:
#   docker build -t slate . && deploy/test.sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
image=localhost:5555/slate

export SLATE_IMAGE=$image SLATE_RELEASES=http://127.0.0.1:8124 SLATE_DIR="$work/store" SLATE_PORT=8123
export SLATE_DOMAIN=shop.example.com SLATE_STORE_NAME="Robin's Shop" SLATE_CURRENCY=usd SLATE_HTTPS=no SLATE_AUTO_UPDATES=yes

finish() {
    code=$?
    rm -f "$work/visiting"
    [ "$code" = 0 ] || (cd "$work/store" 2>/dev/null && docker compose --profile '*' logs --tail 40) || true
    (cd "$work/store" 2>/dev/null && docker compose --profile '*' down --volumes > /dev/null 2>&1) || true
    docker rm -f slate-test-registry slate-test-releases slate-test-bucket > /dev/null 2>&1 || true
    rm -rf "$work"
    [ "$code" = 0 ] && echo "The installer works." || echo "Failed."
    exit "$code"
}
trap finish EXIT

step() { printf '\n== %s\n' "$*"; }
expect() { [ "$2" = "$3" ] || { echo "$1: expected \"$3\", got \"$2\""; exit 1; }; }
sql() { (cd "$work/store" && docker compose exec -T db psql -qAtU slate -c "$1"); }
files() { (cd "$work/store" && ./slate exec sh -c "$1"); }
answers() { curl -sS -o /dev/null -w '%{http_code}' -H 'Host: shop.example.com' http://127.0.0.1:8123/login 2>&1 || true; }
paused() { files 'if [ -e storage/app/private/paused ]; then echo yes; else echo no; fi'; }
# What Slate does when an owner asks for something, and what cron does every minute.
asks() { files "echo '$*' > updater/requests/request.new && mv updater/requests/request.new updater/requests/request"; }
cron() { sh -c "$(sed -n 's/^\* \* \* \* \* //p' "$work/crontab")"; }
says() { files "sed -n 's/^$1=//p' updater/status/status"; }
# running VERSION: it is the only one, and visitors reach it.
running() {
    expect "Version" "$(grep ^SLATE_VERSION= .env)" "SLATE_VERSION=$1"
    # shellcheck disable=SC2016
    expect "Version that runs" "$(files 'echo $RELEASE')" "$1"
    expect "Slots that run" "$(docker compose --profile '*' ps --services | grep -cE '^(blue|green)$')" 1
    expect "Sign-in page" "$(answers)" 200
}
# Caddy can drop a visit when it takes over a new configuration.
configurations() { docker compose logs http | grep -c 'autosaved config' || true; }
# The pause keeps 8 visitors under 400 visits a second. Docker opens a connection
# for each, and its port stays taken for a minute, so with more than 470 a second
# this machine runs out of its 28,000 ports.
visit() {
    : > "$work/visits"
    touch "$work/visiting"
    for _ in 1 2 3 4 5 6 7 8; do
        while [ -e "$work/visiting" ]; do printf '%s\n' "$(answers)" >> "$work/visits"; sleep 0.02; done &
    done
}
# Everyone who came since visit saw the store, or what else is given.
visited() {
    rm "$work/visiting"
    wait
    expect "Visits that failed" "$(grep -vcE "^(200${1:+|$1})\$" "$work/visits" || true)" 0
    echo "$(wc -l < "$work/visits") visits, and all of them saw the store${1:+ or the page that says it is closed}."
}

mkdir -p "$work/bin" "$work/releases/download"
# Leaves the real crontab alone.
cat > "$work/bin/crontab" <<END
#!/bin/sh
if [ "\$1" = -l ]; then cat "$work/crontab"; else cat > "$work/crontab.new" && mv "$work/crontab.new" "$work/crontab"; fi
END
chmod 755 "$work/bin/crontab"
PATH=$work/bin:$PATH

cat > "$work/releases/Caddyfile" <<END
:8124 {
    root * /releases
    redir /latest /{file./releases/latest}
    respond /tag/* released
    respond /releases "every release"
    file_server
}
END
publish() { echo "tag/$1" > "$work/releases/latest"; }
# GitHub sends visitors to the whole list when there are only test versions.
echo releases > "$work/releases/latest"
chmod -R a+rX "$work"
docker run -d --name slate-test-releases -p 127.0.0.1:8124:8124 -v "$work/releases:/releases:ro" \
    caddy:2.11.9-alpine caddy run --config /releases/Caddyfile > /dev/null
docker run -d --name slate-test-registry -p 127.0.0.1:5555:5000 registry:2 > /dev/null

# v0.0.1 doesn't know several stores, v0.0.3 and v2.0.0 can't update the database, and v0.0.4 never answers.
for version in v0.0.1-beta.1 v0.0.1 v0.0.2 v0.0.3 v0.0.4 v1.0.0 v2.0.0; do
    # shellcheck disable=SC2016
    case $version in
        v0.0.1) entrypoint='ENTRYPOINT ["sh", "-c", "[ \"$1\" != stores:list ] && [ \"$1\" != storage:show ] || exit 1; [ \"$1\" = migrate:status ] || exec ./slate \"$@\"; ./slate \"$@\" | sed \"/email_accounts/s/$/, not registered/\"", "sh"]' ;;
        v0.0.3 | v2.0.0) entrypoint='ENTRYPOINT ["false"]' ;;
        v0.0.4) entrypoint='ENTRYPOINT ["sh", "-c", "[ \"$1\" != migrate ] || exec ./slate migrate --force; sleep 600", "sh"]' ;;
        *) entrypoint= ;;
    esac
    printf 'FROM slate\nENV RELEASE=%s\n%s\n' "$version" "$entrypoint" | docker build -q -t "$image:$version" - > /dev/null
    docker push -q "$image:$version" > /dev/null
    mkdir -p "$work/releases/download/$version"
    cp "$here/compose.yaml" "$here/slate" "$work/releases/download/$version/"
    echo "# $version" >> "$work/releases/download/$version/compose.yaml"
done

step Install
SLATE_VERSION=v0.0.1-beta.1 sh "$here/install.sh" < /dev/null | tee "$work/installed"
link=$(sed -n 's#^  https://shop.example.com##p' "$work/installed")
expect "The link for the first account" "${link%/*}" /admin/first-account
curl -sS -H 'Host: shop.example.com' "http://127.0.0.1:8123$link" | grep -q '"works":true' || { echo "The link for the first account doesn't work."; exit 1; }
cd "$work/store"
running v0.0.1-beta.1
expect "Permissions of .env" "$(stat -c %a .env)" 600
expect "Automatic updates" "$(grep -c "'$work/store/slate' update --auto" "$work/crontab")" 1
expect "Automatic updates and updates in the admin" "$(says AUTOMATIC) $(says ADMIN)" "on on"
files 'echo changed > updater/status/status' && { echo "Slate can change what the server says."; exit 1; }
SLATE_VERSION=v0.0.1 sh "$here/install.sh" < /dev/null && { echo "It installed twice."; exit 1; }

step Go from a test version to the release
expect "What an automatic update does without a release" "$(./slate update --auto 2>&1)" ""
./slate update && { echo "It updated without a release."; exit 1; }
publish v0.0.1
./slate update --auto
running v0.0.1-beta.1
./slate update
running v0.0.1
./slate rollback && { echo "It went back to a test version."; exit 1; }
./slate update v0.0.1-beta.1 && { echo "It updated to a test version of what it has."; exit 1; }
publish v0.0.2

step Convert videos
files 'nice -n 19 ffmpeg -v error -f lavfi -i testsrc2=d=1 -c:v libx264 -pix_fmt yuv420p -c:a aac /tmp/video.mp4'
files 'ffmpeg -v error -i /tmp/video.mp4 -c:v libwebp_anim /tmp/video.webp && ffmpeg -v error -i /tmp/video.mp4 -c:v libwebp -frames:v 1 /tmp/cover.webp'
for part in libwebp_anim zscale tonemap; do
    files "{ ffmpeg -v error -encoders; ffmpeg -v error -filters; } | grep -qw $part" || { echo "ffmpeg has no $part"; exit 1; }
done
expect "Video" "$(files 'ffprobe -v error -show_entries stream=codec_name -of csv=p=0 /tmp/video.mp4')" h264

step Measure within the limits of a container
printf 'services:\n  blue: &limits\n    mem_limit: 512m\n    cpus: 0.5\n  green: *limits\n' > compose.override.yaml
./slate restart
tries=0
until [ "$(sql "select count(*) from system_samples where own_cpu >= 0 and own_memory > 0 and memory_limit = 536870912 and cpu_limit = 0.5")" != 0 ]; do
    tries=$((tries + 1))
    [ "$tries" -lt 30 ] || { sql "select * from system_samples"; echo "The monitor doesn't see the limits."; exit 1; }
    sleep 2
done
rm compose.override.yaml
./slate restart

step Back up
sql "insert into collections (title, handle, description, created_at, updated_at) values ('Kept', 'kept', '', now(), now())"
files 'mkdir -p storage/app/public && echo kept > storage/app/public/kept.txt'
key=$(grep ^APP_KEY= .env)
./slate backup
backup=$(ls backups/slate-*.tar.gz)
expect "Permissions of the backup" "$(stat -c %a "$backup")" 600
cp "$backup" "$work/kept.tar.gz"
backup=$work/kept.tar.gz

step Copy backups to another place
# Takes whatever is put in it, a part at a time, like a storage service does.
cat > "$work/bucket.py" <<'END'
import http.server, os, urllib.parse

class Bucket(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def answer(self, status, body=b"", **headers):
        self.send_response(status)
        for name, value in headers.items():
            self.send_header(name, value)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(body)

    def handle_one(self):
        address = urllib.parse.urlsplit(self.path)
        file, query = "/files/" + "/".join(address.path.split("/")[2:]), urllib.parse.parse_qs(address.query, keep_blank_values=True)
        body = self.rfile.read(int(self.headers.get("Content-Length") or 0))
        if "Authorization" not in self.headers or os.path.exists("/files/closed"):
            return self.answer(403)
        os.makedirs(os.path.dirname(file), exist_ok=True)
        if self.command == "POST" and "uploads" in query:
            open(file + ".parts", "wb").close()
            return self.answer(200, b"<InitiateMultipartUploadResult><UploadId>1</UploadId></InitiateMultipartUploadResult>")
        if self.command == "POST":
            os.rename(file + ".parts", file)
            return self.answer(200, b"<CompleteMultipartUploadResult><ETag>1</ETag></CompleteMultipartUploadResult>")
        if self.command == "PUT":
            with open(file + ".parts" if "partNumber" in query else file, "ab" if "partNumber" in query else "wb") as f:
                f.write(body)
            return self.answer(200, ETag='"1"')
        if self.command == "DELETE":
            if os.path.exists(file):
                os.remove(file)
            return self.answer(204)
        self.answer(404)

    do_GET = do_HEAD = do_PUT = do_POST = do_DELETE = handle_one

http.server.ThreadingHTTPServer(("", 9000), Bucket).serve_forever()
END
mkdir "$work/bucket"
chmod 777 "$work/bucket"
chmod a+r "$work/bucket.py"
docker run -d --name slate-test-bucket --user "$(id -u)" --network "$(docker inspect --format '{{range $name, $_ := .NetworkSettings.Networks}}{{$name}}{{end}}' "$(docker compose ps -q db)")" \
    -v "$work/bucket.py:/bucket.py:ro" -v "$work/bucket:/files" python:3.13-alpine python /bucket.py > /dev/null
files 'head -c 20000000 /dev/urandom > storage/app/public/large'
# An owner saves the bucket in the admin, which encrypts its keys.
cat > "$work/owner.py" <<'END'
import json, sys, urllib.error, urllib.parse, urllib.request

class Stay(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *_):
        return None

browser, cookies = urllib.request.build_opener(Stay), {}

def ask(method, page, data=None):
    request = urllib.request.Request("http://127.0.0.1:8123" + page, method=method, data=data and json.dumps(data).encode(), headers={
        "Host": "shop.example.com", "X-Forwarded-Proto": "https", "Accept": "application/json", "Content-Type": "application/json",
        "Origin": "https://shop.example.com", "Cookie": "; ".join(f"{name}={value}" for name, value in cookies.items()),
        "X-XSRF-TOKEN": urllib.parse.unquote(cookies.get("XSRF-TOKEN", "")),
    })
    try:
        answer = browser.open(request)
    except urllib.error.HTTPError as error:
        answer = error
    for cookie in answer.headers.get_all("Set-Cookie") or []:
        name, _, value = cookie.split(";")[0].partition("=")
        cookies[name] = value
    body = answer.read().decode()
    if answer.status >= 400:
        sys.exit(f"{method} {page}: {answer.status} {body[:500]}")
    return body

link = sys.argv[1]
ask("GET", link)
ask("POST", link, {"name": "Robin", "email": "robin@example.com", "password": "correct horse battery staple 42"})
for folder in "one", "two":
    ask("POST", "/admin/backups/places", {"name": "backups", "endpoint": "http://slate-test-bucket:9000", "region": "auto", "path_style": True,
        "access_key": "key", "secret_key": "secret", "folder": folder, "keep": 1 if folder == "one" else None, "encrypted": folder == "one"})
ask("PUT", "/admin/backups/plan", {"enabled": True, "every_hours": 24, "hour": 2, "time_zone": "America/Detroit", "keep": 2})
print(json.loads(ask("GET", "/admin/backups/key"))["key"])
END
recovery=$(python3 "$work/owner.py" "$(./slate setup:link | sed 's#^https://shop.example.com##')")
copies() { sql "select string_agg(status, ' ' order by b.id, c.backup_place_id) from backup_copies c join backups b on b.id = c.backup_id"; }
sleep 1
asks backup 2
cron
expect "State" "$(says BACKUP_STATE)" "done"
expect "Copies" "$(copies)" "done done"
newest=$(ls backups/slate-*.tar.gz | tail -n 1)
cp "$work/bucket/one/${newest##*/}.age" "$work/kept.tar.gz.age"
{ echo "$recovery"; cat "$work/kept.tar.gz.age"; } | docker compose run --rm -T --no-deps migrate backups:open | cmp - "$newest"
SLATE_RECOVERY_KEY=ABCDE-ABCDE-ABCDE-ABCDE-ABCDE ./slate restore "$work/kept.tar.gz.age" --yes && { echo "It opened a copy with the wrong key."; exit 1; }
expect "What is left of it" "$(ls -d .restore.* 2> /dev/null)" ""
cmp "$newest" "$work/bucket/two/${newest##*/}"
sleep 1
./slate backup --keep 2
expect "Copies" "$(copies)" "deleted done done done"
expect "Backups in the place that keeps one" "$(ls "$work/bucket/one" | wc -l | tr -d ' ')" 1
expect "Backups that are still here" "$(sql 'select count(*) from backups where on_server')" "$(ls backups/slate-*.tar.gz | wc -l | tr -d ' ')"
touch "$work/bucket/closed"
sleep 1
asks backup 3
cron && { echo "A backup that wasn't copied counts as done."; exit 1; }
expect "State" "$(says BACKUP_STATE)" failed
expect "Copies" "$(copies)" "deleted done done done failed failed"
rm "$work/bucket/closed"
sql "alter table backups rename to hidden"
sleep 1
asks backup 3
cron && { echo "A backup that Slate couldn't take note of counts as done."; exit 1; }
expect "State" "$(says BACKUP_STATE)" failed
sql "alter table hidden rename to backups"
sql "delete from backup_places"
docker rm -f slate-test-bucket > /dev/null
files 'rm storage/app/public/large'

step Update at night while visitors keep coming
before=$(configurations)
visit
./slate update --auto > "$work/output" 2>&1
visited
running v0.0.2
expect "Times that the new container was replaced" "$(grep -c 'green-1 *Recreate' "$work/output" || true)" 0
expect "compose.yaml" "$(tail -n 1 compose.yaml)" "# v0.0.2"
container=$(docker compose ps -q green)
docker compose up -d --wait
expect "Container after another start" "$(docker compose ps -q green)" "$container"
./slate update v0.0.1 && { echo "It went back to an older version."; exit 1; }

step Change a setting while visitors keep coming
sed -i 's/^APP_NAME=.*/APP_NAME=Renamed/' .env
visit
./slate restart > "$work/output" 2>&1
visited
expect "Times that the new container was replaced" "$(grep -c 'blue-1 *Recreate' "$work/output" || true)" 0
running v0.0.2
# shellcheck disable=SC2016
expect "Setting" "$(files 'echo $APP_NAME')" Renamed

step Update to versions that fail while visitors keep coming
visit
for version in v0.0.3 v0.0.4; do
    ./slate update $version && { echo "A broken version was installed."; exit 1; }
    running v0.0.2
    expect "compose.yaml" "$(tail -n 1 compose.yaml)" "# v0.0.2"
done
publish v0.0.4
expect "What an automatic update does with a version that failed" "$(./slate update --auto 2>&1)" ""
visited

step Go back while visitors keep coming
sql "insert into collections (title, handle, description, created_at, updated_at) values ('Since', 'since', '', now(), now())"
# A migration that the older version doesn't know...
sql "insert into migrations (migration, batch) values ('2099_01_01_000000_newer', 99)"
sql "insert into stores (name, url, site_url, email, reply_to, created_at, updated_at) values ('Second', 'https://second.example.com', '', '', '', now(), now())"
./slate rollback && { echo "It went back to a version that mixes the stores."; exit 1; }
running v0.0.2
sql "delete from stores where name = 'Second'"
sql "insert into stored_images (path, disk, width, height, widths, cleaned, created_at, updated_at) values ('products/a.jpg', 's3', 0, 0, '[]', true, now(), now())"
./slate rollback && { echo "It went back to a version that can't find the images."; exit 1; }
running v0.0.2
sql "delete from stored_images"
sql "insert into videos (path, disk, used_at, sizes, created_at, updated_at) values ('products/a.mp4', 's3', now(), '[]', now(), now())"
./slate rollback && { echo "It went back to a version that can't find the videos."; exit 1; }
running v0.0.2
sql "delete from videos"
sql "insert into email_accounts (purpose, service, sender, settings, created_at, updated_at) values ('main', 'resend', 'shop@example.com', '', now(), now())"
./slate rollback && { echo "It went back to a version that can't send email."; exit 1; }
running v0.0.2
sql "delete from email_accounts"
visit
./slate rollback
visited
running v0.0.1
expect "Configurations of the proxy since the first update" "$(configurations)" "$before"
expect "What came since the update" "$(sql "select count(*) from collections where handle = 'since'")" 1
./slate start
./slate rollback && { echo "It went back twice."; exit 1; }
publish v0.0.2
./slate update --auto
running v0.0.1
./slate update
running v0.0.2

step Update from the admin while visitors keep coming
./slate rollback
running v0.0.1
cron && { echo "It did something without a request."; exit 1; }
visit
asks update v0.0.2
cron
visited
running v0.0.2
expect "State" "$(says STATE)" "done"
expect "Version to go back to" "$(says PREVIOUS)" v0.0.1
asks update v0.0.4
cron && { echo "A broken version was installed."; exit 1; }
running v0.0.2
expect "State" "$(says STATE)" failed
expect "Reason" "$(says MESSAGE | cut -c 1-28)" "The update to v0.0.4 failed,"
asks updates off
cron
expect "Automatic updates" "$(grep -c 'update --auto' "$work/crontab" || true) $(says AUTOMATIC)" "0 off"
asks updates on
cron
expect "Automatic updates" "$(grep -c 'update --auto' "$work/crontab") $(says AUTOMATIC)" "1 on"

step Refuse what the admin never asks for
for what in 'update v0.0.1' 'update ../v0.0.2' 'update v0.0.9/../v0.0.4' 'update v0.0.9;touch broken' 'restore backups' 'rollback' 'backup' 'backup 0' 'backup 5 6' 'backup ../5'; do
    asks "$what"
    cron && { echo "It did: $what"; exit 1; }
    expect "Requests that are left" "$(ls updater/requests)" ""
done
files 'ln -s /etc/hostname updater/requests/request'
cron && { echo "It followed a link."; exit 1; }
running v0.0.2

step Take over folders that Docker made
docker run --rm -v "$work/store:/store" caddy:2.11.9-alpine sh -c 'rm -rf /store/updater && mkdir -p /store/updater/status /store/updater/requests'
./slate restart
asks update v0.0.2
cron
expect "Requests that are left" "$(ls updater/requests)" ""

step Leave a new major version to the owner
publish v1.0.0
./slate update --auto
running v0.0.2
visit
# What a storefront on another website sees while the store is closed...
while [ -e "$work/visiting" ]; do
    curl -si -H 'Host: shop.example.com' http://127.0.0.1:8123/api/storefront/store > "$work/answer" || true
    if grep -q ' 503' "$work/answer"; then
        mv "$work/answer" "$work/closed"
        curl -s -X POST -H 'Host: shop.example.com' http://127.0.0.1:8123/login > "$work/page" || true
        curl -si -X OPTIONS -H 'Host: shop.example.com' http://127.0.0.1:8123/api/storefront/carts > "$work/preflight" || true
        break
    fi
done &
./slate update
visited 503
running v1.0.0
expect "Visits while the store was closed" "$(grep -c '^503$' "$work/visits" | sed 's/^[1-9][0-9]*$/some/')" some
expect "Message to storefronts" "$(tail -n 1 "$work/closed" | cut -c 1-45)" '{"message":"The store is closed for a moment.'
expect "Who may read it" "$(grep -ic '^access-control-allow-origin: \*' "$work/closed")" 1
expect "Answer to the browser's question before a change" "$(head -n 1 "$work/preflight" | grep -o 204)" 204
expect "Page" "$(grep -c '<h1>Back in a moment</h1>' "$work/page")" 1
./slate rollback && { echo "It went back to another major version."; exit 1; }
expect "Images" "$(docker image ls --format '{{.Tag}}' "$image")" v1.0.0

step Put everything back when a new major version fails
sql "insert into collections (title, handle, description, created_at, updated_at) values ('Last', 'last', '', now(), now())"
visit
./slate update v2.0.0 && { echo "A broken version was installed."; exit 1; }
visited 503
running v1.0.0
expect "What came just before the update" "$(sql "select count(*) from collections where handle = 'last'")" 1
expect "Paused" "$(paused)" no
publish v2.0.0
expect "What an automatic update does with it" "$(./slate update --auto 2>&1)" ""

step Show the page when Slate is down
docker compose stop "$(docker compose ps --services | grep -E '^(blue|green)$')"
expect "Status" "$(answers)" 503
./slate start
running v1.0.0

step Restore
echo broken > "$work/broken.tar.gz"
./slate restore "$work/broken.tar.gz" --yes && { echo "It restored a broken file."; exit 1; }
sql "delete from collections"
files 'rm storage/app/public/kept.txt'
sed -i 's/^APP_KEY=.*/APP_KEY=lost/' .env
tar -xzf "$backup" -C "$work" database.dump files.tar env compose.yaml slate
printf '#!/bin/sh\n' > "$work/slate"
tar -czf "$work/older.tar.gz" -C "$work" database.dump files.tar env compose.yaml slate
rm "$work/database.dump" "$work/files.tar" "$work/env" "$work/compose.yaml" "$work/slate"
./slate restore "$work/older.tar.gz" --yes && { echo "It restored a version that can't start paused."; exit 1; }
running v1.0.0
./slate restore "$backup" --yes
running v0.0.1
expect "Paused" "$(paused)" yes
expect "When the backup was made" "$(files 'cat storage/app/private/paused' | cut -c 1-10)" "$(tar -tvzf "$backup" --utc --full-time database.dump | grep -oE '[0-9]{4}-[0-9]{2}-[0-9]{2}')"
expect "Status" "$(./slate status 2>&1 | grep -c 'This store is paused')" 1
./slate resume
expect "Paused" "$(paused)" no
expect "Key" "$(grep ^APP_KEY= .env)" "$key"
expect "Collection" "$(sql 'select title from collections')" Kept
expect "File" "$(files 'cat storage/app/public/kept.txt')" kept
./slate update --auto
running v0.0.1
SLATE_RECOVERY_KEY=$recovery ./slate restore --live "$work/kept.tar.gz.age" --yes
running v0.0.1
expect "Paused" "$(paused)" no
# This backup came with its places, and the bucket is gone...
sql "delete from backup_places"

step Tell visitors apart behind another web server
# left ADDRESSES prints how many requests a visitor has left this minute.
left() { curl -sS -H 'Host: shop.example.com' -H "X-Forwarded-For: $1" -o /dev/null -w '%header{x-ratelimit-remaining}' http://127.0.0.1:8123/api/storefront/store; }
first=$(left 203.0.113.1)
expect "Another visitor" "$(left 203.0.113.2)" "$first"
# Visitors can send anything, and only the last address comes from the web server in front.
expect "The first visitor with a made-up address" "$(left '198.51.100.7, 203.0.113.1')" "$((first - 1))"

step Run a storefront next to Slate
cat > "$work/Storefront" <<END
:4321 {
    handle /store {
        rewrite * /api/storefront/store
        reverse_proxy http://slate:8000 {
            header_up X-Forwarded-Host shop.example.com
        }
    }
    handle / {
        respond "Our own shop for {header.X-Forwarded-Host}"
    }
    handle /long {
        header Content-Type text/html
        respond "$(printf '%0600d' 0)"
    }
    handle {
        respond "Nothing here" 404
    }
}
END
chmod a+r "$work/Storefront"
cat > compose.override.yaml <<END
services:
  storefront:
    image: caddy:2.11.9-alpine
    command: caddy run --adapter caddyfile --config /Storefront
    volumes: ["$work/Storefront:/Storefront:ro"]
END
echo STOREFRONT_SERVER=http://storefront:4321 >> .env
shows() { page=$1; shift; curl -sS -H 'Host: shop.example.com' "$@" "http://127.0.0.1:8123$page"; }
./slate start
./slate restart
expect "Front page" "$(shows /)" "Our own shop for shop.example.com"
expect "Missing page" "$(shows /nothing)" "Nothing here"
expect "Compression" "$(shows /long -H 'Accept-Encoding: gzip' -o /dev/null -w '%header{content-encoding}')" gzip
expect "What the storefront reads from Slate" "$(shows /store | grep -c '"currency":"USD"')" 1
expect "Sign-in page" "$(answers)" 200
visit
./slate update v0.0.2
visited
expect "Front page after an update" "$(shows /)" "Our own shop for shop.example.com"
sed -i '/^STOREFRONT_SERVER=/d' .env
rm compose.override.yaml
./slate restart

step Handle HTTPS
sed -i 's/^COMPOSE_PROFILES=http,/COMPOSE_PROFILES=https,/; s/shop.example.com/shop.localhost/' .env
# This machine may already use ports 80 and 443...
printf 'services:\n  https:\n    ports: !override ["127.0.0.1:8443:443"]\n' > compose.override.yaml
./slate restart
expect "Sign-in page" "$(curl -ksS --retry 10 --retry-all-errors --connect-to shop.localhost:443:127.0.0.1:8443 -o /dev/null -w '%{http_code}' https://shop.localhost/login)" 200
expect "Proxies" "$(docker compose --profile '*' ps --services | grep -E '^https?$')" https

step Turn updates by themselves and in the admin off
./slate updates off
./slate admin-updates off
expect "Updates in the admin" "$(says ADMIN)" off
expect "Automatic updates" "$(cat "$work/crontab")" ""

step Keep the newest backup
sleep 1
./slate backup --keep 1
expect "Backups" "$(ls backups/slate-*.tar.gz | wc -l | tr -d ' ')" 1
expect "Leftovers" "$(find . -name '.*.??????' | wc -l | tr -d ' ')" 0
