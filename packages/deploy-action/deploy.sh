#!/usr/bin/env bash
# Zips a built site and sends it to Slate. action.yml runs this on GitHub, and it works
# anywhere else that has bash, curl, jq, and zip.
set -euo pipefail

url=${SLATE_DEPLOY_URL:-}
key=${SLATE_DEPLOY_KEY:-}
folder=${SLATE_DEPLOY_FOLDER:-dist}
note=${SLATE_DEPLOY_NOTE:-}

fail() {
    if [ -n "${GITHUB_ACTIONS:-}" ]; then echo "::error title=The site wasn't deployed::$1"; else echo "$1" >&2; fi
    exit 1
}

url=${url%/}
[ -n "$url" ] || fail "Say where your store is, such as https://shop.example.com."
# Without https only for this computer, and not for an address that starts the same, such as localhost.example.com.
[[ $url =~ ^(https://.+|http://(localhost|127\.0\.0\.1)(:[0-9]+)?(/.*)?)$ ]] ||
    fail "The store's address has to start with https://, so that nobody can read the key on its way there."
[ -n "$key" ] || fail "There is no API key. Add it as a secret of this repository. GitHub doesn't give secrets to pull requests from forks."
[ -d "$folder" ] || fail "There is no folder called $folder. Build the site first, or set the folder that your build makes."
[ -f "$folder/index.html" ] || fail "There is no index.html in $folder. Set the folder that your build makes."

if [ -z "$note" ] && commit=$(git log -1 --format='%s (%h)' 2> /dev/null); then
    note=$commit
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
(cd "$folder" && zip -qr "$work/site.zip" .)

size=$(wc -c < "$work/site.zip")
[ "$size" -le $((255 * 1024 * 1024)) ] || fail "The zipped site is $((size / 1024 / 1024)) MB. Slate takes up to 255 MB."

# The key goes in a file, because other programs can read what's on a command line.
printf 'header = "Authorization: Bearer %s"\n' "$key" > "$work/key"

echo "Sending $((size / 1024)) KB to $url"
status=$(curl --silent --show-error --config "$work/key" --header 'Accept: application/json' \
    --form "site=@$work/site.zip;type=application/zip" --form-string "note=$note" \
    --retry 4 --retry-connrefused --connect-timeout 20 --max-time 900 \
    --output "$work/answer" --write-out '%{http_code}' "$url/api/admin/site/releases") ||
    fail "Slate didn't answer at $url. GitHub has to be able to reach it from the internet."

if [ "$status" != 201 ]; then
    reason=$(jq -r '.message // empty' "$work/answer" 2> /dev/null | head -n 1) || reason=
    case $status in
        3??) reason="This address leads somewhere else. Use Slate's own address, the one its admin is on." ;;
        413) reason=${reason:-"The site is larger than the server, or a service in front of it such as Cloudflare, takes at once."} ;;
    esac
    fail "Slate answered with $status. $reason"
fi

release=$(jq -r .id "$work/answer")
echo "Release $release is live at $url"
[ -z "${GITHUB_OUTPUT:-}" ] || echo "release=$release" >> "$GITHUB_OUTPUT"
[ -z "${GITHUB_STEP_SUMMARY:-}" ] || echo "Release $release is live at $url" >> "$GITHUB_STEP_SUMMARY"
