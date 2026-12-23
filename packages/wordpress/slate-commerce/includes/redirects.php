<?php

namespace SlateCommerce;

defined( 'ABSPATH' ) || exit;

/**
 * The full address that an old one leads to, or nothing.
 *
 * @param string $address An address on this site, without the domain.
 */
function redirect_for( string $address ): string {
	$url  = settings()['url'];
	$down = down_key( $url );

	if ( get_transient( $down ) ) {
		return '';
	}

	// Anyone can ask for any missing page, so keeping the answers would fill the database...
	$answer = request( $url, '/redirects?path=' . rawurlencode( $address ) );

	if ( is_wp_error( $answer ) ) {
		// Too many missing pages at once say nothing about the rest of the shop...
		if ( UNAVAILABLE === $answer->get_error_code() && 429 !== $answer->get_error_data() ) {
			set_transient( $down, 1, RETRY_AFTER );
		}

		return '';
	}

	$to = (string) ( $answer['to'] ?? '' );

	return '/' === substr( $to, 0, 1 ) ? home_url( $to ) : $to;
}

add_action(
	'template_redirect',
	static function () {
		// WooCommerce looks after its own addresses while it runs...
		if ( ! is_404() || ! is_connected() || is_preview_store() ) {
			return;
		}

		$address = esc_url_raw( wp_unslash( $_SERVER['REQUEST_URI'] ?? '' ) );
		$folder  = untrailingslashit( (string) wp_parse_url( home_url(), PHP_URL_PATH ) );

		if ( '' !== $folder && 0 === strpos( $address, $folder . '/' ) ) {
			$address = substr( $address, strlen( $folder ) );
		}

		$to = redirect_for( $address );

		if ( '' !== $to ) {
			// Browsers would otherwise remember this for good, also after it is corrected...
			header_remove( 'Expires' );
			header( 'Cache-Control: public, max-age=3600' );
			wp_redirect( $to, 301, 'Slate' );
			exit;
		}
	},
	// After it is known that a product is missing, and before WordPress guesses a similar address...
	2
);
