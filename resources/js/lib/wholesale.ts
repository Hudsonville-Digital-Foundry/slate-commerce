import type { Address } from '@/types';

export interface PriceList {
    id: number;
    name: string;
    /** The list that this one changes, or null when it changes the usual prices. */
    based_on_id: number | null;
    based_on?: PriceList | null;
    /** In hundredths of a percent. */
    percent_off: number;
    minimum_order: number;
    allows_discounts: boolean;
}

export interface Company {
    id: number;
    name: string;
    price_list_id: number | null;
    price_list?: PriceList | null;
    tax_exempt: boolean;
    tax_certificate: string;
    /** How long they have to pay, or 0 when they pay at the checkout. */
    payment_days: number;
    note: string;
}

export interface Tier {
    quantity: number;
    price: number;
}

export interface ListedVariant {
    variant_id: number;
    title: string;
    sku: string;
    minimum_quantity: number;
    case_quantity: number;
    /** What the list sets itself. */
    prices: Tier[];
    /** The prices in the end. */
    tiers: Tier[];
    /** What everyone else pays. */
    usual_price: number;
    /** The price when the list doesn't set one. */
    otherwise_price: number;
}

export interface ListedProduct {
    id: number;
    title: string;
    variants: ListedVariant[];
}

/** Says what a price list does, such as "20% off Wholesale". */
export function describeList({ percent_off: off, based_on: base }: PriceList) {
    const from = base ? base.name : 'the usual prices';

    return off > 0
        ? `${off / 100}% off ${from}`
        : base
          ? `The same as ${from}, except for its own prices`
          : 'Usual prices, except for its own';
}

/** Says how a variant is ordered, or nothing when any quantity will do. */
export function describeQuantities({
    minimum_quantity: minimum,
    case_quantity: inCase,
}: Pick<ListedVariant, 'minimum_quantity' | 'case_quantity'>) {
    return [inCase > 1 && `Cases of ${inCase}`, minimum > inCase && `At least ${minimum}`].filter(Boolean).join(', ');
}

/** A business that asks for an account. */
export interface Application {
    id: number;
    store_id: number;
    status: 'pending' | 'approved' | 'declined';
    name: string;
    email: string;
    address: Address;
    website: string;
    tax_certificate: string;
    message: string;
    reply: string;
    company_id: number | null;
    company?: Company | null;
    user?: { name: string } | null;
    decided_at: string | null;
    created_at: string;
}

export interface WholesaleSettings {
    takes_applications: boolean;
    introduction: string;
    notify_email: string;
    price_list_id: number | null;
}

/** The choices for what an account pays. */
export function listOptions(lists: PriceList[]): [string, string][] {
    return [['', 'Usual prices'], ...lists.map(({ id, name }): [string, string] => [String(id), name])];
}
