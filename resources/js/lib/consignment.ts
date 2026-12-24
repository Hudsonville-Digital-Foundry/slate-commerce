import type { Customer } from '@/types';

export interface ConsignmentItem {
    id: number;
    consignment_id: number;
    key: string;
    variant_id: number;
    title: string;
    condition: string;
    quantity: number;
    price: number;
    share_ppm: number;
    sold_quantity: number;
    returned_quantity: number;
    variant?: { product_id: number; sku: string; price: number; product?: { status: string } } | null;
}

export interface Consignment {
    id: number;
    store_id: number;
    number: string;
    customer_id: number;
    location_id: number;
    currency: string;
    waiting_days: number;
    ends_at: string;
    note: string;
    created_at: string;
    items: ConsignmentItem[];
    customer?: Customer;
    location?: { name: string } | null;
    user?: { name: string } | null;
}

export const left = (item: ConsignmentItem) => item.quantity - item.sold_quantity - item.returned_quantity;

/** What to show as the state of an agreement. */
export function stateOf({ items, ends_at: endsAt }: Consignment) {
    if (items.every((item) => left(item) <= 0)) {
        return 'finished';
    }

    return new Date(endsAt) < new Date() ? 'ended' : 'selling';
}

/** The last day of an agreement, which the server keeps as the end of a day in UTC. */
export const endDay = (endsAt: string) =>
    new Date(endsAt).toLocaleDateString(undefined, { dateStyle: 'medium', timeZone: 'UTC' });
