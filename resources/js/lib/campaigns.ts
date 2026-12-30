import type { Results } from '@/lib/marketing';

export type BlockKind =
    | 'heading'
    | 'text'
    | 'image'
    | 'button'
    | 'product'
    | 'discount'
    | 'columns'
    | 'divider'
    | 'space';

/** A part of an email. Which fields it uses depends on its kind; models/marketing.go says more. */
export interface Block {
    kind: BlockKind;
    text: string;
    url: string;
    image_url: string;
    product_id: number;
    id?: string;
    html?: string;
    align?: '' | 'center' | 'right';
    size?: '' | 'small' | 'medium' | 'large' | 'bleed';
    outline?: boolean;
    tone?: '' | 'soft' | 'button' | 'header' | 'own';
    color?: string;
    product_ids?: number[];
    source?: '' | 'newest' | 'popular';
    count?: number;
    per_row?: number;
    button?: string;
    code?: string;
    columns?: Block[][];
    wide?: '' | 'left' | 'right';
}

export interface Condition {
    field: string;
    operator: string;
    value: string;
}

export interface Segment {
    id: number;
    name: string;
    conditions: Condition[];
}

export interface Campaign {
    id: number;
    store_id: number;
    name: string;
    subject: string;
    preview_text: string;
    blocks: Block[];
    marketing_segment_id: number | null;
    status: 'draft' | 'scheduled' | 'sending' | 'sent' | 'canceled';
    problem: string;
    scheduled_at: string | null;
    started_at: string | null;
    finished_at: string | null;
    recipients: number;
    updated_at: string;
    segment?: Segment;
}

export interface ProductChoice {
    id: number;
    title: string;
    thumbnail_url: string;
}

export const blockNames: Record<BlockKind, string> = {
    heading: 'Heading',
    text: 'Text',
    image: 'Image',
    button: 'Button',
    product: 'Products',
    discount: 'Discount code',
    columns: 'Two columns',
    divider: 'Line',
    space: 'Space',
};

const amount: [string, string][] = [
    ['at_least', 'at least'],
    ['at_most', 'at most'],
];
const period: [string, string][] = [
    ['within', 'in the last'],
    ['before', 'more than'],
];
const either: [string, string][] = [
    ['is', 'is'],
    ['is_not', 'is not'],
];

/** What a segment can look at, and the ways to compare it. */
export const fields: Record<
    string,
    {
        label: string;
        kind: 'number' | 'money' | 'days' | 'product' | 'country' | 'text';
        operators: [string, string][];
    }
> = {
    orders: { label: 'Orders', kind: 'number', operators: amount },
    spent: { label: 'Total spent', kind: 'money', operators: amount },
    last_order: { label: 'Last ordered', kind: 'days', operators: period },
    customer_since: { label: 'Became a customer', kind: 'days', operators: period },
    product: {
        label: 'Bought',
        kind: 'product',
        operators: [
            ['is', 'has bought'],
            ['is_not', 'has not bought'],
        ],
    },
    country: { label: 'Country', kind: 'country', operators: either },
    tag: {
        label: 'Tag',
        kind: 'text',
        operators: [
            ['is', 'has'],
            ['is_not', 'does not have'],
        ],
    },
};

/** Says what a condition means, such as "Orders: at least 2". */
export function describe(condition: Condition, products: Record<string, string>, money: (amount: number) => string) {
    const field = fields[condition.field];

    if (!field) {
        return condition.field;
    }

    const operator = field.operators.find(([value]) => value === condition.operator)?.[1] ?? condition.operator;
    const value = {
        number: condition.value,
        money: money(Number(condition.value)),
        days: `${condition.value} days${condition.operator === 'before' ? ' ago' : ''}`,
        product: products[condition.value] || 'a deleted product',
        country: condition.value,
        text: condition.value,
    }[field.kind];

    return `${field.label}: ${operator} ${value}`;
}

export const noResults: Results = { step_id: null, sent: 0, clicked: 0, unsubscribed: 0, orders: 0, sales: 0 };
