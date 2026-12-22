#!/bin/sh
# Runs WP-CLI on the WordPress that run.sh started.
exec docker run --rm --network host --user 33:33 --volumes-from slate-wordpress -e HOME=/tmp \
    -e WORDPRESS_DB_HOST=127.0.0.1:3307 -e WORDPRESS_DB_NAME=wordpress -e WORDPRESS_DB_USER=wordpress -e WORDPRESS_DB_PASSWORD=wordpress \
    wordpress:cli wp "$@"
