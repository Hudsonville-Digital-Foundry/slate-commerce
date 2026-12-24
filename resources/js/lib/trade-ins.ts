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
}

export interface Rates {
    cash_ppm: number;
    credit_ppm: number;
    types: { id: number; product_type: string; cash_ppm: number; credit_ppm: number }[];
}

export const statuses: Record<TradeIn['status'], string> = {
    offered: 'waiting',
    accepted: 'accepted',
    declined: 'declined',
};

export function worth(items: TradeInItem[], payout: 'cash' | 'credit') {
    return items.reduce((sum, item) => sum + item[payout] * item.quantity, 0);
}

/** What the store usually pays for one. */
export function suggest(rates: Rates, productType: string, price: number) {
    const type = productType.trim().toLowerCase();
    const rate = rates.types.find((each) => each.product_type.toLowerCase() === type) ?? rates;

    return {
        cash: Math.round((price * rate.cash_ppm) / 1_000_000),
        credit: Math.round((price * rate.credit_ppm) / 1_000_000),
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
