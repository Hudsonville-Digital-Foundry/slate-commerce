import { randomUUID } from 'node:crypto';

import { type Page, test as base } from '@playwright/test';

import { files } from './env';
import { readRun, type Run } from './run';
import { type Product, Slate } from './slate';

interface NewProduct {
    name: string;
    price?: number;
    stock?: number;
    status?: string;
}

interface Fixtures {
    run: Run;
    slate: Slate;
    /** A page where the owner is signed in. The usual `page` belongs to a shopper. */
    admin: Page;
    /** An address that only this test shops with. */
    email: string;
    /** Adds a product, and removes it after the test. */
    addProduct: (product: NewProduct) => Promise<Product>;
}

export const test = base.extend<Fixtures>({
    // eslint-disable-next-line no-empty-pattern
    run: async ({}, use) => {
        await use(readRun());
    },

    slate: async ({ request, run }, use) => {
        await use(new Slate(request, run));
    },

    admin: async ({ browser }, use) => {
        const context = await browser.newContext({ storageState: files.session });
        await use(await context.newPage());
        await context.close();
    },

    email: async ({ run }, use) => {
        // Resend accepts mail for this address and drops it, so nothing bounces...
        const label = `${run.id}-${randomUUID().slice(0, 8)}`.toLowerCase();
        await use(`delivered+${label}@resend.dev`);
    },

    addProduct: async ({ slate, run, email }, use) => {
        const added: Product[] = [];

        await use(async ({ name, price = 2500, stock = 10, status = 'active' }) => {
            const product = await slate.admin<Product>('POST', '/products', {
                title: `${run.id} ${name}`,
                status,
                variants: [
                    { sku: `${run.id}-${name}`, price, track_inventory: true, requires_shipping: true, taxable: true },
                ],
            });
            added.push(product);

            if (stock > 0) {
                await slate.addStock(product.variants[0]!.id, stock);
            }

            return product;
        });

        if (added.length === 0) {
            return;
        }

        // A product can't be deleted while an order waits for it, so send what was paid...
        for (const order of await slate.ordersOf(email)) {
            if (order.payment_status !== 'pending' && order.payment_status !== 'canceled') {
                await slate.adminResponse('POST', `/orders/${order.id}/fulfillments`, {});
            }
        }

        for (const product of added) {
            const deleted = await slate.adminResponse('DELETE', `/products/${product.id}`);

            if (!deleted.ok()) {
                // ...and hide what a failed test left behind an unpaid order.
                await slate.admin('PUT', `/products/${product.id}`, { ...product, status: 'archived' });
            }
        }
    },
});

export { expect } from '@playwright/test';
