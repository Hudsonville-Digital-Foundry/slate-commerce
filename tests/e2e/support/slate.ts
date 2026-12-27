import { type APIRequestContext, type APIResponse, expect, type Page } from '@playwright/test';

import type { Run } from './run';

export interface Variant {
    id: number;
    sku: string;
    price: number;
    option_values: string[];
}

export interface Product {
    id: number;
    handle: string;
    title: string;
    status: string;
    variants: Variant[];
}

export interface Order {
    id: number;
    number: string;
    email: string;
    status: string;
    subtotal: number;
    discount_total: number;
    shipping_total: number;
    tax_total: number;
    total: number;
    refunded_total: number;
    payment_status: string;
    payments: { provider: string; status: string }[];
    fulfillment_status: string;
    attention: string;
}

export interface Cart {
    token: string;
    checkout_url: string;
    completed: boolean;
    subtotal: number;
    discount_total: number;
    total: number;
    lines: { variant_id: number; quantity: number }[];
    problems: { field: string; message: string }[];
}

interface List<T> {
    data: T[];
    meta: { last_page: number };
}

interface Level {
    location_id: number;
    on_hand: number;
    committed: number;
}

/** The store's two APIs. */
export class Slate {
    constructor(
        private readonly request: APIRequestContext,
        private readonly run: Run,
    ) {}

    async storefront<T>(method: string, path: string, data?: unknown): Promise<T> {
        return json<T>(await this.request.fetch(`/api/storefront${path}`, { method, data }));
    }

    async admin<T>(method: string, path: string, data?: unknown): Promise<T> {
        return json<T>(await this.adminResponse(method, path, data));
    }

    adminResponse(method: string, path: string, data?: unknown): Promise<APIResponse> {
        const headers = { Authorization: `Bearer ${this.run.apiKey}`, Accept: 'application/json' };

        return this.request.fetch(`/api/admin${path}`, { method, data, headers });
    }

    async addStock(variantId: number, delta: number): Promise<void> {
        await this.admin('POST', '/inventory/adjustments', {
            key: `${this.run.id}-${variantId}-${Date.now()}`,
            variant_id: variantId,
            location_id: this.run.locationId,
            delta,
            reason: 'e2e',
        });
    }

    /** Units on the shelf, and how many of them are promised to orders. */
    async stock(variantId: number): Promise<{ onHand: number; committed: number }> {
        const { data } = await this.admin<List<Level>>('GET', `/inventory?variant_id=${variantId}`);

        return {
            onHand: data.reduce((sum, level) => sum + level.on_hand, 0),
            committed: data.reduce((sum, level) => sum + level.committed, 0),
        };
    }

    /** The orders someone placed, oldest first. Each test shops with its own address. */
    async ordersOf(email: string): Promise<Order[]> {
        const list = (page: number) => this.admin<List<Order>>('GET', `/orders?source=online&page=${page}`);
        const first = await list(1);
        const last = first.meta.last_page;
        // The newest orders are on the last page, and may have just started a new one...
        const recent = last === 1 ? [first] : [await list(last - 1), await list(last)];

        return recent.flatMap((page) => page.data).filter((order) => order.email === email);
    }

    order(id: number): Promise<Order> {
        return this.admin('GET', `/orders/${id}`);
    }

    async cartWith(variant: Variant, quantity: number): Promise<Cart> {
        const cart = await this.storefront<Cart>('POST', '/carts');

        return this.storefront('POST', `/carts/${cart.token}/items`, { variant_id: variant.id, quantity });
    }

    cart(token: string): Promise<Cart> {
        return this.storefront('GET', `/carts/${token}`);
    }
}

async function json<T>(response: APIResponse): Promise<T> {
    const body = await response.text();
    expect(response.ok(), `${response.url()} answered ${response.status()}: ${body.slice(0, 500)}`).toBe(true);

    return (body === '' ? undefined : JSON.parse(body)) as T;
}

/** The data that Slate put in an admin page that was just loaded. */
export async function pageProps<T>(page: Page): Promise<T> {
    const text = await page.locator('script[data-page]').textContent();

    return (JSON.parse(text ?? '') as { props: T }).props;
}

const decimals = (currency: string) =>
    new Intl.NumberFormat('en-US', { style: 'currency', currency }).resolvedOptions().maximumFractionDigits ?? 2;

/** An amount the way pages show it, such as $12.50. */
export function formatMoney(amount: number, currency: string): string {
    return new Intl.NumberFormat('en-US', { style: 'currency', currency }).format(amount / 10 ** decimals(currency));
}

/** An amount the way people type it, such as 12.50. */
export function typeMoney(amount: number, currency: string): string {
    return (amount / 10 ** decimals(currency)).toFixed(decimals(currency));
}
