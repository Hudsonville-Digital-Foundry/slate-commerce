<?php

namespace SlateCommerce;

use WP_Error;

defined( 'ABSPATH' ) || exit;

function settings_url(): string {
	return admin_url( 'options-general.php?page=slate-commerce' );
}

add_action(
	'admin_menu',
	static function () {
		add_options_page( 'Slate', 'Slate', 'manage_options', 'slate-commerce', __NAMESPACE__ . '\\settings_page' );
	}
);

add_filter(
	'plugin_action_links_' . plugin_basename( PLUGIN_FILE ),
	static fn( array $links ): array => array_merge(
		array( '<a href="' . esc_url( settings_url() ) . '">' . esc_html__( 'Settings', 'slate-commerce' ) . '</a>' ),
		$links
	)
);

add_action(
	'admin_notices',
	static function () {
		if ( is_connected() || ! current_user_can( 'manage_options' ) || 'plugins' !== get_current_screen()->id ) {
			return;
		}

		printf(
			'<div class="notice notice-info"><p>%s <a href="%s">%s</a></p></div>',
			esc_html__( 'Slate Commerce needs the address of your store.', 'slate-commerce' ),
			esc_url( settings_url() ),
			esc_html__( 'Connect your store', 'slate-commerce' )
		);
	}
);

add_filter(
	'display_post_states',
	static function ( array $states, $post ): array {
		$kind   = array_search( $post->ID, settings()['pages'], true );
		$labels = array(
			'shop'       => __( 'Slate shop', 'slate-commerce' ),
			'cart'       => __( 'Slate cart', 'slate-commerce' ),
			'account'    => __( 'Slate account', 'slate-commerce' ),
			'product'    => __( 'Slate: shows every product', 'slate-commerce' ),
			'collection' => __( 'Slate: shows every collection', 'slate-commerce' ),
			'article'    => __( 'Slate: shows every post, event, and guide', 'slate-commerce' ),
		);

		return $kind ? array_merge( $states, array( 'slate' => $labels[ $kind ] ) ) : $states;
	},
	10,
	2
);

// Sites from before there were accounts or articles get their pages with the update...
add_action(
	'admin_init',
	static function () {
		$saved = get_option( OPTION );

		$missing = array_filter( array( 'account', 'article' ), static fn( $kind ) => ! isset( $saved['pages'][ $kind ] ) );

		if ( ! is_connected() || ! $missing || ! current_user_can( 'manage_options' ) ) {
			return;
		}

		$settings = settings();
		$pages    = create_pages( $settings['pages'], $missing );

		update_option( OPTION, array_merge( $settings, array( 'pages' => $pages ) ) );
	}
);

/**
 * Checks that a Slate store answers at this address.
 *
 * @return string|WP_Error The address, tidied up.
 */
function connect( string $address ) {
	$address = trim( $address );

	if ( '' !== $address && ! preg_match( '#^https?://#i', $address ) ) {
		$address = 'https://' . $address;
	}

	// People copy the address of the admin or of the API...
	$url = esc_url_raw( preg_replace( '#/(admin|api|login)(/.*)?$#', '', rtrim( $address, '/' ) ), array( 'http', 'https' ) );

	if ( ! wp_parse_url( $url, PHP_URL_HOST ) ) {
		return new WP_Error( 'slate_address', __( 'Enter the address of your Slate store, such as https://store.example.com.', 'slate-commerce' ) );
	}

	if ( is_ssl() && 0 === stripos( $url, 'http://' ) ) {
		return new WP_Error( 'slate_address', __( 'This site uses HTTPS, so browsers only let it use a Slate store that does too. Use an address that starts with https://.', 'slate-commerce' ) );
	}

	$store = request( $url, '/store' );

	if ( ! is_wp_error( $store ) && is_string( $store['name'] ?? null ) && is_string( $store['currency'] ?? null ) ) {
		return $url;
	}

	if ( is_wp_error( $store ) && 400 === $store->get_error_data() ) {
		return new WP_Error( 'slate_address', __( 'Slate doesn’t know itself by this address. Use the address that is set as APP_URL in Slate.', 'slate-commerce' ) );
	}

	return new WP_Error(
		'slate_address',
		sprintf(
			/* translators: 1: an address, 2: what went wrong */
			__( 'No Slate store answered at %1$s. %2$s', 'slate-commerce' ),
			$url,
			is_wp_error( $store ) ? $store->get_error_message() : ''
		)
	);
}

/** @param array<string, mixed> $form */
function save( array $form ): ?WP_Error {
	$settings = settings();
	$first    = ! is_connected();
	$address  = (string) ( $form['url'] ?? '' );

	if ( $first || rtrim( trim( $address ), '/' ) !== $settings['url'] ) {
		$url = connect( $address );

		if ( is_wp_error( $url ) ) {
			return $url;
		}

		$settings['url'] = $url;
	}

	if ( $first && ! get_option( OPTION ) ) {
		$settings = array_merge( $settings, woocommerce_bases() );
	}

	$bases = array();

	foreach ( BASES as $kind => $fallback ) {
		$name = $kind . '_base';

		if ( isset( $form[ $name ] ) ) {
			$settings[ $name ] = clean_base( (string) $form[ $name ], $fallback );
		}

		$bases[] = $settings[ $name ];
	}

	if ( count( array_unique( $bases ) ) < count( $bases ) ) {
		return new WP_Error( 'slate_base', __( 'Products, collections, posts, events, and guides each need a different address.', 'slate-commerce' ) );
	}

	foreach ( array_keys( $settings['pages'] ) as $kind ) {
		$settings['pages'][ $kind ] = absint( $form['pages'][ $kind ] ?? $settings['pages'][ $kind ] );
	}

	$chosen = array_filter( $settings['pages'] );

	if ( count( array_unique( $chosen ) ) < count( $chosen ) ) {
		return new WP_Error( 'slate_pages', __( 'Choose a different page for each part of the shop.', 'slate-commerce' ) );
	}

	$settings['pages'] = create_pages( $settings['pages'] );

	update_option( OPTION, $settings );
	forget_answers();

	return null;
}

add_action(
	'admin_post_slate_commerce',
	static function () {
		if ( ! current_user_can( 'manage_options' ) ) {
			wp_die( esc_html__( 'You are not allowed to do that.', 'slate-commerce' ), 403 );
		}

		check_admin_referer( 'slate_commerce' );

		$back = settings_url();

		if ( isset( $_POST['refresh'] ) ) {
			forget_answers();
			add_settings_error( 'slate_commerce', 'refreshed', __( 'The shop now shows the latest products.', 'slate-commerce' ), 'success' );
		} else {
			$form    = array_intersect_key( wp_unslash( $_POST ), array_flip( array_merge( array( 'url', 'pages' ), array_map( static fn( $kind ) => $kind . '_base', array_keys( BASES ) ) ) ) ); // phpcs:ignore WordPress.Security.ValidatedSanitizedInput
			$problem = save( $form );

			if ( $problem ) {
				add_settings_error( 'slate_commerce', $problem->get_error_code(), $problem->get_error_message() );
				$back = add_query_arg( 'address', rawurlencode( (string) ( $form['url'] ?? '' ) ), $back );
			} else {
				add_settings_error( 'slate_commerce', 'saved', __( 'Saved.', 'slate-commerce' ), 'success' );
			}
		}

		set_transient( 'settings_errors', get_settings_errors(), 30 );
		wp_safe_redirect( add_query_arg( 'settings-updated', 'true', $back ) );
		exit;
	}
);

function settings_page(): void {
	$settings = settings();
	$address  = isset( $_GET['address'] ) ? sanitize_text_field( wp_unslash( $_GET['address'] ) ) : $settings['url']; // phpcs:ignore WordPress.Security.NonceVerification
	$store    = is_connected() ? read( '/store' ) : null;
	?>
	<div class="wrap">
		<h1>Slate</h1>

		<?php if ( null === $store ) : ?>
			<p><?php esc_html_e( 'Connect your Slate store to sell on this site. This adds pages for your shop and cart, and leaves your other pages as they are.', 'slate-commerce' ); ?></p>
		<?php elseif ( is_wp_error( $store ) ) : ?>
			<div class="notice notice-error inline"><p><?php echo esc_html( __( 'Slate doesn’t answer right now.', 'slate-commerce' ) . ' ' . $store->get_error_message() ); ?></p></div>
		<?php else : ?>
			<p>
				<?php
				/* translators: %s: the store's name */
				echo esc_html( sprintf( __( 'Connected to %s.', 'slate-commerce' ), $store['name'] ) );
				?>
				<a href="<?php echo esc_url( page_url( 'shop' ) ); ?>"><?php esc_html_e( 'See your shop', 'slate-commerce' ); ?></a>
				&middot; <a href="<?php echo esc_url( $settings['url'] . '/admin' ); ?>"><?php esc_html_e( 'Open Slate’s admin', 'slate-commerce' ); ?></a>
			</p>
		<?php endif; ?>

		<?php if ( is_preview_store() && is_connected() ) : ?>
			<div class="notice notice-info inline"><p>
				<?php esc_html_e( 'WooCommerce is still running, so shoppers keep using it. Slate’s product addresses start with “slate-” and search engines are told to skip Slate’s pages. When you deactivate WooCommerce, Slate takes over the addresses below.', 'slate-commerce' ); ?>
			</p></div>
		<?php endif; ?>

		<form method="post" action="<?php echo esc_url( admin_url( 'admin-post.php' ) ); ?>">
			<input type="hidden" name="action" value="slate_commerce" />
			<?php wp_nonce_field( 'slate_commerce' ); ?>
			<table class="form-table" role="presentation">
				<tr>
					<th scope="row"><label for="slate-url"><?php esc_html_e( 'Address of your Slate store', 'slate-commerce' ); ?></label></th>
					<td>
						<input type="text" inputmode="url" id="slate-url" name="url" class="regular-text" required placeholder="https://store.example.com" value="<?php echo esc_attr( $address ); ?>" />
						<p class="description"><?php esc_html_e( 'Without /admin. In Slate, set STOREFRONT_URL to the address of this site.', 'slate-commerce' ); ?></p>
					</td>
				</tr>
				<?php if ( is_connected() ) : ?>
					<?php
					$labels = array(
						'shop'       => __( 'Shop page', 'slate-commerce' ),
						'cart'       => __( 'Cart page', 'slate-commerce' ),
						'account'    => __( 'Account page', 'slate-commerce' ),
						'product'    => __( 'Page that shows a product', 'slate-commerce' ),
						'collection' => __( 'Page that shows a collection', 'slate-commerce' ),
						'article'    => __( 'Page that shows a post, event, or guide', 'slate-commerce' ),
					);

					foreach ( $labels as $kind => $label ) :
						?>
						<tr>
							<th scope="row"><label for="slate-page-<?php echo esc_attr( $kind ); ?>"><?php echo esc_html( $label ); ?></label></th>
							<td>
								<?php
								wp_dropdown_pages(
									array(
										'name'              => 'pages[' . esc_attr( $kind ) . ']',
										'id'                => 'slate-page-' . esc_attr( $kind ),
										'selected'          => (int) $settings['pages'][ $kind ],
										'show_option_none'  => esc_html__( 'Make a new page', 'slate-commerce' ),
										'option_none_value' => 0,
									)
								);

								if ( page_exists( $settings['pages'][ $kind ] ) ) {
									printf( ' <a href="%s">%s</a>', esc_url( (string) get_edit_post_link( $settings['pages'][ $kind ] ) ), esc_html__( 'Edit', 'slate-commerce' ) );
								}
								?>
							</td>
						</tr>
					<?php endforeach; ?>
					<?php
					$labels = array(
						'product'    => __( 'Product addresses', 'slate-commerce' ),
						'collection' => __( 'Collection addresses', 'slate-commerce' ),
						'post'       => __( 'Post addresses', 'slate-commerce' ),
						'event'      => __( 'Event addresses', 'slate-commerce' ),
						'guide'      => __( 'Guide addresses', 'slate-commerce' ),
					);

					foreach ( $labels as $kind => $label ) :
						?>
						<tr>
							<th scope="row"><label for="slate-base-<?php echo esc_attr( $kind ); ?>"><?php echo esc_html( $label ); ?></label></th>
							<td>
								<code><?php echo esc_html( home_url( '/' ) ); ?></code>
								<input type="text" id="slate-base-<?php echo esc_attr( $kind ); ?>" name="<?php echo esc_attr( $kind ); ?>_base" value="<?php echo esc_attr( $settings[ $kind . '_base' ] ); ?>" />
								<code>/…</code>
							</td>
						</tr>
					<?php endforeach; ?>
				<?php endif; ?>
			</table>
			<?php submit_button( is_connected() ? __( 'Save', 'slate-commerce' ) : __( 'Connect', 'slate-commerce' ), 'primary', 'save', false ); ?>
			<?php if ( is_connected() ) : ?>
				<?php submit_button( __( 'Refresh products now', 'slate-commerce' ), 'secondary', 'refresh', false ); ?>
				<p class="description"><?php esc_html_e( 'Changes in Slate show here within five minutes. The cart and checkout always use the latest prices and stock.', 'slate-commerce' ); ?></p>
			<?php endif; ?>
		</form>

		<?php if ( is_connected() ) : ?>
			<h2><?php esc_html_e( 'Showing things elsewhere', 'slate-commerce' ); ?></h2>
			<p><?php esc_html_e( 'In the block editor, look for the blocks that start with “Slate”. In other editors, use these shortcodes:', 'slate-commerce' ); ?></p>
			<ul>
				<li><code>[slate_products collection="kitchen" limit="4"]</code></li>
				<li><code>[slate_product handle="stoneware-mug"]</code></li>
				<li><code>[slate_collections]</code></li>
				<li><code>[slate_events]</code>, <code>[slate_posts]</code>, <code>[slate_guides]</code></li>
				<li><code>[slate_cart_link]</code> <?php esc_html_e( 'for your header', 'slate-commerce' ); ?></li>
				<li><code>[slate_account_link]</code> <?php esc_html_e( 'for your header', 'slate-commerce' ); ?></li>
			</ul>
		<?php endif; ?>
	</div>
	<?php
}
