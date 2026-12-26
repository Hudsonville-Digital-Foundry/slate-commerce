<?php
// Checks what the browser tests can't: how the shop behaves when Slate doesn't answer.
// run.sh runs this inside WordPress.

namespace SlateCommerce;

$answers = array();
$asked   = 0;

add_filter(
	'pre_http_request',
	static function () use ( &$answers, &$asked ) {
		++$asked;

		return array_shift( $answers );
	}
);

$answer = static fn( int $status, array $body ): array => array(
	'response' => array( 'code' => $status ),
	'body'     => wp_json_encode( $body ),
);

$expect = static function ( string $what, $expected, $actual ): void {
	if ( $expected !== $actual ) {
		\WP_CLI::error( "$what: expected " . wp_json_encode( $expected ) . ', got ' . wp_json_encode( $actual ) );
	}

	\WP_CLI::log( "✓ $what" );
};

$expire = static function (): void {
	global $wpdb;
	// As if every answer was read an hour ago...
	foreach ( $wpdb->get_col( "SELECT option_name FROM $wpdb->options WHERE option_name LIKE '\_transient\_slate\_%'" ) as $name ) {
		$key  = substr( $name, strlen( '_transient_' ) );
		$kept = get_transient( $key );

		if ( is_array( $kept ) ) {
			set_transient( $key, array( 'until' => 0 ) + $kept );
		} else {
			delete_transient( $key );
		}
	}
};

forget_answers();
$mug = array( 'title' => 'Mug' );

$answers = array( $answer( 200, $mug ) );
product( 'mug' );
$expect( 'an answer is kept', $mug, product( 'mug' ) );
$expect( 'Slate is asked once', 1, $asked );

$expire();
$answers = array( new \WP_Error( 'down', 'Timed out' ) );
$expect( 'an old answer stands in while Slate is down', $mug, product( 'mug' ) );
$expect( 'the next visitor does not wait', $mug, product( 'mug' ) );
$expect( 'Slate is left alone for a while', 2, $asked );
$expect( 'other pages say the shop is unavailable', UNAVAILABLE, product( 'tee' )->get_error_code() );

$expire();
$answers = array( $answer( 404, array( 'message' => 'Not Found' ) ), new \WP_Error( 'down', 'Timed out' ) );
$expect( 'a deleted product goes away', MISSING, product( 'mug' )->get_error_code() );
$expect( 'and its old answer too', UNAVAILABLE, product( 'mug' )->get_error_code() );

forget_answers();
$answers = array( $answer( 200, array( 'to' => '/new/' ) ), $answer( 404, array( 'message' => 'Not Found' ) ) );
$expect( 'an old address', home_url( '/new/' ), redirect_for( '/old/' ) );
$expect( 'an address without a redirect', '', redirect_for( '/unknown/' ) );
$answers = array( $answer( 429, array( 'message' => 'Too many' ) ), $answer( 200, $mug ) );
$expect( 'too many missing pages', '', redirect_for( '/scan/' ) );
$expect( 'do not take the shop down', $mug, product( 'mug' ) );
$before  = $asked;
$answers = array( new \WP_Error( 'down', 'Timed out' ) );
redirect_for( '/old/' );
$expect( 'no redirects while Slate is down', '', redirect_for( '/old/' ) );
$expect( 'and nobody waits for them', $before + 1, $asked );

forget_answers();
$answers = array( $answer( 200, array( 'title' => 'New mug' ) ) );
$expect( 'a refresh asks again', array( 'title' => 'New mug' ), product( 'mug' ) );

$old     = array( 'handle' => 'mug', 'title' => 'Mug', 'currency' => 'USD', 'images' => array(), 'options' => array(), 'description_html' => '', 'variants' => array( array( 'id' => 1, 'price' => 1, 'available' => true, 'option_values' => array() ) ) );
$options = array( 'handle' => 'mug', 'title' => 'auto', 'reviews' => 'show' );
forget_answers();
$answers = array( $answer( 200, $old ) );
$expect( 'a Slate from before there were reviews', false, strpos( render_product( $options ), 'slate-reviews' ) );
forget_answers();
$answers = array( $answer( 200, $old + array( 'rating' => array( 'average' => 4, 'count' => 1 ) ) ), new \WP_Error( 'down', 'Timed out' ) );
$expect( 'a product without its reviews while Slate is down', 1, preg_match( '/slate-buy.*Nobody has reviewed/s', render_product( $options ) ) );

$expect( 'dollars', '$12.50', money( 1250, 'USD' ) );
$expect( 'yen have no decimals', '1250', decimal( 1250, 'JPY' ) );
$expect( 'dinars have three', '1.250', decimal( 1250, 'KWD' ) );
$expect( 'an address with a category in it', 'shop', clean_base( '/shop/%product_cat%/', 'product' ) );
$expect( 'an empty address', 'product', clean_base( '/', 'product' ) );
$expect( 'a script in a description is removed', 0, preg_match( '/<script|onclick/', rich_text( '<p onclick="x()">Hi</p><script>alert(1)</script>', 'x' ) ) );

$in     = static fn( string $when ): string => gmdate( 'Y-m-d\TH:i:s\Z', strtotime( $when ) );
$date   = array( 'id' => 1, 'starts_at' => $in( '+1 day' ), 'ends_at' => null, 'canceled' => false, 'seats_left' => null, 'tickets_url' => null );
$night  = array(
	'handle'    => 'game-night',
	'title'     => 'Game night',
	'summary'   => '',
	'image'     => null,
	'place'     => 'Back <room>',
	'address'   => '1 Main St',
	'time_zone' => 'America/Detroit',
	'admission' => 'tickets',
	'price'     => 500,
	'currency'  => 'USD',
	'dates'     => array(
		array( 'canceled' => true ) + $date,
		array( 'starts_at' => '2030-01-09T00:00:00Z', 'ends_at' => '2030-01-09T03:00:00Z', 'seats_left' => 4, 'tickets_url' => 'https://store.example.com/book/1' ) + $date,
		array( 'starts_at' => $in( '+3 days' ), 'seats_left' => 0 ) + $date,
	),
);
$when   = 'Tuesday, January 8, 2030, 7:00 pm to 10:00 pm';
$facts  = event_facts( $night );
$expect( 'an event has the hour of its own place', $when, event_when( $night, $night['dates'][1] ) );
$expect( 'an event says where it is', 1, substr_count( $facts, 'Back &lt;room&gt;, 1 Main St' ) );
$expect( 'an event leads to its tickets', 1, preg_match( '#Canceled.*href="https://store.example.com/book/1">Get tickets \(4 left\).*Full#s', $facts ) );
$expect( 'an event that is over', 1, preg_match( '/This event is over/', event_facts( array( 'dates' => array( array( 'starts_at' => $in( '-4 hours' ) ) + $date ) ) + $night ) ) );
forget_answers();
$answers = array( $answer( 200, array( 'data' => array( $night ), 'meta' => array( 'last_page' => 1 ) ) ), $answer( 200, array( 'data' => array(), 'meta' => array( 'last_page' => 1 ) ) ) );
$options = array( 'limit' => 12, 'columns' => 3, 'paginate' => false );
$expect( 'a list shows when an event is next', 1, substr_count( render_events( $options ), $when ) );
$expect( 'a list without guides', 1, substr_count( render_guides( $options ), 'There are no guides yet.' ) );

forget_answers();
