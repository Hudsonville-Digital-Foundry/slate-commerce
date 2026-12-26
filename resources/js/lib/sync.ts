import type { Rule as CollectionRule } from '@/lib/collections';
import { formatMoney } from '@/lib/money';

export type State = 'setup' | 'failing' | 'paused' | 'reading' | 'held' | 'watching' | 'live';

export interface SyncConnection {
    id: number;
    connector: string;
    name: string;
    store_id: number;
    enabled: boolean;
    sends: boolean;
    /** Only the products that staff chose are sent. */
    sends_chosen: boolean;
    creates: boolean;
    held: boolean;
    first_read_at: string | null;
    last_read_at: string | null;
    failures: number;
    last_error: string;
    copies_orders: boolean;
    orders_behind: boolean;
    orders_error: string;
}

export interface ConnectionRow extends SyncConnection {
    system: string;
    traits: { reads: string[] | null; writes: string[] | null; creates: boolean; orders: boolean; lists: boolean };
    state: State;
    waiting: {
        products: number;
        additions: number;
        levels: number;
        pending: number;
        chosen_additions: number;
        /** How many products staff want there in all. */
        chosen: number;
    };
    running: SyncJob | null;
    products: number;
    refused: number;
    unmapped: number;
    orders: number;
}

/** Where a product is with one system. */
export type Standing =
    | 'there'
    | 'offline'
    | 'deleted'
    | 'waiting'
    | 'no_sku'
    | 'alike'
    | 'unwanted'
    | 'absent'
    | 'refused';

export const standings: Record<Standing, string> = {
    there: "It's there",
    offline: 'Taken offline',
    deleted: 'Deleted there',
    waiting: 'To be added',
    no_sku: 'Needs a SKU',
    alike: 'Maybe there already',
    unwanted: 'Kept out',
    absent: 'Not there',
    refused: 'Refused',
};

/** What staff say about a product and a system. */
export type Choice = 'on' | 'off' | 'rules';

/** What a system is given by itself. */
export interface Adding {
    mode: 'nothing' | 'new' | 'all';
    rules: CollectionRule[];
    any_rule: boolean;
    live: boolean;
    channels: string[];
}

export interface Kinds {
    types: string[];
    vendors: string[];
    tags: string[];
}

export interface SyncJob {
    id: number;
    connection_id: number;
    kind: 'full' | 'changes' | 'send';
    status: 'running' | 'succeeded' | 'failed';
    checked: number;
    received: number;
    sent: number;
    orders: number;
    failed: number;
    error: string;
    started_at: string;
    finished_at: string | null;
}

export interface SyncChange {
    id: number;
    connection_id: number;
    product_id: number;
    variant_id: number | null;
    place_id: number | null;
    kind: 'received' | 'sent' | 'conflict' | 'refused';
    field: string;
    before: string;
    after: string;
    message: string;
    created_at: string;
    product?: SyncProduct | null;
}

export interface SyncRecord {
    id: number;
    connection_id: number;
    variant_id: number | null;
    external_id: string | null;
    tracked: boolean;
    seen: Record<string, string>;
    waiting: string[];
    missing: boolean;
    note: string;
    error: string;
    retry_at: string | null;
}

export interface SyncProduct {
    id: number;
    fields: Record<string, string>;
    options: string[];
    paused: boolean;
    updated_at: string;
    variants?: SyncVariant[];
    records?: SyncRecord[];
}

export interface SyncVariant {
    id: number;
    fields: Record<string, string>;
    option_values: string[];
}

/** One of two products that may be the same. */
export interface Side {
    product_id: number;
    variant_id: number;
    title: string;
    fields: Record<string, string>;
    connections: string;
    stock: number | null;
}

export interface Suggestion {
    one: Side;
    other: Side;
}

/** A SKU or barcode that several products have. */
export interface SharedCode {
    field: string;
    code: string;
    items: (Side & { candidates: Side[]; likely: number })[];
}

/** The differences that started within one hour. */
export interface ComparedHour {
    started_at: string;
    prompt: number;
    late: number;
    open: number;
    lasting: number;
    longest: number;
}

export interface Difference {
    id: number;
    product_id: number;
    title: string;
    connection_id: number;
    place: string;
    field: string;
    wanted: string;
    found: string;
    started_at: string;
    ended_at: string | null;
}

export type Mode = 'off' | 'one_way' | 'two_ways';

/** How a field travels between Slate and one connection. In is into Slate. */
export type Direction = 'both' | 'in' | 'out' | 'none';

export interface Rule {
    field: string;
    mode: Mode;
    connection_id: number | null;
    /** By the ID of the connection. Marketplaces aren't in it. */
    directions: Record<string, Direction>;
}

export interface Advice {
    field: string;
    warning: boolean;
    message: string;
}

export interface Place {
    id: number;
    name: string;
}

export const fieldLabels: Record<string, string> = {
    title: 'Title',
    description: 'Description',
    vendor: 'Vendor',
    product_type: 'Product type',
    tags: 'Tags',
    images: 'Images',
    videos: 'Videos',
    status: 'Status',
    sku: 'SKU',
    barcode: 'Barcode',
    price: 'Price',
    compare_at_price: 'Compare-at price',
    cost: 'Cost',
    stock: 'Stock',
};

export const productFields = ['title', 'description', 'vendor', 'product_type', 'tags', 'images', 'videos', 'status'];
export const variantFields = ['sku', 'barcode', 'price', 'compare_at_price', 'cost'];

const amounts = ['price', 'compare_at_price', 'cost'];

/** Writes the value of a field the way a person would. */
export function show(field: string, value: string | undefined, currency: string): string {
    if (value === undefined) {
        return 'Unknown';
    }

    if (value === '') {
        return 'None';
    }

    if (amounts.includes(field)) {
        return formatMoney(Number(value), currency);
    }

    const list = value.split('\n');

    switch (field) {
        case 'images':
            return list.length === 1 ? '1 image' : `${list.length} images`;
        case 'videos':
            return count(list.length, 'video');
        case 'tags':
            return list.join(', ');
        case 'status':
            return value.charAt(0).toUpperCase() + value.slice(1);
        case 'description':
            return new DOMParser().parseFromString(value, 'text/html').body.textContent ?? '';
        default:
            return value;
    }
}

export function count(amount: number, one: string, many = `${one}s`): string {
    return `${amount.toLocaleString()} ${amount === 1 ? one : many}`;
}

/** Says how long something took. */
export function duration(seconds: number): string {
    if (seconds < 60) {
        return 'under a minute';
    }

    const minutes = Math.round(seconds / 60);

    if (minutes < 60) {
        return count(minutes, 'minute');
    }

    const hours = Math.round(minutes / 60);

    return hours < 48 ? count(hours, 'hour') : count(Math.round(hours / 24), 'day');
}

/** Says how long ago something was, for a page that is reloaded all the time. */
export function ago(value: string | null): string {
    if (!value) {
        return 'never';
    }

    const seconds = Math.max(0, (Date.now() - new Date(value).getTime()) / 1000);

    if (seconds < 60) {
        return 'just now';
    }

    const minutes = Math.floor(seconds / 60);
    const hours = Math.floor(minutes / 60);

    if (minutes < 60) {
        return `${count(minutes, 'minute')} ago`;
    }

    return hours < 48 ? `${count(hours, 'hour')} ago` : `${count(Math.floor(hours / 24), 'day')} ago`;
}

export const jobKinds: Record<SyncJob['kind'], string> = {
    full: 'Read everything',
    changes: 'Read changes',
    send: 'Sent changes',
};

export interface Specific {
    id: string;
    name: string;
    required: boolean;
    options: { id: string; name: string }[] | null;
    /** Other values than the options are fine too. */
    free: boolean;
    several: boolean;
    default: string;
}

export interface Requirements {
    title_length: number;
    conditions: { id: string; name: string; details: Specific[] | null }[];
    specifics: Specific[] | null;
    terms: Specific[] | null;
}

export interface ListingDetails {
    title: string;
    category_id: string;
    category_name: string;
    condition: string;
    condition_details: Record<string, string>;
    condition_note: string;
    specifics: Record<string, string>;
    terms: Record<string, string>;
}

export interface Listing {
    id: number;
    connection_id: number;
    product_id: number;
    variant_id: number | null;
    details: ListingDetails;
    status: 'waiting' | 'live' | 'refused' | 'ending' | 'ended';
    external_id: string;
    url: string;
    error: string;
}

export const listingStates: Record<Listing['status'], string> = {
    waiting: 'Being sent',
    live: 'For sale',
    refused: 'Needs a person',
    ending: 'Being ended',
    ended: 'Not for sale',
};
