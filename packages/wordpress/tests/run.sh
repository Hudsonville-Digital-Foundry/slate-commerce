#!/bin/sh
# Tests the plugin on a new WordPress, with a running Slate demo store. Needs
# Docker. Set KEEP=1 to look around afterwards at http://localhost:8080.
set -eu
cd "$(dirname "$0")"

export SLATE_URL="${SLATE_URL:-http://localhost:8000}"
export WORDPRESS_URL=http://localhost:8080

clean() { docker rm -fv slate-wordpress slate-wordpress-db >/dev/null 2>&1 || true; }
clean
[ -n "${KEEP:-}" ] || trap clean EXIT

if ! curl -fs "$SLATE_URL/api/storefront/products/stoneware-mug" >/dev/null; then
    echo "Start a Slate demo store at $SLATE_URL first. docs/trying-slate.md in the repository says how." >&2
    exit 1
fi

docker run -d --name slate-wordpress-db -p 3307:3306 \
    -e MARIADB_DATABASE=wordpress -e MARIADB_USER=wordpress -e MARIADB_PASSWORD=wordpress -e MARIADB_RANDOM_ROOT_PASSWORD=1 \
    mariadb:11 >/dev/null
# It shares the computer's network, because Slate only answers to its own address...
docker run -d --name slate-wordpress --network host \
    -e WORDPRESS_DB_HOST=127.0.0.1:3307 -e WORDPRESS_DB_NAME=wordpress -e WORDPRESS_DB_USER=wordpress -e WORDPRESS_DB_PASSWORD=wordpress \
    -e WORDPRESS_DEBUG=1 -e WORDPRESS_CONFIG_EXTRA="define('WP_DEBUG_DISPLAY', false); define('WP_DEBUG_LOG', '/tmp/debug.log'); define('WP_HTTP_BLOCK_EXTERNAL', getenv('OFFLINE') === '1'); define('WP_ACCESSIBLE_HOSTS', 'localhost');" \
    -e OFFLINE="${OFFLINE:-}" \
    -v "$PWD/../slate-commerce:/var/www/html/wp-content/plugins/slate-commerce:ro" \
    -v "$PWD/woocommerce-stand-in:/var/www/html/wp-content/plugins/woocommerce-stand-in:ro" \
    -v "$PWD/classic-theme:/var/www/html/wp-content/themes/classic-theme:ro" \
    -v "$PWD:/tests:ro" \
    wordpress:php8.3-apache sh -c 'sed -i "s/Listen 80$/Listen 8080/" /etc/apache2/ports.conf; sed -i "s/:80>/:8080>/" /etc/apache2/sites-available/000-default.conf; exec docker-entrypoint.sh apache2-foreground' >/dev/null

for _ in $(seq 60); do
    docker exec slate-wordpress-db healthcheck.sh --connect --innodb_initialized >/dev/null 2>&1 \
        && docker exec slate-wordpress test -f wp-config.php && break
    sleep 1
done

./wp.sh core install --url="$WORDPRESS_URL" --title=Lakeshore --admin_user=admin --admin_password=password --admin_email=admin@example.com --skip-email
./wp.sh rewrite structure '/%postname%/'
./wp.sh plugin activate slate-commerce
# The real WooCommerce when it can be downloaded...
./wp.sh plugin install woocommerce || echo "Using a stand-in for WooCommerce."

if ! ../node_modules/.bin/playwright test --config . --trace "${TRACE:-off}"; then
    echo "What WordPress looked like afterwards:" >&2
    ./wp.sh plugin list >&2
    ./wp.sh option get slate_commerce --format=json >&2
    ./wp.sh rewrite list --fields=match,query | grep slate >&2 || true
    curl -si "$WORDPRESS_URL/product/stoneware-mug/" | head -60 >&2
    exit 1
fi
./wp.sh eval-file /tests/api.php

if docker exec slate-wordpress grep slate-commerce /tmp/debug.log 2>/dev/null; then
    echo "The plugin left messages in PHP's log." >&2
    exit 1
fi
