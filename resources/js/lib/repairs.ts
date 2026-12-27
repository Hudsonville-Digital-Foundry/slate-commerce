import type { Customer } from '@/types';

export interface RepairItem {
    id: number;
    kind: 'labor' | 'part';
    /** The part in stock that this uses, or null for one that isn't kept. */
    variant_id: number | null;
    title: string;
    quantity: number;
    price: number;
    taxable: boolean;
    tax: number;
}

/** How a part of a repair stands where the repair is done. */
export interface Supply {
    variant_id: number;
    sku: string;
    tracked: boolean;
    on_hand: number;
    held: number;
    /** How many of the held ones aren't on the shelf. */
    missing: number;
    on_order: number;
}

export interface RepairPayment {
    id: number;
    order_id: number | null;
    method: 'cash' | 'check' | 'credit' | 'register' | 'online';
    amount: number;
    note: string;
    paid_at: string;
}

export interface Repair {
    id: number;
    store_id: number;
    number: string;
    customer_id: number;
    location_id: number;
    technician_id: number | null;
    status: 'received' | 'estimated' | 'working' | 'waiting_for_parts' | 'ready' | 'picked_up' | 'canceled';
    device: string;
    serial: string;
    belongings: string;
    problem: string;
    note: string;
    /** What was wrong and what helped, for staff. */
    findings: string;
    /** Where the customer gets texts about it, or empty. */
    text_phone: string;
    due_at: string | null;
    currency: string;
    deposit: number;
    tax_total: number;
    /** The tax is a part of the prices, instead of added to them. */
    taxes_included: boolean;
    tax_pending: boolean;
    approved_total: number | null;
    approved_at: string | null;
    created_at: string;
    items: RepairItem[];
    payments: RepairPayment[];
    events?: { id: number; body: string; created_at: string; user?: { name: string } | null }[];
    customer?: Customer;
    technician?: { name: string } | null;
    user?: { name: string } | null;
}

export const subtotal = (items: Pick<RepairItem, 'price' | 'quantity'>[]) =>
    items.reduce((sum, item) => sum + item.price * item.quantity, 0);

export const totalOf = (repair: Repair) => subtotal(repair.items) + (repair.taxes_included ? 0 : repair.tax_total);

export const paidOf = (repair: Repair) => repair.payments.reduce((sum, payment) => sum + payment.amount, 0);

export const isOver = ({ status }: Repair) => status === 'picked_up' || status === 'canceled';
