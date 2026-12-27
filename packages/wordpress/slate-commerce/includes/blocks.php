<?php

namespace SlateCommerce;

defined( 'ABSPATH' ) || exit;

/**
 * Every block is also a shortcode with the same options, for the classic
 * editor and page builders: slate/cart-link is [slate_cart_link].
 */
function blocks(): array {
	return array(
		'products'    => array(
			'title'       => __( 'Slate products', 'slate-commerce' ),
			'description' => __( 'A list of products from your Slate store.', 'slate-commerce' ),
			'icon'        => 'grid-view',
			'render'      => __NAMESPACE__ . '\\render_products',
			'options'     => array(
				'collection' => '',
				'tag'        => '',
				'search'     => '',
				'sort'       => '',
				'limit'      => 24,
				'columns'    => 4,
				'controls'   => false,
				'paginate'   => false,
			),
		),
		'collections' => array(
			'title'       => __( 'Slate collections', 'slate-commerce' ),
			'description' => __( 'Links to the collections in your Slate store.', 'slate-commerce' ),
			'icon'        => 'category',
			'render'      => __NAMESPACE__ . '\\render_collections',
			'options'     => array( 'columns' => 4 ),
		),
		'product'     => array(
			'title'       => __( 'Slate product', 'slate-commerce' ),
			'description' => __( 'One product, with its pictures and a button to buy it.', 'slate-commerce' ),
			'icon'        => 'products',
			'render'      => __NAMESPACE__ . '\\render_product',
			'options'     => array(
				'handle'  => '',
				'title'   => 'auto',
				'reviews' => 'auto',
			),
		),
		'cart'        => array(
			'title'       => __( 'Slate cart', 'slate-commerce' ),
			'description' => __( 'The shopper’s cart, with the way to the checkout.', 'slate-commerce' ),
			'icon'        => 'cart',
			'render'      => __NAMESPACE__ . '\\render_cart',
			'options'     => array(),
		),
		'cart-link'   => array(
			'title'       => __( 'Slate cart link', 'slate-commerce' ),
			'description' => __( 'A link to the cart that shows how much is in it, for your header.', 'slate-commerce' ),
			'icon'        => 'cart',
			'render'      => __NAMESPACE__ . '\\render_cart_link',
			'options'     => array(),
		),
		'account'     => array(
			'title'       => __( 'Slate account', 'slate-commerce' ),
			'description' => __( 'Lets customers sign in, and shows their orders, addresses and reviews.', 'slate-commerce' ),
			'icon'        => 'admin-users',
			'render'      => __NAMESPACE__ . '\\render_account',
			'options'     => array(),
		),
		'account-link' => array(
			'title'       => __( 'Slate account link', 'slate-commerce' ),
			'description' => __( 'A link to the customer’s account, for your header.', 'slate-commerce' ),
			'icon'        => 'admin-users',
			'render'      => __NAMESPACE__ . '\\render_account_link',
			'options'     => array(),
		),
		'posts'       => array(
			'title'       => __( 'Slate posts', 'slate-commerce' ),
			'description' => __( 'The blog posts that you write in Slate, the latest first.', 'slate-commerce' ),
			'icon'        => 'admin-post',
			'render'      => __NAMESPACE__ . '\\render_posts',
			'options'     => array(
				'tag'      => '',
				'limit'    => 12,
				'columns'  => 3,
				'paginate' => false,
			),
		),
		'events'      => array(
			'title'       => __( 'Slate events', 'slate-commerce' ),
			'description' => __( 'What you host, the next event first.', 'slate-commerce' ),
			'icon'        => 'calendar-alt',
			'render'      => __NAMESPACE__ . '\\render_events',
			'options'     => array(
				'limit'    => 12,
				'columns'  => 3,
				'paginate' => false,
			),
		),
		'guides'      => array(
			'title'       => __( 'Slate guides', 'slate-commerce' ),
			'description' => __( 'The repair guides that you share with your customers.', 'slate-commerce' ),
			'icon'        => 'book',
			'render'      => __NAMESPACE__ . '\\render_guides',
			'options'     => array(
				'limit'    => 12,
				'columns'  => 3,
				'paginate' => false,
			),
		),
		'article'     => array(
			'title'       => __( 'Slate post, event, or guide', 'slate-commerce' ),
			'description' => __( 'Shows the one that the visitor opened. It belongs on the page that shows every post, event, and guide.', 'slate-commerce' ),
			'icon'        => 'media-document',
			'render'      => __NAMESPACE__ . '\\render_article',
			'options'     => array(),
		),
	);
}

/** Gives what was filled in the same types as the options' defaults. */
function with_defaults( array $given, array $options ): array {
	foreach ( $options as $name => $default ) {
		$value = $given[ $name ] ?? $default;

		if ( is_bool( $default ) ) {
			$options[ $name ] = filter_var( $value, FILTER_VALIDATE_BOOLEAN );
		} elseif ( is_int( $default ) ) {
			$options[ $name ] = (int) $value;
		} else {
			$options[ $name ] = sanitize_text_field( (string) $value );
		}
	}

	return $options;
}

function output( array $block, array $given, string $attributes ): string {
	wp_enqueue_style( 'slate-commerce' );
	wp_enqueue_script( 'slate-commerce' );

	$html = ( $block['render'] )( with_defaults( $given, $block['options'] ) );

	// WordPress would run shortcodes that it finds in a product's text...
	return '<div ' . $attributes . '>' . strtr( $html, array( '[' => '&#91;', ']' => '&#93;' ) ) . '</div>';
}

add_action(
	'init',
	static function () {
		$assets = plugin_dir_url( PLUGIN_FILE ) . 'assets/';

		wp_register_style( 'slate-commerce', $assets . 'shop.css', array(), VERSION );
		wp_register_script(
			'slate-commerce',
			$assets . 'shop.js',
			array(),
			VERSION,
			array(
				'in_footer' => true,
				'strategy'  => 'defer',
			)
		);
		wp_register_script(
			'slate-commerce-editor',
			$assets . 'editor.js',
			array( 'wp-blocks', 'wp-element', 'wp-components', 'wp-block-editor', 'wp-server-side-render' ),
			VERSION,
			true
		);

		$described = array();

		foreach ( blocks() as $name => $block ) {
			$attributes = array();

			foreach ( $block['options'] as $option => $default ) {
				$types                 = array( 'boolean' => 'boolean', 'integer' => 'integer', 'string' => 'string' );
				$attributes[ $option ] = array(
					'type'    => $types[ gettype( $default ) ],
					'default' => $default,
				);
			}

			$supports = array(
				'html'       => false,
				'align'      => in_array( $name, array( 'cart-link', 'account-link' ), true ) ? false : array( 'wide', 'full' ),
				'spacing'    => array( 'margin' => true, 'padding' => true ),
				'typography' => array( 'fontSize' => true ),
			);

			register_block_type(
				"slate/{$name}",
				array(
					'api_version'           => 3,
					'title'                 => $block['title'],
					'description'           => $block['description'],
					'category'              => 'widgets',
					'icon'                  => $block['icon'],
					'keywords'              => array( 'shop', 'store', 'slate' ),
					'attributes'            => $attributes,
					'supports'              => $supports,
					'editor_script_handles' => array( 'slate-commerce-editor' ),
					'style_handles'         => array( 'slate-commerce' ),
					'render_callback'       => static fn( $given ) => output( $block, $given, get_block_wrapper_attributes() ),
				)
			);

			add_shortcode(
				'slate_' . str_replace( '-', '_', $name ),
				static fn( $given ) => output( $block, (array) $given, 'class="wp-block-slate-' . esc_attr( $name ) . '"' )
			);

			$described[ "slate/{$name}" ] = array(
				'options' => array_keys( $block['options'] ),
			);
		}

		wp_add_inline_script( 'slate-commerce-editor', 'window.slateCommerceEditor = ' . to_script( array( 'url' => settings()['url'], 'blocks' => $described ) ), 'before' );
	}
);

add_action(
	'wp_enqueue_scripts',
	static function () {
		if ( ! is_connected() ) {
			return;
		}

		$settings = array(
			'url'        => settings()['url'],
			'cartUrl'    => page_url( 'cart' ),
			'shopUrl'    => page_url( 'shop' ),
			'accountUrl' => page_url( 'account' ),
			// The script puts a product's handle in its place...
			'itemUrl'    => item_url( 'product', 'SLATE-HANDLE' ),
			'messages'   => array(
				'add'           => __( 'Add to cart', 'slate-commerce' ),
				'soldOut'       => __( 'Sold out', 'slate-commerce' ),
				'notAvailable'  => __( 'Not available', 'slate-commerce' ),
				'added'         => __( 'Added.', 'slate-commerce' ),
				'viewCart'      => __( 'View your cart', 'slate-commerce' ),
				'empty'         => __( 'Your cart is empty.', 'slate-commerce' ),
				'shop'          => __( 'Go to the shop', 'slate-commerce' ),
				'remove'        => __( 'Remove', 'slate-commerce' ),
				'quantity'      => __( 'Quantity', 'slate-commerce' ),
				'discount'      => __( 'Discount', 'slate-commerce' ),
				'discountCode'  => __( 'Discount code', 'slate-commerce' ),
				'apply'         => __( 'Apply', 'slate-commerce' ),
				'subtotal'      => __( 'Subtotal', 'slate-commerce' ),
				'atCheckout'    => __( 'Delivery and tax are added at checkout.', 'slate-commerce' ),
				'taxIncluded'   => __( 'Any tax is included. Delivery is added at checkout.', 'slate-commerce' ),
				'checkOut'      => __( 'Check out', 'slate-commerce' ),
				'unreachable'   => __( 'We can’t reach the shop right now. Try again in a moment.', 'slate-commerce' ),
				/* translators: %s: a number from 1 to 5 */
				'stars'         => __( '%s of 5 stars', 'slate-commerce' ),
				'verified'      => __( 'Verified buyer', 'slate-commerce' ),
				'reply'         => __( 'The store replied', 'slate-commerce' ),
				'reviewSent'    => __( 'Thank you. We read reviews before we show them here.', 'slate-commerce' ),
				/* translators: %s: the number of an order */
				'order'         => __( 'Order %s', 'slate-commerce' ),
				/* translators: %s: an amount of money */
				'credit'        => __( 'You have %s of store credit. You can use it at checkout.', 'slate-commerce' ),
				/* translators: %s: a number of points */
				'points'        => __( 'You have %s points. You\'ll earn more when you buy something.', 'slate-commerce' ),
				/* translators: %s: a number of points */
				'takes'         => __( '%s points', 'slate-commerce' ),
				/* translators: %s: a number of points */
				'toGo'          => __( '%s to go', 'slate-commerce' ),
				'inStore'       => __( 'Ask for it at the counter', 'slate-commerce' ),
				/* translators: %s: an amount of money */
				'redeem'        => __( 'Get %s of store credit', 'slate-commerce' ),
				/* translators: 1: the name of a level, 2: a number such as 1.5 */
				'level'         => __( 'You\'re on the %1$s level. Your orders earn %2$s times the points.', 'slate-commerce' ),
				/* translators: 1: an amount of money, 2: the name of a level */
				'nextLevel'     => __( 'Spend %1$s more to reach %2$s.', 'slate-commerce' ),
				/* translators: %s: a code */
				'yourCode'      => __( 'Your code is %s.', 'slate-commerce' ),
				/* translators: %s: a number of points */
				'forYou'        => __( 'You get %s points after a friend’s first order.', 'slate-commerce' ),
				/* translators: %s: a number of points */
				'forFriend'     => __( 'Your friend gets %s points.', 'slate-commerce' ),
				/* translators: %s: a number of points */
				'birthday'      => __( 'Tell us your birthday and get %s points each year. You can only enter it once, so check it first.', 'slate-commerce' ),
				'noOrders'      => __( 'You haven’t ordered anything yet.', 'slate-commerce' ),
				'noAddresses'   => __( 'You have no addresses yet.', 'slate-commerce' ),
				'default'       => __( 'Default', 'slate-commerce' ),
				'change'        => __( 'Change', 'slate-commerce' ),
				'delete'        => __( 'Delete', 'slate-commerce' ),
				'saved'         => __( 'Saved.', 'slate-commerce' ),
				/* translators: 1: phone number, 2: word to reply */
				'textsInvited'  => __( 'We sent a text to %1$s. Reply %2$s to it to get our texts.', 'slate-commerce' ),
				/* translators: %s: phone number */
				'textsJoined'   => __( 'You\'re getting our texts at %s.', 'slate-commerce' ),
				/* translators: 1: phone number, 2: the store's phone number */
				'textsStopped'  => __( 'You\'ve stopped our texts to %1$s. Changed your mind? Text START to %2$s from that phone.', 'slate-commerce' ),
				/* translators: %s: email address */
				'codeEmailed'   => __( 'We sent a code to %s. It works for 15 minutes.', 'slate-commerce' ),
				'codeTexted'    => __( 'If you\'ve added a phone number to your account, we\'ve texted you a new code. If not, it\'s in your email. It works for 15 minutes.', 'slate-commerce' ),
				/* translators: %s: phone number */
				'codePhone'     => __( 'When you sign in, you can get your code by text at %s. We can still email it too.', 'slate-commerce' ),
				'codePhoneSent' => __( 'We\'ve texted you a code. Enter it here to confirm that the number is yours.', 'slate-commerce' ),
				'noCodePhone'   => __( 'Want your sign-in codes by text? Add your number.', 'slate-commerce' ),
				'gettingReady'  => __( 'Getting ready', 'slate-commerce' ),
				'partlySent'    => __( 'Partly sent', 'slate-commerce' ),
				'sent'          => __( 'Sent', 'slate-commerce' ),
				'canceled'      => __( 'Canceled', 'slate-commerce' ),
				'refunded'      => __( 'Refunded', 'slate-commerce' ),
				'pending'       => __( 'Waiting for the store', 'slate-commerce' ),
				'published'     => __( 'Published', 'slate-commerce' ),
				'rejected'      => __( 'Not shown', 'slate-commerce' ),
			),
		);

		wp_add_inline_script( 'slate-commerce', 'window.slateCommerce = ' . to_script( $settings ), 'before' );

		// Loaded early, so that the page doesn't jump...
		if ( is_page( array_filter( settings()['pages'] ) ?: -1 ) ) {
			wp_enqueue_style( 'slate-commerce' );
		}
	}
);

function to_script( array $value ): string {
	return wp_json_encode( $value, JSON_HEX_TAG | JSON_HEX_AMP | JSON_UNESCAPED_SLASHES ) . ';';
}
