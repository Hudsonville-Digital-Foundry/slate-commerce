<?php
// The pages stay, because they may hold the merchant's own words.

defined( 'WP_UNINSTALL_PLUGIN' ) || exit;

delete_option( 'slate_commerce' );
delete_option( 'slate_commerce_routes' );
delete_option( 'slate_commerce_cache' );
