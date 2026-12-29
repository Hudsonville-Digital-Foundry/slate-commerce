import { AxeBuilder } from '@axe-core/playwright';
import type { Page } from '@playwright/test';

import { fillCheckout, goToStripe } from './support/checkout';
import { env, minutes } from './support/env';
import { expect, test } from './support/fixtures';
import { cards, payWithCard, returnToOrder } from './support/stripe';

/**
 * Looks for what axe can find by itself: too little contrast, fields and buttons without
 * a name, and the like. It can't tell whether a page makes sense with a screen reader.
 */
async function problemsOn(page: Page): Promise<string[]> {
    const found: string[] = [];
    // Halfway through a change of color, the contrast is wrong for a moment...
    await page.addStyleTag({ content: '* { transition: none !important; animation: none !important }' });

    for (const colorScheme of ['light', 'dark'] as const) {
        await page.emulateMedia({ colorScheme });
        const { violations } = await new AxeBuilder({ page })
            .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'])
            .analyze();

        for (const { help, nodes } of violations) {
            const { pathname } = new URL(page.url());
            found.push(...nodes.map(({ target }) => `${pathname} (${colorScheme}): ${help}: ${target.join(' ')}`));
        }
    }

    return found;
}

test('everyone can use the admin', async ({ admin }) => {
    test.setTimeout(minutes(10));

    await admin.goto('/admin');
    const problems: string[] = [];
    const waiting = ['/admin'];
    // One page of each kind is enough, such as one product...
    const kind = (path: string) => path.replace(/\d+/g, '1');
    const seen = new Set(waiting.map(kind));

    for (let path = waiting.shift(); path; path = waiting.shift()) {
        await admin.goto(path);
        await expect(admin.getByRole('heading', { level: 1 })).toBeVisible();
        problems.push(...(await problemsOn(admin)));

        const links = await admin
            .locator('a[href^="/admin"]:not([download])')
            .evaluateAll((all) => all.map((link) => new URL((link as HTMLAnchorElement).href).pathname));

        for (const link of links) {
            if (!seen.has(kind(link))) {
                seen.add(kind(link));
                waiting.push(link);
            }
        }
    }

    expect(seen.size, 'the menu should lead to the pages of the admin').toBeGreaterThan(10);
    expect(problems).toEqual([]);
});

test('everyone can use the admin on a phone', async ({ admin }) => {
    await admin.setViewportSize({ width: 390, height: 760 });
    const problems: string[] = [];

    for (const path of ['', '/orders', '/products', '/products/create', '/sync/products', '/discounts', '/staff']) {
        await admin.goto(`/admin${path}`);
        await expect(admin.getByRole('heading', { level: 1 })).toBeVisible();
        problems.push(...(await problemsOn(admin)));
    }

    await admin.getByRole('button', { name: 'Menu' }).click();
    await expect(admin.getByRole('dialog', { name: 'Menu' })).toBeVisible();
    problems.push(...(await problemsOn(admin)));

    expect(problems).toEqual([]);
});

test('everyone can sign in', async ({ page }) => {
    await page.goto('/login');
    await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible();
    expect(await problemsOn(page)).toEqual([]);
});

test('everyone can check out', async ({ page, slate, run, email, addProduct }) => {
    test.skip(!run.stripe, 'Switch on Stripe in the admin, under Modules, to run this test');

    const product = await addProduct({ name: 'For everyone' });
    const cart = await slate.cartWith(product.variants[0]!, 1);

    await fillCheckout(page, run, cart, email);
    expect(await problemsOn(page)).toEqual([]);

    await goToStripe(page, run, cart, email);
    await payWithCard(page, cards.works);
    await returnToOrder(page);
    expect(await problemsOn(page)).toEqual([]);
});

test('everyone can use the shop', async ({ page }) => {
    test.skip(!env.shopURL, 'Set SLATE_E2E_SHOP_URL to test a shop that was built from templates/astro.');

    await page.goto(env.shopURL);
    expect(await problemsOn(page)).toEqual([]);

    await page.locator('a.card').first().click();
    await expect(page.getByRole('button', { name: 'Add to cart' })).toBeVisible();
    expect(await problemsOn(page)).toEqual([]);

    await page.getByRole('button', { name: 'Add to cart' }).click();
    await page.getByRole('link', { name: 'Go to your cart' }).click();
    await expect(page.getByRole('link', { name: 'Check out' })).toBeVisible();
    expect(await problemsOn(page)).toEqual([]);
});
