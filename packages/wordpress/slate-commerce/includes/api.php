<?php

namespace SlateCommerce;

use WP_Error;

defined( 'ABSPATH' ) || exit;

const CACHE_OPTION = 'slate_commerce_cache';

const FRESH_FOR = 5 * MINUTE_IN_SECONDS;
// Old answers keep the shop up while Slate restarts or updates...
const KEPT_FOR = DAY_IN_SECONDS;
// ...and visitors don't each wait for a server that doesn't answer.
const RETRY_AFTER = 30;

const MISSING     = 'slate_missing';
const UNAVAILABLE = 'slate_unavailable';

/**
 * Reads from Slate's storefront API.
 *
 * @param array<string, scalar> $query
 * @return array|WP_Error With the code MISSING when Slate has no such thing.
 */
function read( string $path, array $query = array() ) {
	$url = settings()['url'];

	if ( '' === $url ) {
		return new WP_Error( UNAVAILABLE, __( 'This site is not connected to a Slate store yet.', 'slate-commerce' ) );
	}

	$query = array_filter( $query, static fn( $value ) => '' !== (string) $value );
	$path  = $path . ( $query ? '?' . http_build_query( $query, '', '&', PHP_QUERY_RFC3986 ) : '' );

	// Shoppers can search for anything, which would fill the database...
	if ( isset( $query['search'] ) ) {
		return request( $url, $path );
	}

	$version = (int) get_option( CACHE_OPTION );
	$key     = 'slate_' . md5( "$version $url $path" );
	$down    = down_key( $url );
	$kept    = get_transient( $key );

	if ( is_array( $kept ) && $kept['until'] > time() ) {
		return $kept['answer'];
	}

	$answer = get_transient( $down )
		? new WP_Error( UNAVAILABLE, __( 'Slate can’t be reached.', 'slate-commerce' ) )
		: request( $url, $path );

	if ( ! is_wp_error( $answer ) ) {
		// An empty page can be asked for with any number, so it isn't worth keeping...
		if ( ! isset( $answer['data'] ) || $answer['data'] ) {
			set_transient( $key, array( 'until' => time() + FRESH_FOR, 'answer' => $answer ), KEPT_FOR );
		}

		return $answer;
	}

	if ( MISSING === $answer->get_error_code() ) {
		delete_transient( $key );

		return $answer;
	}

	set_transient( $down, 1, RETRY_AFTER );

	return is_array( $kept ) ? $kept['answer'] : $answer;
}

/** The name of the note that a store didn't answer. */
function down_key( string $url ): string {
	return 'slate_down_' . md5( (int) get_option( CACHE_OPTION ) . " $url" );
}

/** @return array|WP_Error */
function request( string $url, string $path ) {
	$response = wp_remote_get(
		$url . '/api/storefront' . $path,
		array(
			'timeout' => 8,
			'headers' => array( 'Accept' => 'application/json' ),
		)
	);

	if ( is_wp_error( $response ) ) {
		return new WP_Error( UNAVAILABLE, $response->get_error_message() );
	}

	$status = (int) wp_remote_retrieve_response_code( $response );
	$answer = json_decode( wp_remote_retrieve_body( $response ), true );

	if ( 200 === $status && is_array( $answer ) ) {
		return $answer;
	}

	/* translators: %d: an HTTP status, such as 500 */
	$message = sprintf( __( 'The answer had status %d.', 'slate-commerce' ), $status );

	return new WP_Error( 404 === $status && is_array( $answer ) ? MISSING : UNAVAILABLE, $message, $status );
}

function forget_answers(): void {
	// WordPress deletes the old answers when they expire...
	update_option( CACHE_OPTION, (int) get_option( CACHE_OPTION ) + 1 );
}

/** @return array|WP_Error */
function product( string $handle ) {
	return read( '/products/' . rawurlencode( $handle ) );
}

/**
 * A product that staff look at before shoppers can. It is never kept.
 *
 * @return array|WP_Error
 */
function preview( string $handle, string $token ) {
	return request( settings()['url'], '/products/' . rawurlencode( $handle ) . '?preview=' . rawurlencode( $token ) );
}

/** @return array|WP_Error */
function collection( string $handle ) {
	return read( '/collections/' . rawurlencode( $handle ) );
}
