<?php

namespace SlateCommerce;

use NumberFormatter;

defined( 'ABSPATH' ) || exit;

/** How many decimals a currency has. Slate keeps amounts in its smallest unit. */
function decimals( string $currency ): int {
	if ( class_exists( NumberFormatter::class ) ) {
		$format = new NumberFormatter( 'en_US', NumberFormatter::CURRENCY );
		$format->setTextAttribute( NumberFormatter::CURRENCY_CODE, $currency );

		return (int) $format->getAttribute( NumberFormatter::FRACTION_DIGITS );
	}

	if ( in_array( $currency, array( 'BIF', 'CLP', 'DJF', 'GNF', 'ISK', 'JPY', 'KMF', 'KRW', 'PYG', 'RWF', 'UGX', 'VND', 'VUV', 'XAF', 'XOF', 'XPF' ), true ) ) {
		return 0;
	}

	return in_array( $currency, array( 'BHD', 'IQD', 'JOD', 'KWD', 'LYD', 'OMR', 'TND' ), true ) ? 3 : 2;
}

/** An amount as machines read it, such as 12.50. */
function decimal( int $amount, string $currency ): string {
	$decimals = decimals( $currency );

	return number_format( $amount / 10 ** $decimals, $decimals, '.', '' );
}

/** An amount as people read it, such as $12.50. */
function money( int $amount, string $currency ): string {
	$decimals = decimals( $currency );
	$value    = $amount / 10 ** $decimals;

	if ( class_exists( NumberFormatter::class ) ) {
		return (string) ( new NumberFormatter( get_locale(), NumberFormatter::CURRENCY ) )->formatCurrency( $value, $currency );
	}

	$number = number_format_i18n( $value, $decimals );

	return 'USD' === $currency ? '$' . $number : $number . ' ' . $currency;
}
