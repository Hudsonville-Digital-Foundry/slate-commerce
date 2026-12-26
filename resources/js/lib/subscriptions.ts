import type { Address, Property, SubscriptionPlan } from '@/types';

export interface SubscriptionLine {
    id: number;
    product_id: number;
    title: string;
    variant_title: string;
    quantity: number;
    price: number;
    properties: Property[];
}

/** A subscription as staff see it. */
export interface Subscription {
    id: number;
    store_id: number;
    email: string;
    status: 'active' | 'paused' | 'canceled';
    /** Such as "every 2 weeks". */
    every: string;
    currency: string;
    /** What each order costs before delivery, and before tax unless it's included. */
    subtotal: number;
    taxes_included: boolean;
    lines: SubscriptionLine[];
    address: Address;
    card_label: string;
    next_at: string;
    /** When Slate tries again to place an order that is late. */
    try_at: string | null;
    /** What kind of problem keeps the next order from being placed, or empty. */
    trouble: '' | 'card' | 'goods' | 'other';
    problem: string;
    canceled_at: string | null;
    created_at: string;
    customer?: { id: number; first_name: string; last_name: string } | null;
    events?: { id: number; body: string; created_at: string; user?: { name: string } | null }[];
}

/** Says how often a plan repeats and what it saves. */
export function describePlan({ unit, count, percent_off: off, active }: SubscriptionPlan): string {
    return [
        count === 1 ? `Every ${unit}` : `Every ${count} ${unit}s`,
        off > 0 && `${off / 100}% off`,
        !active && 'closed to new subscribers',
    ]
        .filter(Boolean)
        .join(', ');
}

export function nameOf({ customer, email }: Subscription): string {
    return [customer?.first_name, customer?.last_name].filter(Boolean).join(' ') || email;
}
