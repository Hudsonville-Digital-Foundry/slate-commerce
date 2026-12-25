import { usePage } from '@inertiajs/react';

export function decimalsOf(currency: string): number {
    return new Intl.NumberFormat('en', { style: 'currency', currency }).resolvedOptions().maximumFractionDigits ?? 2;
}

export function formatMoney(amount: number, currency: string): string {
    return new Intl.NumberFormat(undefined, { style: 'currency', currency }).format(
        amount / 10 ** decimalsOf(currency),
    );
}

/** Reads what someone typed, or returns null when it isn't an amount. */
export function parseMoney(text: string, currency: string): number | null {
    const places = decimalsOf(currency);
    const match = /^(\d+)(?:\.(\d*))?$/.exec(text.trim().replaceAll(',', ''));

    if (!match || (match[2] ?? '').length > places) {
        return null;
    }

    return Number(match[1] + (match[2] ?? '').padEnd(places, '0'));
}

export function toDecimal(amount: number, currency: string): string {
    return (amount / 10 ** decimalsOf(currency)).toFixed(decimalsOf(currency));
}

export function useMoney() {
    const { currency } = usePage().props.store;

    return { currency, money: (amount: number, other?: string) => formatMoney(amount, other ?? currency) };
}

export function formatDay(value: string): string {
    return new Date(value).toLocaleDateString(undefined, { dateStyle: 'long' });
}

export function formatDate(value: string | null): string {
    return value ? new Date(value).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' }) : '';
}
