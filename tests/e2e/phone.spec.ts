import { devices, type Page } from '@playwright/test';

import { env, files } from './support/env';
import { expect, test as base } from './support/fixtures';

// Every test runs in the same browser, and an iPhone would ask for another...
const { defaultBrowserType: _, ...phone } = devices['iPhone 13'];

const test = base.extend<{ admin: Page }>({
    admin: async ({ browser }, use) => {
        const context = await browser.newContext({ ...phone, baseURL: env.url, storageState: files.session });
        await use(await context.newPage());
        await context.close();
    },
});

const menu = (page: Page) => page.getByRole('dialog', { name: 'Menu' });

/** Moves a finger up the screen, like someone who wants to see what is below. */
async function swipeUp(page: Page): Promise<void> {
    const touch = await page.context().newCDPSession(page);
    const at = (y: number) => ({ touchPoints: [{ x: 180, y }] });

    await touch.send('Input.dispatchTouchEvent', { type: 'touchStart', ...at(500) });
    for (let y = 480; y >= 140; y -= 20) {
        await touch.send('Input.dispatchTouchEvent', { type: 'touchMove', ...at(y) });
        await page.waitForTimeout(16);
    }
    await touch.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
}

test('the menu fills a phone, and swiping scrolls the menu and not the page behind it', async ({ admin }) => {
    await admin.goto('/admin');
    await admin.getByRole('button', { name: 'Menu' }).click();
    await expect(menu(admin)).toBeVisible();

    const size = admin.viewportSize()!;
    expect(await menu(admin).boundingBox()).toEqual({ x: 0, y: 0, ...size });

    await swipeUp(admin);
    const list = menu(admin).locator('> div').first();
    await expect.poll(() => list.evaluate((element) => element.scrollTop)).toBeGreaterThan(100);
    expect(await admin.evaluate(() => window.scrollY)).toBe(0);

    await menu(admin).getByRole('link', { name: 'Discounts' }).click();
    await expect(admin).toHaveURL(/\/admin\/discounts$/);
    await expect(menu(admin)).toBeHidden();
});

test('the bar opens the pages that people use most', async ({ admin }) => {
    await admin.goto('/admin');
    const bar = admin.getByRole('navigation', { name: 'Shortcuts' });

    for (const [name, path] of [
        ['Orders', '/admin/orders'],
        ['Products', '/admin/products'],
        ['Home', '/admin'],
    ] as const) {
        await bar.getByRole('link', { name }).tap();
        await expect(admin).toHaveURL(new RegExp(`${path}$`));
        await expect(bar.getByRole('link', { name })).toHaveAttribute('aria-current', 'page');
    }
});

test('no list has to be pushed sideways on a phone', async ({ admin }) => {
    for (const path of ['', '/orders', '/products', '/customers', '/inventory', '/discounts', '/staff', '/monitor']) {
        await admin.goto(`/admin${path}`);
        await expect(admin.getByRole('heading', { level: 1 })).toBeVisible();

        const wide = await admin.evaluate(
            () =>
                [document.documentElement, ...document.querySelectorAll('[data-slot=table-container]')].filter(
                    (element) => element.scrollWidth > element.clientWidth + 1,
                ).length,
        );
        expect(wide, `/admin${path} should fit`).toBe(0);
    }
});

test('Save stays in reach at the end of a long form', async ({ admin }) => {
    await admin.goto('/admin/products/create');
    await admin.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
    await expect(admin.getByRole('button', { name: 'Save' })).toBeInViewport({ ratio: 1 });
});

test('the installed admin says so when there is no internet, and opens again once there is', async ({ admin }) => {
    await admin.goto('/admin/orders');
    await admin.evaluate(() => navigator.serviceWorker.ready.then(() => undefined));

    await admin.context().setOffline(true);
    await expect(admin.getByText("Slate can't save anything")).toBeVisible();
    await admin.goto('/admin/products');
    await expect(admin.getByRole('heading', { name: "You're not connected" })).toBeVisible();

    await admin.context().setOffline(false);
    await admin.getByRole('link', { name: 'Try again' }).click();
    await expect(admin.getByRole('heading', { name: 'Products', level: 1 })).toBeVisible();
});
