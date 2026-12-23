import { usePage } from '@inertiajs/react';

export const weightUnits = ['g', 'kg', 'oz', 'lb'] as const;
export type WeightUnit = (typeof weightUnits)[number];

const grams: Record<WeightUnit, number> = { g: 1, kg: 1000, oz: 28.349523125, lb: 453.59237 };
// Slate keeps whole grams, so more decimals would show how they were rounded...
const decimals: Record<WeightUnit, number> = { g: 0, kg: 3, oz: 1, lb: 2 };

export const toGrams = (amount: number, unit: WeightUnit) => Math.round(amount * grams[unit]);
export const fromGrams = (weight: number, unit: WeightUnit) =>
    String(Number((weight / grams[unit]).toFixed(decimals[unit])));

const storageKey = 'slate:weight-unit';

/** The unit that someone used last on this device, or the usual one where the store sells. */
export function usePreferredWeightUnit(): [WeightUnit, (unit: WeightUnit) => void] {
    const { currency } = usePage().props.store;
    const last = globalThis.localStorage?.getItem(storageKey) as WeightUnit | null;
    const unit = last && weightUnits.includes(last) ? last : currency === 'USD' ? 'lb' : 'kg';

    return [unit, (next) => localStorage.setItem(storageKey, next)];
}

export function formatBytes(bytes: number): string {
    const units = ['byte', 'kilobyte', 'megabyte', 'gigabyte'];
    const power = Math.min(units.length - 1, Math.floor(Math.log10(Math.max(1, bytes)) / 3));

    return new Intl.NumberFormat(undefined, {
        style: 'unit',
        unit: units[power],
        unitDisplay: power === 0 ? 'long' : 'short',
        maximumFractionDigits: power > 1 ? 1 : 0,
    }).format(bytes / 1000 ** power);
}
