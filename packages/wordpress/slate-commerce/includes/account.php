<?php

namespace SlateCommerce;

defined( 'ABSPATH' ) || exit;

/**
 * The page is the same for everyone, so caches can keep it. The script asks
 * Slate who is signed in and fills in the rest.
 */
function render_account(): string {
	return '<div class="slate-account" data-slate-account>'
		. '<p data-slate-part="loading">' . esc_html__( 'Loading your account…', 'slate-commerce' ) . '</p>'
		. '<noscript><p>' . esc_html__( 'Switch on JavaScript in your browser to see your account.', 'slate-commerce' ) . '</p></noscript>'
		. sign_in_forms()
		. '<div data-slate-part="customer" hidden>'
		. '<p><span data-slate-part="who"></span> ' . text_button( __( 'Sign out', 'slate-commerce' ), 'data-slate-part="sign-out"' ) . '</p>'
		. '<p data-slate-part="credit" hidden></p>'
		. '<div data-slate-part="rewards" hidden><h2>' . esc_html__( 'Your rewards', 'slate-commerce' ) . '</h2><p data-slate-part="points"></p><p class="slate-quiet" data-slate-part="standing" hidden></p><ul class="slate-rows" data-slate-part="offers"></ul>'
		. '<div data-slate-part="coupons" hidden><h3>' . esc_html__( 'Ready to use', 'slate-commerce' ) . '</h3><p>' . esc_html__( 'You’ll find these at checkout. Each one works once.', 'slate-commerce' ) . '</p><ul class="slate-rows" data-slate-part="coupon-list"></ul></div>'
		. reward_forms() . '</div>'
		. texts_form()
		. code_phone_forms()
		. '<h2>' . esc_html__( 'Your orders', 'slate-commerce' ) . '</h2><ul class="slate-rows" data-slate-part="orders"></ul>'
		. text_button( __( 'Show older orders', 'slate-commerce' ), 'data-slate-part="more-orders" hidden' )
		. history( 'subscriptions', __( 'Your subscriptions', 'slate-commerce' ) )
		. history( 'repairs', __( 'Your repairs', 'slate-commerce' ) )
		. history( 'tickets', __( 'Your tickets', 'slate-commerce' ) )
		. history( 'trade-ins', __( 'Your trade-ins', 'slate-commerce' ) )
		. history( 'consignments', __( 'What we sell for you', 'slate-commerce' ), '<p data-slate-part="owed"></p>' )
		. history( 'store-credit', __( 'Your store credit', 'slate-commerce' ) )
		. '<h2>' . esc_html__( 'Your addresses', 'slate-commerce' ) . '</h2><ul class="slate-addresses" data-slate-part="addresses"></ul>'
		. button( __( 'Add an address', 'slate-commerce' ), 'type="button" data-slate-part="new-address"' )
		. address_form()
		. '<div data-slate-part="own-reviews" hidden><h2>' . esc_html__( 'Your reviews', 'slate-commerce' ) . '</h2><ul class="slate-rows" data-slate-part="reviews"></ul></div>'
		. '<h2>' . esc_html__( 'Your details', 'slate-commerce' ) . '</h2>'
		. '<form class="slate-form" data-slate-part="profile">'
		. field( __( 'First name', 'slate-commerce' ), 'name="first_name" autocomplete="given-name" maxlength="100"' )
		. field( __( 'Last name', 'slate-commerce' ), 'name="last_name" autocomplete="family-name" maxlength="100"' )
		. field( __( 'Phone', 'slate-commerce' ), 'name="phone" type="tel" autocomplete="tel" maxlength="30"' )
		. checkbox( __( 'Send me news and offers by email', 'slate-commerce' ), 'accepts_marketing' )
		. '<div class="slate-wide">' . button( __( 'Save', 'slate-commerce' ), 'type="submit"' ) . '</div></form>'
		. '</div><p class="slate-message" role="status" data-slate-part="message"></p></div>';
}

/** A list that only shows for customers who have something in it. */
function history( string $part, string $title, string $intro = '' ): string {
	return sprintf( '<div data-slate-part="%1$s" hidden><h2>%2$s</h2>%3$s<ul class="slate-rows" data-slate-part="%1$s-rows"></ul>', $part, esc_html( $title ), $intro )
		. text_button( __( 'Show older ones', 'slate-commerce' ), 'data-slate-part="more-' . $part . '" hidden' ) . '</div>';
}

function reward_forms(): string {
	return '<div data-slate-part="friends" hidden><h3>' . esc_html__( 'Bring a friend', 'slate-commerce' ) . '</h3><p data-slate-part="code-to-share"></p></div>'
		. '<form class="slate-form" data-slate-part="referral" hidden>'
		. field( __( 'Did a friend bring you? Enter their code', 'slate-commerce' ), 'name="code" autocomplete="off" maxlength="20" required' )
		. '<div class="slate-wide">' . button( __( 'Save code', 'slate-commerce' ), 'type="submit"' ) . '</div></form>'
		. '<form class="slate-form" data-slate-part="birthday" hidden><p class="slate-wide" data-slate-part="birthday-points"></p>'
		. field( __( 'Month of your birthday, such as 12', 'slate-commerce' ), 'name="month" type="number" min="1" max="12" required' )
		. field( __( 'Day', 'slate-commerce' ), 'name="day" type="number" min="1" max="31" required' )
		. '<div class="slate-wide">' . button( __( 'Save birthday', 'slate-commerce' ), 'type="submit"' ) . '</div></form>';
}

function texts_form(): string {
	return '<div data-slate-part="texts" hidden><h2>' . esc_html__( 'Text messages', 'slate-commerce' ) . '</h2><p data-slate-part="texts-status"></p>'
		. '<form class="slate-form" data-slate-part="texts-form">'
		. field( __( 'Mobile number', 'slate-commerce' ), 'name="phone" type="tel" autocomplete="tel" maxlength="30" required' )
		. '<p class="slate-wide slate-quiet" data-slate-part="texts-wording"></p>'
		. '<div class="slate-wide">' . button( __( 'Text me to confirm', 'slate-commerce' ), 'type="submit"' ) . '</div></form>'
		. text_button( __( 'Stop texts', 'slate-commerce' ), 'data-slate-part="stop-texts" hidden' ) . '</div>';
}

function code_phone_forms(): string {
	return '<div data-slate-part="code-phone" hidden><h2>' . esc_html__( 'Sign in by text', 'slate-commerce' ) . '</h2><p data-slate-part="code-phone-status"></p>'
		. '<form class="slate-form" data-slate-part="code-phone-form">'
		. field( __( 'Mobile number', 'slate-commerce' ), 'name="phone" type="tel" autocomplete="tel" maxlength="30" required' )
		. '<p class="slate-wide slate-quiet">' . esc_html__( 'We\'ll text you a code now, and whenever you ask for one to sign in. Message and data rates may apply.', 'slate-commerce' ) . '</p>'
		. '<div class="slate-wide">' . button( __( 'Text me a code', 'slate-commerce' ), 'type="submit"' ) . '</div></form>'
		. '<form class="slate-form" data-slate-part="code-phone-confirm" hidden>'
		. field( __( 'Code from the text', 'slate-commerce' ), 'name="code" inputmode="numeric" autocomplete="one-time-code" maxlength="20" required' )
		. '<div class="slate-wide">' . button( __( 'Confirm my number', 'slate-commerce' ), 'type="submit"' ) . '</div></form>'
		. text_button( __( 'Stop texting me codes', 'slate-commerce' ), 'data-slate-part="remove-code-phone" hidden' ) . '</div>';
}

function sign_in_forms(): string {
	return '<div data-slate-part="guest" hidden>'
		. '<p>' . esc_html__( 'Enter your email address and we’ll send you a code to sign in with. You don’t need a password, and it works the same when you’re new here.', 'slate-commerce' ) . '</p>'
		. '<form class="slate-form" data-slate-part="email">'
		. field( __( 'Email', 'slate-commerce' ), 'name="email" type="email" autocomplete="email" maxlength="255" required' )
		. '<div class="slate-wide">' . button( __( 'Send me a code', 'slate-commerce' ), 'type="submit"' ) . '</div></form>'
		. '<form class="slate-form" data-slate-part="code" hidden><p class="slate-wide" data-slate-part="sent"></p>'
		. field( __( 'Code', 'slate-commerce' ), 'name="code" inputmode="numeric" autocomplete="one-time-code" maxlength="20" required' )
		. '<div class="slate-wide">' . button( __( 'Sign in', 'slate-commerce' ), 'type="submit"' )
		. ' ' . text_button( __( 'Text me a code instead', 'slate-commerce' ), 'data-slate-part="text-me" hidden' )
		. ' ' . text_button( __( 'Use another email address, or get a new code', 'slate-commerce' ), 'data-slate-part="again"' ) . '</div></form></div>';
}

function address_form(): string {
	return '<form class="slate-form" data-slate-part="address" hidden>'
		. field( __( 'First name', 'slate-commerce' ), 'name="first_name" autocomplete="given-name" maxlength="100" required' )
		. field( __( 'Last name', 'slate-commerce' ), 'name="last_name" autocomplete="family-name" maxlength="100" required' )
		. field( __( 'Address', 'slate-commerce' ), 'name="address1" autocomplete="address-line1" maxlength="255" required' )
		. field( __( 'Apartment or suite (optional)', 'slate-commerce' ), 'name="address2" autocomplete="address-line2" maxlength="255"' )
		. field( __( 'City', 'slate-commerce' ), 'name="city" autocomplete="address-level2" maxlength="100" required' )
		. field( __( 'State or province code (optional)', 'slate-commerce' ), 'name="region" autocomplete="address-level1" maxlength="100"' )
		. field( __( 'Postal code (optional)', 'slate-commerce' ), 'name="postal_code" autocomplete="postal-code" maxlength="20"' )
		. field( __( 'Country code, such as US', 'slate-commerce' ), 'name="country" autocomplete="country" maxlength="2" pattern="[A-Za-z]{2}" required' )
		. field( __( 'Phone (optional)', 'slate-commerce' ), 'name="phone" type="tel" autocomplete="tel" maxlength="30"' )
		. checkbox( __( 'Use this one by default', 'slate-commerce' ), 'is_default' )
		. '<div class="slate-wide">' . button( __( 'Save address', 'slate-commerce' ), 'type="submit"' )
		. ' ' . text_button( __( 'Cancel', 'slate-commerce' ), 'data-slate-part="cancel-address"' ) . '</div></form>';
}

function field( string $label, string $attributes ): string {
	return '<label>' . esc_html( $label ) . ' <input ' . $attributes . ' /></label>';
}

function checkbox( string $label, string $name ): string {
	return '<label class="slate-check slate-wide"><input type="checkbox" name="' . esc_attr( $name ) . '" /> ' . esc_html( $label ) . '</label>';
}

/** A button that looks like a link, for what matters less. */
function text_button( string $label, string $attributes ): string {
	return sprintf( '<button type="button" class="slate-link" %s>%s</button>', $attributes, esc_html( $label ) );
}

function render_account_link(): string {
	return sprintf( '<a class="slate-account-link" href="%s">%s</a>', esc_url( page_url( 'account' ) ), esc_html__( 'Your account', 'slate-commerce' ) );
}
