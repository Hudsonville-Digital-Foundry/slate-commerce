<?php

namespace SlateCommerce;

defined( 'ABSPATH' ) || exit;

function stars( float $rating ): string {
	return sprintf(
		'<span class="slate-stars" role="img" aria-label="%s" style="--slate-rating:%s"></span>',
		/* translators: %s: a number from 1 to 5 */
		esc_attr( sprintf( __( '%s of 5 stars', 'slate-commerce' ), number_format_i18n( $rating, floor( $rating ) === $rating ? 0 : 1 ) ) ),
		// CSS needs a point, whatever the site's language writes...
		esc_attr( number_format( $rating, 2, '.', '' ) )
	);
}

/** The stars of a product and how many people gave them, if anyone did. */
function rating( array $product, string $link = '' ): string {
	$count = (int) ( $product['rating']['count'] ?? 0 );

	if ( 0 === $count ) {
		return '';
	}

	/* translators: %s: how many reviews a product has */
	$text = sprintf( _n( '%s review', '%s reviews', $count, 'slate-commerce' ), number_format_i18n( $count ) );
	$tag  = '' === $link ? 'span' : 'a href="' . esc_attr( $link ) . '"';

	return sprintf(
		'<%s class="slate-rating">%s <span>%s</span></%s>',
		$tag,
		stars( (float) $product['rating']['average'] ),
		esc_html( $text ),
		'' === $link ? 'span' : 'a'
	);
}

function reviews_id( array $product ): string {
	return 'slate-reviews-' . $product['handle'];
}

/** The reviews are in the page for search engines. The script shows the latest and lets customers write one. */
function reviews( array $product ): string {
	$path   = '/products/' . rawurlencode( $product['handle'] ) . '/reviews';
	$answer = $product['rating']['count'] > 0 ? read( $path ) : null;
	$found  = is_array( $answer ) ? $answer['data'] : array();
	$items  = implode( '', array_map( __NAMESPACE__ . '\\review', $found ) );
	$rate   = '';

	// From five to one, so that the style can fill the stars before the chosen one...
	foreach ( array( 5, 4, 3, 2, 1 ) as $star ) {
		$id    = reviews_id( $product ) . "-$star";
		$rate .= sprintf(
			'<input type="radio" name="rating" id="%1$s" value="%2$d" required /><label for="%1$s"><span>%3$s</span></label>',
			esc_attr( $id ),
			$star,
			/* translators: %s: a number from 1 to 5 */
			esc_html( sprintf( _n( '%s star', '%s stars', $star, 'slate-commerce' ), number_format_i18n( $star ) ) )
		);
	}

	return sprintf( '<section class="slate-reviews" id="%s" data-slate-reviews="%s">', esc_attr( reviews_id( $product ) ), esc_attr( $product['handle'] ) )
		. '<h2>' . esc_html__( 'Reviews', 'slate-commerce' ) . '</h2>'
		. button( __( 'Write a review', 'slate-commerce' ), 'type="button" data-slate-write hidden' )
		. '<p class="slate-message" role="status"></p>'
		. '<form class="slate-form" hidden><fieldset class="slate-rate"><legend>' . esc_html__( 'Your rating', 'slate-commerce' ) . '</legend>' . $rate . '</fieldset>'
		. field( __( 'Title (optional)', 'slate-commerce' ), 'name="title" maxlength="150"' )
		. '<label class="slate-wide">' . esc_html__( 'Your review (optional)', 'slate-commerce' ) . ' <textarea name="body" rows="4" maxlength="5000"></textarea></label>'
		. field( __( 'Name to show (optional)', 'slate-commerce' ), 'name="name" maxlength="60" autocomplete="nickname"' )
		. '<div class="slate-wide">' . button( __( 'Send review', 'slate-commerce' ), 'type="submit"' )
		. ' ' . text_button( __( 'Cancel', 'slate-commerce' ), 'data-slate-cancel' ) . '</div></form>'
		. '<ul class="slate-reviews__list">' . $items . '</ul>'
		. '<p data-slate-none' . ( $found ? ' hidden' : '' ) . '>' . esc_html__( 'Nobody has reviewed this yet.', 'slate-commerce' ) . '</p>'
		. text_button( __( 'Show more', 'slate-commerce' ), 'data-slate-more hidden' )
		. '</section>';
}

function review( array $review ): string {
	$facts = array_filter(
		array(
			$review['name'],
			wp_date( get_option( 'date_format' ), (int) strtotime( $review['reviewed_at'] ) ),
			$review['verified'] ? __( 'Verified buyer', 'slate-commerce' ) : '',
		)
	);

	return '<li>' . stars( (float) $review['rating'] )
		. ( '' === $review['title'] ? '' : '<strong>' . esc_html( $review['title'] ) . '</strong>' )
		. ( '' === $review['body'] ? '' : '<p class="slate-reviews__text">' . esc_html( $review['body'] ) . '</p>' )
		. '<p class="slate-quiet">' . esc_html( implode( ' · ', $facts ) ) . '</p>'
		. ( '' === $review['reply'] ? '' : '<div class="slate-reviews__reply"><strong>' . esc_html__( 'The store replied', 'slate-commerce' ) . '</strong><p class="slate-reviews__text">' . esc_html( $review['reply'] ) . '</p></div>' )
		. '</li>';
}
