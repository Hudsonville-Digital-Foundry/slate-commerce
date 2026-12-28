#!/bin/sh
# Starts a new demo store, runs the store tests against it, and stops it again. What
# you add goes to Playwright, such as "payment" for one file. Needs an empty Postgres
# database at DATABASE_URL.
#
# A stand-in takes Stripe's place. To pay on Stripe's own page instead, set
# SLATE_E2E_STRIPE_KEY to a key that starts with sk_test_. That needs Docker too.
set -eu
cd "$(dirname "$0")/../.."

: "${DATABASE_URL:?Set it to an empty Postgres database.}"
work=$(mktemp -d)
key=${SLATE_E2E_STRIPE_KEY:-}
module=github.com/hudsonville-digital-foundry/slate-commerce/modules/stripe

export APP_ENV=local APP_URL=http://localhost:8000 STORE_CURRENCY=USD STOREFRONT_URL='' MAIL_MAILER=log LOG_CHANNEL=stderr
export SLATE_E2E_URL=$APP_URL SLATE_E2E_SHOP_URL=$APP_URL
export SLATE_E2E_EMAIL=owner@example.com SLATE_E2E_PASSWORD=password SLATE_E2E_ALL_MODULES=true

finish() {
    code=$?
    docker rm -f slate-e2e-stripe > /dev/null 2>&1 || true
    # shellcheck disable=SC2046
    kill $(cat "$work"/*.pid 2> /dev/null) 2> /dev/null || true
    if [ "$code" != 0 ]; then
        echo "== What the store logged last"
        for log in "$work"/*.log; do echo "-- $log"; grep -v /build/assets/ "$log" | tail -n 60; done
    fi
    rm -rf "$work"
    exit "$code"
}
trap finish EXIT

# start NAME COMMAND...: runs it in the background.
start() {
    name=$1
    shift
    "$@" > "$work/$name.log" 2>&1 &
    echo $! > "$work/$name.pid"
}
answers() { curl --fail --silent --output /dev/null --retry 60 --retry-delay 1 --retry-all-errors "$1"; }

if [ -n "$key" ]; then
    case $key in sk_test_*) ;; *) echo "SLATE_E2E_STRIPE_KEY has to start with sk_test_." >&2; exit 1 ;; esac
    go build -o "$work/slate" .
    # Stripe can't reach this computer, so its own tool passes the webhooks on.
    export STRIPE_API_KEY="$key"
    stripe=stripe/stripe-cli:v1.57.0
    SLATE_E2E_STRIPE_WEBHOOK_SECRET=$(docker run --rm -e STRIPE_API_KEY "$stripe" listen --print-secret)
    start stripe docker run --rm --name slate-e2e-stripe --network host -e STRIPE_API_KEY "$stripe" listen \
        --events checkout.session.completed,checkout.session.expired \
        --forward-to "$APP_URL/api/webhooks/payments/stripe"
else
    go build -ldflags "-X $module.apiURL=http://localhost:8010/v1" -o "$work/slate" .
    export SLATE_E2E_STRIPE_KEY=sk_test_stand_in
    SLATE_E2E_STRIPE_WEBHOOK_SECRET=whsec_stand_in
fi
export SLATE_E2E_STRIPE_WEBHOOK_SECRET
# GitHub shows the logs to everyone.
[ -z "${GITHUB_ACTIONS:-}" ] || echo "::add-mask::$SLATE_E2E_STRIPE_WEBHOOK_SECRET"

[ -n "$key" ] || start stripe node tests/e2e/support/stripe-stand-in.ts

APP_KEY=$("$work/slate" key:generate --show | tail -n 1)
export APP_KEY
"$work/slate" migrate --force
"$work/slate" db:seed demo
start slate "$work/slate"
answers "$APP_URL/api/storefront/store"

SLATE_URL=$APP_URL npm run build --prefix templates/astro
"$work/slate" site:deploy templates/astro/dist

npx playwright test --config tests/e2e "$@"
