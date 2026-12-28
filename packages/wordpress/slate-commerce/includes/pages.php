<?php

namespace SlateCommerce;

use WP_Error;
use WP_Post;

defined( 'ABSPATH' ) || exit;

/**
 * Slate's pages are normal WordPress pages, so every theme can show them and
 * merchants can add to them. One page shows every product, one shows every
 * collection, and one shows every post, event, and guide.
 *
 * @return array<string, array{title: string, slug: string, content: string}>
 */
function page_kinds(): array {
	return array(
		'shop'       => array(
			'title'   => __( 'Shop', 'slate-commerce' ),
			'slug'    => 'shop',
			'content' => '<!-- wp:slate/products {"controls":true,"align":"wide"} /-->',
		),
		'cart'       => array(
			'title'   => __( 'Cart', 'slate-commerce' ),
			'slug'    => 'cart',
			'content' => '<!-- wp:slate/cart {"align":"wide"} /-->',
		),
		'account'    => array(
			'title'   => __( 'Your account', 'slate-commerce' ),
			'slug'    => 'account',
			'content' => '<!-- wp:slate/account /-->',
		),
		'product'    => array(
			'title'   => __( 'Product', 'slate-commerce' ),
			'slug'    => 'slate-product',
			'content' => '<!-- wp:slate/product {"align":"wide"} /-->',
		),
		'collection' => array(
			'title'   => __( 'Collection', 'slate-commerce' ),
			'slug'    => 'slate-collection',
			'content' => '<!-- wp:slate/products {"controls":true,"align":"wide"} /-->',
		),
		'article'    => array(
			'title'   => __( 'Post, event, or guide', 'slate-commerce' ),
			'slug'    => 'slate-article',
			'content' => '<!-- wp:slate/article /-->',
		),
	);
}

/** The page that shows one of these things. */
function page_for( string $kind ): int {
	return settings()['pages'][ isset( ARTICLES[ $kind ] ) ? 'article' : $kind ];
}

function page_exists( int $id ): bool {
	$page = $id ? get_post( $id ) : null;

	return $page instanceof WP_Post && 'page' === $page->post_type && 'publish' === $page->post_status;
}

/**
 * Makes the pages that are missing.
 *
 * @param array<string, int> $pages
 * @param string[]           $kinds Which of them, or all when it is empty.
 * @return array<string, int>
 */
function create_pages( array $pages, array $kinds = array() ): array {
	foreach ( page_kinds() as $kind => $page ) {
		if ( page_exists( $pages[ $kind ] ?? 0 ) || ( $kinds && ! in_array( $kind, $kinds, true ) ) ) {
			continue;
		}

		$taken = get_page_by_path( $page['slug'] );

		$pages[ $kind ] = (int) wp_insert_post(
			array(
				'post_type'      => 'page',
				'post_status'    => 'publish',
				'post_title'     => $page['title'],
				'post_name'      => $taken ? 'slate-' . $page['slug'] : $page['slug'],
				'post_content'   => $page['content'],
				'comment_status' => 'closed',
				'ping_status'    => 'closed',
			)
		);
	}

	return $pages;
}

/** The address of the shop, cart or account page. */
function page_url( string $kind ): string {
	$id = settings()['pages'][ $kind ];

	return page_exists( $id ) ? (string) get_permalink( $id ) : home_url( '/' );
}

/** The address of a product, a collection, or something to read. */
function item_url( string $kind, string $handle ): string {
	if ( ! get_option( 'permalink_structure' ) ) {
		return add_query_arg(
			array(
				'page_id'       => page_for( $kind ),
				"slate_{$kind}" => rawurlencode( $handle ),
			),
			home_url( '/' )
		);
	}

	return home_url( user_trailingslashit( '/' . base( $kind ) . '/' . rawurlencode( $handle ) ) );
}

/** What Slate added to the address when someone chose Preview there, or nothing. */
function preview_token(): string {
	// phpcs:ignore WordPress.Security.NonceVerification.Recommended
	$token = wp_unslash( $_GET['slate_preview'] ?? '' );

	return is_string( $token ) && is_connected() ? $token : '';
}

/**
 * What the visitor looks at, such as a product, or nothing.
 *
 * @return array{kind: string, handle: string, item: array|WP_Error}|null
 */
function viewed(): ?array {
	static $viewed = array();

	if ( ! did_action( 'wp' ) ) {
		return null;
	}

	foreach ( array_keys( BASES ) as $kind ) {
		$handle = get_query_var( "slate_{$kind}" );

		if ( ! is_string( $handle ) || '' === $handle || get_queried_object_id() !== page_for( $kind ) ) {
			continue;
		}

		if ( 'product' === $kind && '' !== preview_token() ) {
			return $viewed[ "$kind $handle" ] ??= array(
				'kind'   => $kind,
				'handle' => $handle,
				'item'   => preview( $handle, preview_token() ),
			);
		}

		return $viewed[ "$kind $handle" ] ??= array(
			'kind'   => $kind,
			'handle' => $handle,
			'item'   => isset( ARTICLES[ $kind ] ) ? article( $kind, $handle ) : ( 'product' === $kind ? product( $handle ) : collection( $handle ) ),
		);
	}

	return null;
}

/** The product, collection, or article that the visitor looks at. */
function viewed_item( string $kind = '' ): ?array {
	$viewed = viewed();

	if ( ! $viewed || is_wp_error( $viewed['item'] ) || ( '' !== $kind && $viewed['kind'] !== $kind ) ) {
		return null;
	}

	return $viewed['item'];
}

/** @return string[] */
function item_vars(): array {
	return array_map( static fn( string $kind ): string => "slate_{$kind}", array_keys( BASES ) );
}

add_filter(
	'query_vars',
	static fn( array $vars ): array => array_merge( $vars, item_vars() )
);

add_action(
	'init',
	static function () {
		if ( ! is_connected() ) {
			return;
		}

		$saved = get_option( 'rewrite_rules' );
		$stale = false;

		foreach ( array_keys( BASES ) as $kind ) {
			$page = page_for( $kind );

			if ( ! page_exists( $page ) ) {
				continue;
			}

			// WooCommerce's addresses can have categories in between...
			$between = isset( ARTICLES[ $kind ] ) ? '' : '(?:.+/)?';
			$from    = '^' . preg_quote( base( $kind ), '#' ) . '/' . $between . '([^/]+)/?$';
			$to      = "index.php?page_id={$page}&slate_{$kind}=\$matches[1]";
			add_rewrite_rule( $from, $to, 'top' );

			$stale = $stale || is_array( $saved ) && ( $saved[ $from ] ?? '' ) !== $to;
		}

		// The addresses change when WooCommerce is switched on or off, and a task that
		// WooCommerce started before that can still save the old ones afterwards...
		if ( $stale ) {
			add_action( 'wp_loaded', static fn() => flush_rewrite_rules( false ) );
		}
	}
);

add_action(
	'template_redirect',
	static function () {
		$viewed = viewed();

		if ( $viewed ) {
			if ( ! is_wp_error( $viewed['item'] ) ) {
				if ( 'product' === $viewed['kind'] && '' !== preview_token() ) {
					nocache_headers();
				}

				return;
			}

			if ( MISSING === $viewed['item']->get_error_code() ) {
				global $wp_query;
				$wp_query->set_404();
				status_header( 404 );
			} else {
				status_header( 503 );
				header( 'Retry-After: ' . RETRY_AFTER );
			}

			nocache_headers();

			return;
		}

		$pages = settings()['pages'];
		$page  = is_page() ? get_queried_object_id() : 0;

		if ( ! $page || ! is_connected() ) {
			return;
		}

		// These pages only mean something with a product, a collection, or an article...
		if ( in_array( $page, hidden_pages(), true ) && ! is_preview() ) {
			wp_safe_redirect( $page === $pages['article'] ? home_url( '/' ) : page_url( 'shop' ) );
			exit;
		}

		$new = page_after_woocommerce( $page );

		if ( $new ) {
			wp_safe_redirect( page_url( $new ) );
			exit;
		}
	},
	1
);

/**
 * Finds the page that takes over from one of WooCommerce's, which are empty
 * once WooCommerce is switched off.
 */
function page_after_woocommerce( int $page ): string {
	if ( is_preview_store() || in_array( $page, settings()['pages'], true ) ) {
		return '';
	}

	$replaced = array(
		'shop'      => 'shop',
		'cart'      => 'cart',
		'checkout'  => 'cart',
		'myaccount' => 'account',
	);

	foreach ( $replaced as $old => $new ) {
		if ( (int) get_option( "woocommerce_{$old}_page_id" ) !== $page ) {
			continue;
		}

		$content = trim( (string) get_post_field( 'post_content', $page ) );

		return '' === $content || false !== strpos( $content, 'woocommerce' ) ? $new : '';
	}

	return '';
}

// WordPress would send visitors from a product to the page that shows it...
add_filter( 'redirect_canonical', static fn( $to ) => array_filter( array_map( 'get_query_var', item_vars() ) ) ? false : $to );

// Nobody should find the pages that show one of many things in menus or search...
add_filter(
	'get_pages',
	static function ( $pages ) {
		if ( is_admin() || ! is_connected() || ! is_array( $pages ) ) {
			return $pages;
		}

		$hidden = hidden_pages();

		return array_values( array_filter( $pages, static fn( $page ) => ! in_array( (int) ( $page->ID ?? $page ), $hidden, true ) ) );
	}
);

add_action(
	'pre_get_posts',
	static function ( $query ) {
		if ( ! is_admin() && $query->is_main_query() && $query->is_search() ) {
			$query->set( 'post__not_in', array_merge( (array) $query->get( 'post__not_in' ), hidden_pages() ) );
		}
	}
);

/**
 * Pages that are only about the visitor, so search engines have no use for them.
 *
 * @return int[]
 */
function personal_pages(): array {
	$pages = settings()['pages'];

	return array_values( array_filter( array( $pages['cart'], $pages['account'] ) ) );
}

/** @return int[] */
function hidden_pages(): array {
	$pages = settings()['pages'];

	return array_values( array_filter( array( $pages['product'], $pages['collection'], $pages['article'] ) ) );
}
