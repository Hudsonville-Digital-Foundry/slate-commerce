<?php

namespace SlateCommerce;

use WP_Error;

defined( 'ABSPATH' ) || exit;

const SORTS = array( 'newest', 'title', 'price', '-price' );

function current_page(): int {
	return max( 1, (int) wp_unslash( $_GET['slate_page'] ?? 1 ) ); // phpcs:ignore WordPress.Security.NonceVerification
}

function asked( string $name ): string {
	$value = wp_unslash( $_GET[ $name ] ?? '' ); // phpcs:ignore WordPress.Security

	return is_string( $value ) ? sanitize_text_field( $value ) : '';
}

/** @param array{collection: string, tag: string, search: string, sort: string, limit: int, columns: int, controls: bool, paginate: bool} $options */
function render_products( array $options ): string {
	$viewed     = viewed();
	$collection = $options['collection'];
	$intro      = '';

	if ( '' === $collection && $viewed && 'collection' === $viewed['kind'] ) {
		if ( is_wp_error( $viewed['item'] ) ) {
			return notice( $viewed['item'], __( 'We couldn’t find that collection.', 'slate-commerce' ) );
		}

		$collection = $viewed['item']['handle'];
		$intro      = rich_text( $viewed['item']['description_html'], 'slate-intro' );
	}

	$search = $options['search'];
	$sort   = $options['sort'];

	if ( $options['controls'] ) {
		$search = asked( 'slate_search' ) ?: $search;
		$sort   = asked( 'slate_sort' ) ?: $sort;
	}

	$paginate = $options['controls'] || $options['paginate'];
	$answer   = read(
		'/products',
		array(
			'collection' => $collection,
			'tag'        => $options['tag'],
			'search'     => $search,
			'sort'       => in_array( $sort, SORTS, true ) ? $sort : '',
			'per_page'   => min( 100, max( 1, $options['limit'] ) ),
			'page'       => $paginate ? current_page() : 1,
		)
	);

	if ( is_wp_error( $answer ) ) {
		return $intro . notice( $answer, __( 'We couldn’t find these products.', 'slate-commerce' ) );
	}

	$html = $intro;

	if ( $options['controls'] ) {
		$html .= controls( asked( 'slate_search' ), $sort );
	}

	if ( ! $answer['data'] ) {
		return $html . '<p>' . esc_html__( 'No products found.', 'slate-commerce' ) . '</p>';
	}

	$html .= sprintf( '<ul class="slate-grid" style="--slate-columns:%d">', min( 6, max( 1, $options['columns'] ) ) );

	foreach ( $answer['data'] as $product ) {
		$html .= card( $product );
	}

	$html .= '</ul>';

	return $paginate ? $html . pagination( (int) $answer['meta']['last_page'] ) : $html;
}

function card( array $product ): string {
	$price = money( $product['price_min'], $product['currency'] );

	if ( $product['price_max'] > $product['price_min'] ) {
		/* translators: %s: the lowest price of a product */
		$price = sprintf( __( 'From %s', 'slate-commerce' ), $price );
	}

	return sprintf(
		'<li class="slate-card"><a href="%s">%s<span class="slate-card__title">%s</span></a>%s<span class="slate-price">%s</span>%s</li>',
		esc_url( item_url( 'product', $product['handle'] ) ),
		image( $product['images'][0] ?? null, '(min-width: 48rem) 20rem, 50vw' ),
		esc_html( $product['title'] ),
		rating( $product ),
		esc_html( $price ),
		$product['available'] ? '' : '<span class="slate-sold-out">' . esc_html__( 'Sold out', 'slate-commerce' ) . '</span>'
	);
}

/** The sizes say how wide the image is on the page, as in HTML. */
function image( ?array $image, string $sizes, bool $lazy = true ): string {
	if ( ! $image ) {
		return '<span class="slate-image" aria-hidden="true"></span>';
	}

	$sources = array();

	foreach ( $image['sources'] ?? array() as $source ) {
		$sources[] = esc_url( $source['url'] ) . ' ' . (int) $source['width'] . 'w';
	}

	return sprintf(
		'<img class="slate-image" src="%s"%s alt="%s" %s />',
		esc_url( $image['url'] ),
		$sources ? ' srcset="' . esc_attr( implode( ', ', $sources ) ) . '" sizes="' . esc_attr( $sizes ) . '"' : '',
		esc_attr( $image['alt'] ?? '' ),
		$lazy ? 'loading="lazy" decoding="async"' : 'loading="eager" fetchpriority="high"'
	);
}

function controls( string $search, string $sort ): string {
	$address = remove_query_arg( array( 'slate_search', 'slate_sort', 'slate_page' ) );
	$html    = '<form class="slate-controls" method="get" action="' . esc_url( strtok( $address, '?' ) ) . '" data-slate-controls>';

	wp_parse_str( (string) wp_parse_url( $address, PHP_URL_QUERY ), $others );

	foreach ( $others as $name => $value ) {
		if ( is_string( $value ) ) {
			$html .= sprintf( '<input type="hidden" name="%s" value="%s" />', esc_attr( $name ), esc_attr( $value ) );
		}
	}

	$html .= sprintf(
		'<label>%s <input type="search" name="slate_search" value="%s" /></label>',
		esc_html__( 'Search', 'slate-commerce' ),
		esc_attr( $search )
	);

	$labels = array(
		''       => __( 'Featured', 'slate-commerce' ),
		'newest' => __( 'Newest', 'slate-commerce' ),
		'title'  => __( 'Name', 'slate-commerce' ),
		'price'  => __( 'Price, low to high', 'slate-commerce' ),
		'-price' => __( 'Price, high to low', 'slate-commerce' ),
	);

	$html .= '<label>' . esc_html__( 'Sort by', 'slate-commerce' ) . ' <select name="slate_sort">';

	foreach ( $labels as $value => $label ) {
		$html .= sprintf( '<option value="%s"%s>%s</option>', esc_attr( $value ), selected( $sort, $value, false ), esc_html( $label ) );
	}

	return $html . '</select></label>' . button( __( 'Show', 'slate-commerce' ), 'type="submit"' ) . '</form>';
}

function pagination( int $last, string $label = '' ): string {
	if ( $last < 2 ) {
		return '';
	}

	$links = paginate_links(
		array(
			'base'      => add_query_arg( 'slate_page', '%#%', remove_query_arg( 'slate_page' ) ),
			'format'    => '',
			'current'   => current_page(),
			'total'     => $last,
			'prev_text' => __( 'Previous', 'slate-commerce' ),
			'next_text' => __( 'Next', 'slate-commerce' ),
		)
	);

	return '<nav class="slate-pages" aria-label="' . esc_attr( $label ?: __( 'Pages of products', 'slate-commerce' ) ) . '">' . $links . '</nav>';
}

/** @param array{columns: int} $options */
function render_collections( array $options ): string {
	$answer = read( '/collections' );

	if ( is_wp_error( $answer ) ) {
		return notice( $answer );
	}

	$html = sprintf( '<ul class="slate-collections" style="--slate-columns:%d">', min( 6, max( 1, $options['columns'] ) ) );

	foreach ( $answer['data'] as $collection ) {
		$html .= sprintf( '<li><a href="%s">%s</a></li>', esc_url( item_url( 'collection', $collection['handle'] ) ), esc_html( $collection['title'] ) );
	}

	return $html . '</ul>';
}

/** @param array{handle: string, title: string, reviews: string} $options */
function render_product( array $options ): string {
	$viewed = viewed();
	$own    = '' === $options['handle'];

	if ( ! $own ) {
		$product = product( $options['handle'] );
	} elseif ( $viewed && 'product' === $viewed['kind'] ) {
		$product = $viewed['item'];
	} else {
		// The editor and previews show an example...
		$first   = read( '/products', array( 'per_page' => 1 ) );
		$product = is_wp_error( $first ) ? $first : ( $first['data'][0] ?? new WP_Error( MISSING ) );
	}

	if ( is_wp_error( $product ) ) {
		return notice( $product, __( 'We couldn’t find that product.', 'slate-commerce' ) );
	}

	// On its own page, the theme shows the product's name as the page's title...
	$titled = 'show' === $options['title'] || ( 'hide' !== $options['title'] && ! $own );
	$tag    = $own ? 'h1' : 'h2';
	$title  = $titled ? "<$tag class=\"slate-product__title\">" . esc_html( $product['title'] ) . "</$tag>" : '';

	// A Slate from before there were reviews doesn't send a rating...
	$reviewed = isset( $product['rating'] ) && ( 'show' === $options['reviews'] || ( 'hide' !== $options['reviews'] && $own ) );

	$note = empty( $product['preview'] ) ? '' : '<p class="slate-notice">' . esc_html__( 'This is a preview. Shoppers can’t see this product, and you can’t buy it from here.', 'slate-commerce' ) . '</p>';

	return $note . sprintf(
		'<div class="slate-product">%s<div class="slate-product__info">%s%s%s%s</div></div>%s',
		gallery( media( $product ) ),
		$title,
		'hide' === $options['reviews'] ? '' : rating( $product, $reviewed ? '#' . reviews_id( $product ) : '' ),
		buy_form( $product ),
		rich_text( $product['description_html'], 'slate-product__description' ),
		$reviewed && '' === $note ? reviews( $product ) : ''
	);
}

/** The images and videos of a product. A Slate from before it had videos only sends images. */
function media( array $product ): array {
	return $product['media'] ?? array_map(
		static fn( $image ) => array( 'alt' => $image['alt'], 'image' => $image, 'video' => null, 'embed' => null ),
		$product['images']
	);
}

function gallery( array $media ): string {
	if ( ! $media ) {
		return '<div class="slate-gallery" data-slate-gallery>' . image( null, '' ) . '</div>';
	}

	$html   = '<div class="slate-gallery" data-slate-gallery>';
	$thumbs = '';

	foreach ( $media as $index => $medium ) {
		$html .= slide( $medium, $index > 0 );
		$film  = $medium['video'] || $medium['embed'];

		$thumbs .= sprintf(
			'<button type="button"%s data-slate-thumb aria-label="%s" aria-pressed="%s">%s</button>',
			$film ? ' class="slate-film"' : '',
			/* translators: %d: the number of a video or picture */
			esc_attr( sprintf( $film ? __( 'Show video %d', 'slate-commerce' ) : __( 'Show picture %d', 'slate-commerce' ), $index + 1 ) ),
			0 === $index ? 'true' : 'false',
			image( $medium['image'], '6rem' )
		);
	}

	return $html . ( count( $media ) > 1 ? '<div class="slate-gallery__more">' . $thumbs . '</div>' : '' ) . '</div>';
}

/** Something in the gallery at full size. The script shows one of them at a time. */
function slide( array $medium, bool $hidden ): string {
	$sizes  = '(min-width: 48rem) 40rem, 100vw';
	$cover  = $medium['image'];
	$hidden = $hidden ? ' hidden' : '';

	if ( $medium['embed'] ) {
		$label = __( 'Play video', 'slate-commerce' ) . ( $medium['alt'] ? ': ' . $medium['alt'] : '' );

		return sprintf(
			'<button type="button" class="slate-image slate-film" data-slate-slide data-slate-embed="%s" aria-label="%s"%s>%s</button>',
			esc_url( $medium['embed']['url'] ),
			esc_attr( $label ),
			$hidden,
			$cover ? image( $cover, $sizes ) : ''
		);
	}

	if ( ! $medium['video'] ) {
		$attributes = ' data-slate-slide="' . esc_url( $cover['url'] ) . '"' . $hidden;

		return str_replace( ' class="slate-image"', ' class="slate-image"' . $attributes, image( $cover, $sizes, '' !== $hidden ) );
	}

	$video   = $medium['video'];
	$last    = count( $video['sources'] ) - 1;
	$sources = '';

	foreach ( $video['sources'] as $index => $source ) {
		$sources .= sprintf(
			'<source src="%s" type="%s"%s />',
			esc_url( $source['url'] ),
			esc_attr( $source['type'] ),
			$index < $last ? ' media="(max-width: 48rem)"' : ''
		);
	}

	return sprintf(
		'<video class="slate-image" data-slate-slide%s controls playsinline preload="none"%s aria-label="%s"%s>%s</video>',
		$video['loops'] ? ' data-slate-loops muted loop' : '',
		$cover ? ' poster="' . esc_url( $cover['url'] ) . '"' : '',
		esc_attr( $medium['alt'] ? $medium['alt'] : __( 'Video', 'slate-commerce' ) ),
		$hidden,
		$sources
	);
}

function buy_form( array $product ): string {
	$chosen = $product['variants'][0];

	foreach ( $product['variants'] as $variant ) {
		if ( $variant['available'] ) {
			$chosen = $variant;
			break;
		}
	}

	$fields = array_flip( array( 'id', 'price', 'compare_at_price', 'option_values', 'available', 'image' ) );
	$data   = array(
		'handle'   => $product['handle'],
		'currency' => $product['currency'],
		'options'  => $product['options'],
		'preview'  => ! empty( $product['preview'] ),
		'variants' => array_map( static fn( $variant ) => array_intersect_key( $variant, $fields ), $product['variants'] ),
	);

	$compare = (int) ( $chosen['compare_at_price'] ?? 0 );
	$html    = sprintf(
		'<form class="slate-buy" data-slate-product="%s"><p class="slate-price" aria-live="polite"><span data-slate-price>%s</span> <s data-slate-compare%s>%s</s></p>',
		esc_attr( wp_json_encode( $data ) ),
		esc_html( money( $chosen['price'], $product['currency'] ) ),
		$compare > $chosen['price'] ? '' : ' hidden',
		$compare > $chosen['price'] ? esc_html( money( $compare, $product['currency'] ) ) : ''
	);

	foreach ( $product['options'] as $index => $option ) {
		$html .= '<label>' . esc_html( $option['name'] ) . ' <select name="' . esc_attr( $option['name'] ) . '">';

		foreach ( $option['values'] as $value ) {
			$html .= sprintf( '<option%s>%s</option>', selected( $chosen['option_values'][ $index ] ?? '', $value, false ), esc_html( $value ) );
		}

		$html .= '</select></label>';
	}

	$html .= '<label>' . esc_html__( 'Quantity', 'slate-commerce' ) . ' <input type="number" name="slate-quantity" value="1" min="1" max="1000" required /></label>';

	return $html
		. button( $chosen['available'] ? __( 'Add to cart', 'slate-commerce' ) : __( 'Sold out', 'slate-commerce' ), 'type="submit" disabled' )
		. '<p class="slate-message" role="status"></p>'
		. '<noscript><p>' . esc_html__( 'Switch on JavaScript in your browser to buy this.', 'slate-commerce' ) . '</p></noscript></form>';
}

function render_cart(): string {
	return '<div class="slate-cart" data-slate-cart><p>' . esc_html__( 'Loading your cart…', 'slate-commerce' ) . '</p></div>'
		. '<noscript><p>' . esc_html__( 'Switch on JavaScript in your browser to see your cart.', 'slate-commerce' ) . '</p></noscript>';
}

function render_cart_link(): string {
	return sprintf(
		'<a class="slate-cart-link" href="%s">%s <span class="slate-count" data-slate-count hidden></span></a>',
		esc_url( page_url( 'cart' ) ),
		esc_html__( 'Cart', 'slate-commerce' )
	);
}

function button( string $label, string $attributes ): string {
	// Themes style these classes as buttons...
	return sprintf( '<button class="button wp-element-button" %s>%s</button>', $attributes, esc_html( $label ) );
}

/** Text that the merchant wrote in Slate, which can hold a video. */
function rich_text( string $html, string $css_class ): string {
	if ( '' === trim( $html ) ) {
		return '';
	}

	$allowed           = wp_kses_allowed_html( 'post' );
	$allowed['iframe'] = array_fill_keys( array( 'src', 'title', 'width', 'height', 'allow', 'allowfullscreen', 'loading', 'referrerpolicy' ), true );

	return '<div class="' . esc_attr( $css_class ) . '">' . wp_kses( $html, $allowed ) . '</div>';
}

function notice( WP_Error $problem, string $missing = '' ): string {
	$text = MISSING === $problem->get_error_code() && '' !== $missing
		? $missing
		: __( 'The shop is not available right now. Please try again in a few minutes.', 'slate-commerce' );

	// The people who can fix it get to know why...
	if ( MISSING !== $problem->get_error_code() && current_user_can( 'manage_options' ) ) {
		$text .= ' (' . $problem->get_error_message() . ')';
	}

	return '<p class="slate-notice">' . esc_html( $text ) . '</p>';
}
