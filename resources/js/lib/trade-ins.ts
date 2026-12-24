import type { Customer } from '@/types';

export interface TradeInItem {
    key: string;
    /** Null for something that the store doesn't sell yet. */
    variant_id: number | null;
    title: string;
    product_type: string;
    condition: string;
    quantity: number;
    /** What the store sells one for, and pays for one. */
    price: number;
    cash: number;
    credit: number;
    variant?: { id: number; product_id: number; title: string; product?: { status: string } } | null;
}

export interface TradeIn {
    id: number;
    store_id: number;
    number: string;
    customer_id: number;
    location_id: number;
    status: 'offered' | 'accepted' | 'declined';
    currency: string;
    payout: '' | 'cash' | 'credit' | 'check';
    total: number;
    note: string;
    decided_at: string | null;
    created_at: string;
    items: TradeInItem[];
    customer?: Customer;
    user?: { name: string } | null;
    /** The lot of singles that its cards went into. */
    lot?: { id: number; name: string } | null;
}

export interface Rate {
    id: number;
    /** Empty for every type, and likewise for the condition. */
    product_type: string;
    condition: string;
    minimum_price: number;
    minimum_stock: number;
    cash_ppm: number;
    credit_ppm: number;
}

export interface Rates {
    cash_ppm: number;
    credit_ppm: number;
    types: Rate[];
}

export const statuses: Record<TradeIn['status'], string> = {
    offered: 'waiting',
    accepted: 'accepted',
    declined: 'declined',
};

export function worth(items: TradeInItem[], payout: 'cash' | 'credit') {
    return items.reduce((sum, item) => sum + item[payout] * item.quantity, 0);
}

/** What a rate depends on. */
export type Facts = Pick<TradeInItem, 'product_type' | 'condition' | 'price'> & { stock: number };

const same = (rule: string, text: string) => rule === '' || rule.toLowerCase() === text.trim().toLowerCase();

const detail = (rate: Rate) =>
    [rate.product_type, rate.condition, rate.minimum_price, rate.minimum_stock].filter(Boolean).length;

/** What the store usually pays for one. The rate that says most about the item counts. */
export function suggest(rates: Rates, item: Facts) {
    const [best = rates] = rates.types
        .filter(
            (rate) =>
                same(rate.product_type, item.product_type) &&
                same(rate.condition, item.condition) &&
                item.price >= rate.minimum_price &&
                item.stock >= rate.minimum_stock,
        )
        .sort(
            (a, b) => detail(b) - detail(a) || b.minimum_price - a.minimum_price || b.minimum_stock - a.minimum_stock,
        );

    return {
        cash: Math.round((item.price * best.cash_ppm) / 1_000_000),
        credit: Math.round((item.price * best.credit_ppm) / 1_000_000),
    };
}

/** The usual words for how good a used thing is. Others are fine too. */
export const conditions = [
    'New',
    'Like New',
    'Very Good',
    'Good',
    'Acceptable',
    'Near Mint',
    'Lightly Played',
    'Moderately Played',
    'Heavily Played',
    'Damaged',
];
