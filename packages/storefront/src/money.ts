/** Writes an amount the way people read it: formatMoney(1250, 'USD') is $12.50. */
export function formatMoney(amount: number, currency: string, locale?: string): string {
    const format = new Intl.NumberFormat(locale, { style: 'currency', currency });

    return format.format(amount / 10 ** (format.resolvedOptions().maximumFractionDigits ?? 2));
}
