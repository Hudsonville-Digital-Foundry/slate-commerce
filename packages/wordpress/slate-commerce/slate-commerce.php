<?php
/**
 * Plugin Name:       Slate Commerce
 * Plugin URI:        https://github.com/Hudsonville-Digital-Foundry/slate-commerce/tree/main/packages/wordpress
 * Description:       Sell on this site with your own Slate store: product lists, product pages and a cart, in any theme.
 * Version:           0.0.0
 * Requires at least: 6.4
 * Requires PHP:      7.4
 * Author:            Hudsonville Digital Foundry
 * License:           Apache-2.0
 * License URI:       https://www.apache.org/licenses/LICENSE-2.0
 * Text Domain:       slate-commerce
 * Update URI:        https://github.com/Hudsonville-Digital-Foundry/slate-commerce
 */

namespace SlateCommerce;

defined( 'ABSPATH' ) || exit;

const VERSION     = '0.0.0';
const PLUGIN_FILE = __FILE__;

require __DIR__ . '/includes/settings.php';
require __DIR__ . '/includes/api.php';
require __DIR__ . '/includes/money.php';
require __DIR__ . '/includes/pages.php';
require __DIR__ . '/includes/seo.php';
require __DIR__ . '/includes/render.php';
require __DIR__ . '/includes/blocks.php';

if ( is_admin() ) {
	require __DIR__ . '/includes/admin.php';
}

// WordPress makes its list of addresses again without ours...
register_deactivation_hook(
	__FILE__,
	static function () {
		delete_option( 'rewrite_rules' );
		delete_option( ROUTES_OPTION );
	}
);
