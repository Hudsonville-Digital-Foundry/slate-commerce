import type { Customer } from '@/types';

export interface RepairItem {
    id: number;
    kind: 'labor' | 'part';
    title: string;
    quantity: number;
    price: number;
    taxable: boolean;
    tax: number;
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
    due_at: string | null;
    currency: string;
    deposit: number;
    tax_total: number;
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

export const totalOf = (repair: Repair) => subtotal(repair.items) + repair.tax_total;

export const paidOf = (repair: Repair) => repair.payments.reduce((sum, payment) => sum + payment.amount, 0);

export const isOver = ({ status }: Repair) => status === 'picked_up' || status === 'canceled';
