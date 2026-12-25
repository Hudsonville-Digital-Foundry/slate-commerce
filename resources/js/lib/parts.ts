import type { Variant } from '@/types';

export interface Supplier {
    id: number;
    name: string;
    contact: string;
}

export interface Part {
    id: number;
    variant_id: number;
    supplier_id: number | null;
    supplier_sku: string;
    cost: number;
    reorder_level: number | null;
    reorder_quantity: number;
    variant: Variant;
    supplier?: Supplier | null;
}

export interface PartOrder {
    id: number;
    number: string;
    status: 'ordered' | 'received' | 'canceled';
    note: string;
    created_at: string;
    items: {
        id: number;
        variant_id: number;
        quantity: number;
        received_quantity: number;
        cost: number;
        variant?: Variant;
    }[];
    supplier?: Supplier | null;
    location?: { name: string };
    user?: { name: string } | null;
}

/** A variant with the name of its product, without the title that a product without options gives it. */
export const nameOf = (variant?: Variant) =>
    [variant?.product?.title, variant?.option_values.join(' / ')].filter(Boolean).join(', ');

export const costOf = (items: { quantity: number; cost: number }[]) =>
    items.reduce((sum, item) => sum + item.quantity * item.cost, 0);

/** What the shared status label shows for an order. */
export const stateOf = ({ status }: PartOrder) => (status === 'received' ? 'arrived' : status);
