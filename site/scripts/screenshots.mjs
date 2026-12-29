// Retakes the product screenshots on the home page from a running demo store.
//
//   1. Start Slate on an empty database with the demo data and the Astro starter as its site:
//      see docs/trying-slate.md.
//   2. cd site && npm run screenshots [name ...]
//
// The first run places a few orders, so use a store that you can throw away. SLATE_URL picks another
// address (default http://localhost:8000). It needs a Chromium that matches playwright-core: run
// `npx playwright-core install chromium` once, or set CHROMIUM_PATH.
import { mkdir } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';
import sharp from 'sharp';

const base = (process.env.SLATE_URL || 'http://localhost:8000').replace(/\/$/, '');
const out = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../src/assets/shots');
const only = process.argv.slice(2);

const desktop = { viewport: { width: 1280, height: 800 }, deviceScaleFactor: 2 };
const phone = { viewport: { width: 390, height: 780 }, deviceScaleFactor: 3, isMobile: true, hasTouch: true };

const orders = [
    { first: 'Robin', last: 'Vale', items: { MUG: 2, 'TEE-M': 1 }, code: 'WELCOME10' },
    { first: 'Sam', last: 'Okafor', items: { NOTE: 3 } },
    { first: 'Priya', last: 'Nair', items: { 'POSTER-18': 1, NOTE: 1 } },
    { first: 'Jordan', last: 'Meyer', items: { 'TEE-L': 2, TOTE: 1 }, code: 'WELCOME10' },
    { first: 'Alex', last: 'Visser', items: { MUG: 4 } },
];

const shots = [
    { name: 'shop', path: '/' },
    { name: 'dashboard', path: '/admin' },
    { name: 'product', path: '/admin/products', open: 'Everyday tee' },
    { name: 'inventory', path: '/admin/inventory' },
    { name: 'order', path: '/admin/orders', open: '1001' },
    { name: 'checkout', checkout: true },
    { name: 'modules', path: '/admin/modules', scrollTo: 'Square' },
    { name: 'phone-shop', path: '/products/stoneware-mug/', device: phone },
    { name: 'phone-checkout', checkout: true, device: phone },
];

async function api(method, route, body) {
    const response = await fetch(`${base}/api/storefront${route}`, {
        method,
        headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
        body: body && JSON.stringify(body),
    });
    if (!response.ok) throw new Error(`${method} ${route} answered ${response.status}`);
    return response.json();
}

const { data: products } = await api('GET', '/products?per_page=100');
const variants = new Map(products.flatMap((p) => p.variants.map((v) => [v.sku, v.id])));

async function fillCheckout(page, order) {
    const cart = await api('POST', '/carts', {});
    for (const [sku, quantity] of Object.entries(order.items)) {
        await api('POST', `/carts/${cart.token}/items`, { variant_id: variants.get(sku), quantity });
    }
    if (order.code) await api('PUT', `/carts/${cart.token}/discount`, { code: order.code });

    await page.goto(`${base}/checkout/${cart.token}`, { waitUntil: 'networkidle' });
    const fields = {
        Email: `${order.first.toLowerCase()}@example.com`,
        'First name': order.first,
        'Last name': order.last,
        Address: '1 Main St',
        City: 'Hudsonville',
        'State or province code (optional)': 'MI',
        'Postal code (optional)': '49426',
        'Country code': 'US',
    };
    for (const [label, value] of Object.entries(fields)) await page.getByLabel(label, { exact: true }).fill(value);
    await page.getByText('Standard').waitFor();
    await page.waitForLoadState('networkidle');
}

const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH || undefined });
await mkdir(out, { recursive: true });

const staff = await browser.newContext(desktop);
const admin = await staff.newPage();
await admin.goto(`${base}/login`);
await admin.getByLabel('Email').fill('owner@example.com');
await admin.getByLabel('Password').fill('password');
await Promise.all([admin.waitForURL('**/admin'), admin.keyboard.press('Enter')]);
await admin.waitForLoadState('networkidle');

const welcome = admin.getByRole('button', { name: 'Dismiss' });
if (await welcome.isVisible()) {
    await Promise.all([admin.waitForResponse('**/admin/tour'), welcome.click()]);
}

if (await admin.getByText('No orders yet').isVisible()) {
    for (const order of orders) {
        const context = await browser.newContext(desktop);
        const page = await context.newPage();
        await fillCheckout(page, order);
        await page.getByRole('button', { name: 'Continue to payment' }).click();
        await page.getByRole('button', { name: /^Pay / }).click();
        await page.getByText('Thank you for your order').waitFor();
        await context.close();
    }
    await admin.goto(`${base}/admin/orders`);
    await admin.getByRole('link', { name: '1001' }).click();
    await admin.getByRole('button', { name: 'Send items' }).click();
    await admin.getByLabel('Carrier').fill('UPS');
    await admin.getByLabel('Tracking number').fill('1Z999');
    await admin.getByRole('button', { name: 'Mark as sent and email the customer' }).click();
    await admin.getByText('History').waitFor();
}

const storageState = await staff.storageState();

for (const shot of shots.filter((s) => !only.length || only.includes(s.name))) {
    const context = await browser.newContext({ ...(shot.device ?? desktop), storageState });
    const page = await context.newPage();
    if (shot.checkout) {
        await fillCheckout(page, orders[0]);
    } else {
        await page.goto(base + shot.path, { waitUntil: 'networkidle' });
    }
    if (shot.open) {
        await page.getByRole('link', { name: shot.open }).first().click();
        await page.getByRole('heading', { level: 1, name: shot.open }).waitFor();
        await page.waitForLoadState('networkidle');
    }
    if (shot.scrollTo) {
        await page.getByRole('heading', { name: shot.scrollTo, exact: true }).evaluate((heading) => {
            window.scrollBy(0, heading.getBoundingClientRect().top - 48);
        });
    } else {
        await page.evaluate(() => {
            document.activeElement?.blur();
            window.scrollTo(0, 0);
        });
    }
    await page.waitForTimeout(300);
    await sharp(await page.screenshot())
        .resize({ width: shot.device ? 640 : 1600 })
        .webp({ quality: 84 })
        .toFile(path.join(out, `${shot.name}.webp`));
    console.log(`${shot.name}: ${page.url().replace(base, '')}`);
    await context.close();
}

await browser.close();
