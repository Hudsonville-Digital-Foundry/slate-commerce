<?php

namespace SlateCommerce;

use DateTimeZone;
use Exception;
use WP_Error;

defined( 'ABSPATH' ) || exit;

/**
 * What staff write in Slate: posts, events, and guides. One WordPress page
 * shows each of them, and blocks list them. The paths are the storefront API's.
 */
const ARTICLES = array(
	'post'  => '/posts',
	'event' => '/events',
	'guide' => '/guides',
);

/** @return array|WP_Error */
function article( string $kind, string $handle ) {
	return read( ARTICLES[ $kind ] . '/' . rawurlencode( $handle ) );
}

/** The post, event, or guide that the visitor looks at. */
function viewed_article(): ?array {
	$viewed = viewed();

	return $viewed && isset( ARTICLES[ $viewed['kind'] ] ) ? viewed_item() : null;
}

// A site can have a blog of its own at the same address, and that stays as it is...
add_filter(
	'request',
	static function ( array $vars ): array {
		foreach ( array_keys( ARTICLES ) as $kind ) {
			$handle = $vars[ "slate_{$kind}" ] ?? '';

			if ( ! is_string( $handle ) || '' === $handle || ! get_option( 'permalink_structure' ) ) {
				continue;
			}

			$path = base( $kind ) . '/' . $handle;
			$page = get_page_by_path( $path );

			if ( $page && page_exists( $page->ID ) ) {
				return array( 'page_id' => $page->ID );
			}

			$post = get_page_by_path( $handle, OBJECT, 'post' );

			if ( $post && 'publish' === $post->post_status && trim( (string) wp_parse_url( get_permalink( $post ), PHP_URL_PATH ), '/' ) === trim( wp_parse_url( home_url( $path ), PHP_URL_PATH ), '/' ) ) {
				return array( 'p' => $post->ID );
			}
		}

		return $vars;
	}
);

/** @param array{tag: string, limit: int, columns: int, paginate: bool} $options */
function render_posts( array $options ): string {
	return render_articles( 'post', $options );
}

/** @param array{limit: int, columns: int, paginate: bool} $options */
function render_events( array $options ): string {
	return render_articles( 'event', $options );
}

/** @param array{limit: int, columns: int, paginate: bool} $options */
function render_guides( array $options ): string {
	return render_articles( 'guide', $options );
}

function render_articles( string $kind, array $options ): string {
	$answer = read(
		ARTICLES[ $kind ],
		array(
			'tag'      => $options['tag'] ?? '',
			'per_page' => min( 100, max( 1, $options['limit'] ) ),
			'page'     => $options['paginate'] ? current_page() : 1,
		)
	);

	$none = array(
		'post'  => __( 'There are no posts yet.', 'slate-commerce' ),
		'event' => __( 'Nothing is planned right now.', 'slate-commerce' ),
		'guide' => __( 'There are no guides yet.', 'slate-commerce' ),
	);

	if ( is_wp_error( $answer ) ) {
		return notice( $answer, $none[ $kind ] );
	}

	if ( ! $answer['data'] ) {
		return '<p>' . esc_html( $none[ $kind ] ) . '</p>';
	}

	$html = sprintf( '<ul class="slate-grid slate-articles" style="--slate-columns:%d">', min( 6, max( 1, $options['columns'] ) ) );

	foreach ( $answer['data'] as $article ) {
		$facts = '';

		if ( 'post' === $kind ) {
			$facts = published_on( $article );
		} elseif ( 'event' === $kind && $article['dates'] ) {
			$facts = event_when( $article, next_date( $article ) );
		}

		$html .= sprintf(
			'<li class="slate-card"><a href="%s">%s%s<span class="slate-card__title">%s</span></a>%s</li>',
			esc_url( item_url( $kind, $article['handle'] ) ),
			$article['image'] ? image( array( 'alt' => '' ) + $article['image'], '(min-width: 48rem) 22rem, 100vw' ) : '',
			'' === $facts ? '' : '<span class="slate-quiet">' . esc_html( $facts ) . '</span>',
			esc_html( $article['title'] ),
			'' === $article['summary'] ? '' : '<p>' . esc_html( $article['summary'] ) . '</p>'
		);
	}

	$html .= '</ul>';

	return $options['paginate'] ? $html . pagination( (int) $answer['meta']['last_page'], __( 'More pages', 'slate-commerce' ) ) : $html;
}

function render_article(): string {
	$viewed = viewed();

	if ( ! $viewed || ! isset( ARTICLES[ $viewed['kind'] ] ) ) {
		// Only people who edit the page see it like this...
		return '<p class="slate-notice">' . esc_html__( 'Your posts, events, and guides from Slate show here.', 'slate-commerce' ) . '</p>';
	}

	$article = $viewed['item'];

	if ( is_wp_error( $article ) ) {
		return notice( $article, __( 'We couldn’t find that.', 'slate-commerce' ) );
	}

	$facts = '';

	if ( 'post' === $viewed['kind'] ) {
		$facts = published_on( $article );

		if ( '' !== $article['author'] ) {
			/* translators: 1: a date, 2: a person's name */
			$facts = sprintf( __( '%1$s, by %2$s', 'slate-commerce' ), $facts, $article['author'] );
		}

		$facts = '<p class="slate-quiet">' . esc_html( $facts ) . '</p>';
	} elseif ( 'event' === $viewed['kind'] ) {
		$facts = event_facts( $article );
	}

	return sprintf(
		'<article class="slate-article">%s%s%s</article>',
		$facts,
		$article['image'] ? image( $article['image'], '(min-width: 48rem) 45rem, 100vw', false ) : '',
		rich_text( $article['body_html'], 'slate-article__text' )
	);
}

function published_on( array $article ): string {
	return wp_date( get_option( 'date_format' ), strtotime( $article['published_at'] ) );
}

/** The date that comes next, or the first when they are all over. */
function next_date( array $event ): array {
	foreach ( $event['dates'] as $date ) {
		if ( ! $date['canceled'] && ! is_over( $date ) ) {
			return $date;
		}
	}

	return $event['dates'][0];
}

/** Slate counts three hours for a date without an end. */
function is_over( array $date ): bool {
	$ends = $date['ends_at'] ? strtotime( $date['ends_at'] ) : strtotime( $date['starts_at'] ) + 3 * HOUR_IN_SECONDS;

	return $ends <= time();
}

/** When a date is, where the event is. */
function event_when( array $event, array $date ): string {
	try {
		$zone = new DateTimeZone( $event['time_zone'] );
	} catch ( Exception $e ) {
		$zone = wp_timezone();
	}

	/* translators: how a day and a time look, see https://www.php.net/manual/datetime.format.php */
	$day    = __( 'l, F j, Y', 'slate-commerce' );
	$time   = get_option( 'time_format' );
	$starts = strtotime( $date['starts_at'] );
	/* translators: 1: a day, 2: a time */
	$both = __( '%1$s, %2$s', 'slate-commerce' );
	$text = sprintf( $both, wp_date( $day, $starts, $zone ), wp_date( $time, $starts, $zone ) );

	if ( ! $date['ends_at'] ) {
		return $text;
	}

	$ends  = strtotime( $date['ends_at'] );
	$until = wp_date( $time, $ends, $zone );

	if ( wp_date( 'Y-m-d', $starts, $zone ) !== wp_date( 'Y-m-d', $ends, $zone ) ) {
		$until = sprintf( $both, wp_date( $day, $ends, $zone ), $until );
	}

	/* translators: 1: when something starts, 2: when it ends */
	return sprintf( __( '%1$s to %2$s', 'slate-commerce' ), $text, $until );
}

function event_facts( array $event ): string {
	$html  = '<div class="slate-event">';
	$place = implode( ', ', array_filter( array( $event['place'], $event['address'] ) ) );

	if ( '' !== $place ) {
		$html .= '<p>' . esc_html( $place ) . '</p>';
	}

	if ( 'tickets' === $event['admission'] ) {
		$html .= '<p>' . esc_html(
			$event['price']
				/* translators: %s: the price of a ticket */
				? sprintf( __( 'Tickets are %s each', 'slate-commerce' ), money( $event['price'], $event['currency'] ) )
				: __( 'Tickets are free', 'slate-commerce' )
		) . '</p>';
	}

	$coming = array_filter( $event['dates'], static fn( $date ) => ! is_over( $date ) );

	if ( ! $coming ) {
		return $html . '<p>' . esc_html__( 'This event is over.', 'slate-commerce' ) . '</p></div>';
	}

	$html .= '<ul class="slate-rows">';

	foreach ( $coming as $date ) {
		$then = '';

		if ( $date['canceled'] ) {
			$then = esc_html__( 'Canceled', 'slate-commerce' );
		} elseif ( $date['tickets_url'] ) {
			$then = sprintf(
				'<a href="%s">%s</a>',
				esc_url( $date['tickets_url'] ),
				/* translators: %d: how many tickets are left */
				esc_html( null === $date['seats_left'] ? __( 'Get tickets', 'slate-commerce' ) : sprintf( __( 'Get tickets (%d left)', 'slate-commerce' ), $date['seats_left'] ) )
			);
		} elseif ( 'tickets' === $event['admission'] && 0 === $date['seats_left'] ) {
			$then = esc_html__( 'Full', 'slate-commerce' );
		}

		$html .= '<li><span>' . esc_html( event_when( $event, $date ) ) . '</span>' . ( '' === $then ? '' : "<span>$then</span>" ) . '</li>';
	}

	return $html . '</ul></div>';
}

/** Describes a post or an event to search engines. */
function article_data( string $kind, array $article ): array {
	$image = $article['image']['url'] ?? '';

	if ( 'event' !== $kind ) {
		return array_filter(
			array(
				'@context'      => 'https://schema.org',
				'@type'         => 'post' === $kind ? 'BlogPosting' : 'Article',
				'headline'      => $article['title'],
				'datePublished' => $article['published_at'],
				'author'        => '' === $article['author'] ? null : array( '@type' => 'Person', 'name' => $article['author'] ),
				'image'         => $image,
				'url'           => canonical(),
			)
		);
	}

	if ( ! $article['dates'] ) {
		return array();
	}

	$date = next_date( $article );

	return array_filter(
		array(
			'@context'    => 'https://schema.org',
			'@type'       => 'Event',
			'name'        => $article['title'],
			'description' => meta_description(),
			'startDate'   => $date['starts_at'],
			'endDate'     => $date['ends_at'],
			'eventStatus' => 'https://schema.org/' . ( $date['canceled'] ? 'EventCancelled' : 'EventScheduled' ),
			'location'    => array_filter( array( '@type' => 'Place', 'name' => $article['place'], 'address' => $article['address'] ) ),
			'image'       => $image,
			'url'         => canonical(),
		)
	);
}
