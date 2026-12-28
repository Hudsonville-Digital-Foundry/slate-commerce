<?php

namespace SlateCommerce;

use WP_Error;
use WP_Sitemaps_Provider;

defined( 'ABSPATH' ) || exit;

// The page's own title makes way for the product's, wherever the theme shows it...
add_filter(
	'the_title',
	static function ( $title, $id = 0 ) {
		$item = viewed_item();

		return $item && get_queried_object_id() === (int) $id ? esc_html( $item['title'] ) : $title;
	},
	10,
	2
);

add_filter(
	'page_link',
	static function ( $link, $id ) {
		$viewed = viewed();

		return $viewed && get_queried_object_id() === (int) $id ? item_url( $viewed['kind'], $viewed['handle'] ) : $link;
	},
	10,
	2
);

/** The address that search engines should show for this product, collection, or article. */
function canonical(): string {
	$viewed = viewed();

	if ( $viewed ) {
		$url = item_url( $viewed['kind'], is_wp_error( $viewed['item'] ) ? $viewed['handle'] : $viewed['item']['handle'] );
	} elseif ( is_connected() && is_page( settings()['pages']['shop'] ?: -1 ) ) {
		$url = page_url( 'shop' );
	} else {
		return '';
	}

	$page = $viewed && 'collection' !== $viewed['kind'] ? 1 : current_page();

	return $page > 1 ? add_query_arg( 'slate_page', $page, $url ) : $url;
}

function meta_title(): string {
	$item = viewed_item();

	return $item ? (string) ( ( $item['seo_title'] ?? '' ) ?: $item['title'] ) : '';
}

function meta_description(): string {
	$item = viewed_item();

	if ( ! $item ) {
		return '';
	}

	$text = ( $item['seo_description'] ?? '' ) ?: ( $item['summary'] ?? '' )
		?: html_entity_decode( wp_strip_all_tags( $item['description_html'] ?? $item['body_html'] ?? '', true ), ENT_QUOTES, 'UTF-8' );

	return wp_html_excerpt( $text, 160, '…' );
}

function meta_image(): string {
	$item = viewed_item();

	return (string) ( $item['images'][0]['url'] ?? $item['image']['url'] ?? $item['image_url'] ?? '' );
}

add_filter(
	'document_title_parts',
	static function ( array $parts ): array {
		$title = meta_title();

		return '' === $title ? $parts : array_merge( $parts, array( 'title' => $title ) );
	}
);

add_filter( 'get_canonical_url', static fn( $url ) => canonical() ?: $url );

add_filter(
	'wp_robots',
	static function ( array $robots ): array {
		$pages = settings()['pages'];
		$page  = is_page() ? get_queried_object_id() : 0;

		$viewed = viewed();

		// The same products are on WooCommerce's pages during a preview...
		$preview = is_preview_store() && $page !== $pages['article'] && in_array( $page, $pages, true );

		$preview = $preview || $viewed && '' !== preview_token();

		if ( $page && ( $preview || in_array( $page, personal_pages(), true ) ) ) {
			$robots['noindex'] = true;
			unset( $robots['max-image-preview'] );
		}

		return $robots;
	}
);

// These plugins write the tags themselves, so they get our values...
foreach (
	array(
		'meta_title'       => array( 'wpseo_title', 'wpseo_opengraph_title', 'wpseo_twitter_title', 'rank_math/frontend/title' ),
		'meta_description' => array( 'wpseo_metadesc', 'wpseo_opengraph_desc', 'wpseo_twitter_description', 'rank_math/frontend/description' ),
		'canonical'        => array( 'wpseo_canonical', 'wpseo_opengraph_url', 'rank_math/frontend/canonical' ),
	) as $value => $filters
) {
	foreach ( $filters as $filter ) {
		add_filter( $filter, static fn( $given ) => ( __NAMESPACE__ . '\\' . $value )() ?: $given );
	}
}

add_action(
	'wpseo_add_opengraph_images',
	static function ( $images ) {
		if ( '' !== meta_image() ) {
			$images->add_image( meta_image() );
		}
	}
);

add_action(
	'wp_head',
	static function () {
		$item = viewed_item();

		if ( ! $item ) {
			return;
		}

		if ( ! defined( 'WPSEO_VERSION' ) && ! class_exists( 'RankMath', false ) ) {
			$tags = array(
				'description'    => array( 'name', meta_description() ),
				'og:type'        => array( 'property', viewed_item( 'product' ) ? 'product' : ( viewed_article() ? 'article' : 'website' ) ),
				'og:title'       => array( 'property', meta_title() ),
				'og:description' => array( 'property', meta_description() ),
				'og:url'         => array( 'property', canonical() ),
				'og:image'       => array( 'property', meta_image() ),
			);

			foreach ( $tags as $name => list( $attribute, $content ) ) {
				if ( '' !== $content ) {
					printf( "<meta %s=\"%s\" content=\"%s\" />\n", esc_attr( $attribute ), esc_attr( $name ), esc_attr( $content ) );
				}
			}
		}

		$data = viewed_article() ? article_data( viewed()['kind'], $item ) : ( viewed_item( 'product' ) ? structured_data( $item ) : array() );

		if ( $data ) {
			printf(
				"<script type=\"application/ld+json\">%s</script>\n",
				wp_json_encode( $data, JSON_HEX_TAG | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE ) // phpcs:ignore WordPress.Security.EscapeOutput
			);
		}
	},
	5
);

/** Describes a product to search engines, which show its price and stock. */
function structured_data( array $product ): array {
	$url    = canonical();
	$offers = array();

	foreach ( $product['variants'] as $variant ) {
		$offers[] = array_filter(
			array(
				'@type'         => 'Offer',
				'name'          => count( $product['variants'] ) > 1 ? $variant['title'] : '',
				'sku'           => $variant['sku'] ?? '',
				'price'         => decimal( $variant['price'], $product['currency'] ),
				'priceCurrency' => $product['currency'],
				'availability'  => 'https://schema.org/' . ( $variant['available'] ? 'InStock' : 'OutOfStock' ),
				'url'           => add_query_arg( 'variant', $variant['id'], $url ),
			),
			static fn( $value ) => '' !== $value
		);
	}

	$rating = $product['rating'] ?? null;

	return array_filter(
		array(
			'@context'        => 'https://schema.org',
			'@type'           => 'Product',
			'name'            => $product['title'],
			'description'     => meta_description(),
			'image'           => array_column( $product['images'], 'url' ),
			'brand'           => empty( $product['vendor'] ) ? null : array( '@type' => 'Brand', 'name' => $product['vendor'] ),
			'url'             => $url,
			'offers'          => $offers,
			'aggregateRating' => empty( $rating['count'] ) ? null : array(
				'@type'       => 'AggregateRating',
				'ratingValue' => $rating['average'],
				'reviewCount' => $rating['count'],
			),
		)
	);
}

add_filter(
	'wp_sitemaps_posts_query_args',
	static function ( array $args, string $type ): array {
		if ( 'page' === $type ) {
			$args['post__not_in'] = array_merge( $args['post__not_in'] ?? array(), hidden_pages(), personal_pages() );
		}

		return $args;
	},
	10,
	2
);

add_action(
	'init',
	static function () {
		if ( ! is_connected() || is_preview_store() ) {
			return;
		}

		wp_register_sitemap_provider(
			'slate',
			new class() extends WP_Sitemaps_Provider {
				private const PATHS = array(
					'products'    => array( 'product', '/products' ),
					'collections' => array( 'collection', '/collections' ),
					'posts'       => array( 'post', ARTICLES['post'] ),
					'events'      => array( 'event', ARTICLES['event'] ),
					'guides'      => array( 'guide', ARTICLES['guide'] ),
				);

				public function __construct() {
					$this->name        = 'slate';
					$this->object_type = 'slate';
				}

				public function get_object_subtypes() {
					$names = array_keys( self::PATHS );

					return array_combine( $names, array_map( static fn( $name ) => (object) array( 'name' => $name ), $names ) );
				}

				public function get_url_list( $page_num, $object_subtype = '' ) {
					$answer = $this->page( $object_subtype, (int) $page_num );
					$kind   = self::PATHS[ $object_subtype ][0] ?? '';

					return is_wp_error( $answer ) ? array() : array_map(
						static fn( $item ) => array( 'loc' => item_url( $kind, $item['handle'] ) ),
						$answer['data']
					);
				}

				public function get_max_num_pages( $object_subtype = '' ) {
					$answer = $this->page( $object_subtype, 1 );

					return is_wp_error( $answer ) || ! $answer['data'] ? 0 : (int) $answer['meta']['last_page'];
				}

				private function page( string $type, int $page ) {
					if ( ! isset( self::PATHS[ $type ] ) ) {
						return new WP_Error( MISSING );
					}

					return read( self::PATHS[ $type ][1], array( 'page' => $page ) + ( 'collections' === $type ? array() : array( 'per_page' => 100 ) ) );
				}
			}
		);
	}
);
