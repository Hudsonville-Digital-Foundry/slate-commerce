<?php
/**
 * Plugin Name: WooCommerce stand-in
 * Description: Claims the same addresses as WooCommerce, for tests without a download.
 */

final class WooCommerce {} // phpcs:ignore

add_action(
	'init',
	static function () {
		register_post_type( 'product', array( 'public' => true, 'label' => 'Products', 'has_archive' => 'shop', 'rewrite' => array( 'slug' => 'product' ) ) );
		register_taxonomy( 'product_cat', 'product', array( 'public' => true, 'rewrite' => array( 'slug' => 'product-category' ) ) );
	}
);

register_activation_hook(
	__FILE__,
	static function () {
		foreach ( array( 'shop' => '', 'cart' => '<!-- wp:woocommerce/cart /-->', 'checkout' => '<!-- wp:woocommerce/checkout /-->' ) as $name => $content ) {
			if ( ! get_option( "woocommerce_{$name}_page_id" ) ) {
				update_option(
					"woocommerce_{$name}_page_id",
					wp_insert_post( array( 'post_type' => 'page', 'post_status' => 'publish', 'post_title' => "Old $name", 'post_content' => $content ) )
				);
			}
		}
	}
);
