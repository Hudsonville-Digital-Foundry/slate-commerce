<?php

namespace SlateCommerce;

defined( 'ABSPATH' ) || exit;

const OPTION = 'slate_commerce';

/**
 * @return array{url: string, product_base: string, collection_base: string, pages: array<string, int>}
 */
function settings(): array {
	$saved = get_option( OPTION );
	$saved = is_array( $saved ) ? $saved : array();

	$settings = array_merge(
		array(
			'url'             => '',
			'product_base'    => 'product',
			'collection_base' => 'product-category',
			'pages'           => array(),
		),
		$saved
	);

	$settings['pages'] = array_merge( array_fill_keys( array( 'shop', 'cart', 'account', 'product', 'collection' ), 0 ), $settings['pages'] );

	return $settings;
}

function is_connected(): bool {
	return '' !== settings()['url'];
}

/**
 * While WooCommerce runs, it keeps its addresses and Slate's pages are only a
 * preview.
 */
function is_preview_store(): bool {
	return class_exists( 'WooCommerce', false );
}

/** The first part of the addresses of products or collections. */
function base( string $kind ): string {
	return ( is_preview_store() ? 'slate-' : '' ) . settings()[ $kind . '_base' ];
}

function clean_base( string $base, string $fallback ): string {
	// WooCommerce can put a product's category in its address, which our routes accept too...
	$base  = explode( '%', $base )[0];
	$parts = array_filter( array_map( 'sanitize_title', explode( '/', $base ) ) );

	return $parts ? implode( '/', $parts ) : $fallback;
}

/** The addresses that WooCommerce uses or used on this site. */
function woocommerce_bases(): array {
	$permalinks = get_option( 'woocommerce_permalinks' );
	$permalinks = is_array( $permalinks ) ? $permalinks : array();

	return array(
		'product_base'    => clean_base( (string) ( $permalinks['product_base'] ?? '' ), 'product' ),
		'collection_base' => clean_base( (string) ( $permalinks['category_base'] ?? '' ), 'product-category' ),
	);
}
