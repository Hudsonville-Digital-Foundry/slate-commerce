import { mkdirSync, writeFileSync } from 'node:fs';
import path from 'node:path';

import { expect, type Locator, type Page, test } from '@playwright/test';

import { env, files } from './support/env';
import { country, prefix, rates, type Run } from './support/run';
import { pageProps, typeMoney } from './support/slate';

test.describe.configure({ mode: 'serial' });

test('sign in and prepare the store', async ({ page }) => {
    const id = `${prefix}${Date.now().toString(36).toUpperCase()}`;

    await page.goto('/admin');
    await page.getByLabel('Email').fill(env.email);
    await page.getByLabel('Password').fill(env.password);
    await page.getByRole('button', { name: 'Sign in' }).click();
    await expect(page, 'Slate should accept SLATE_E2E_EMAIL and SLATE_E2E_PASSWORD').toHaveURL(/\/admin$/);

    // After an update, this covers the page until someone closes it.
    const news = page.getByRole('dialog', { name: 'What’s new in Slate' });
    if (await news.isVisible()) {
        const seen = page.waitForResponse((response) => response.request().method() === 'PUT');
        await news.getByRole('button', { name: 'Got it' }).click();
        await seen;
    }

    mkdirSync(path.dirname(files.session), { recursive: true });
    await page.context().storageState({ path: files.session });

    if (env.allModules) {
        await switchOnModules(page);
    }

    if (env.stripe.secretKey) {
        await connectStripe(page);
    }

    const found = await look(page);
    await addRates(page, id, found.currency);
    await addDiscount(page, id);

    const run: Run = { id, ...found, apiKey: await addKey(page, id) };
    writeFileSync(files.run, JSON.stringify(run), { mode: 0o600 });
});

async function switchOnModules(page: Page): Promise<void> {
    await page.goto('/admin/modules');
    const { industries } = await pageProps<{ industries: { id: string }[] }>(page);

    for (const { id } of industries) {
        await page.goto(`/admin/modules?industry=${id}`);
        const all = page.getByRole('button', { name: 'Switch all of these on' });

        if (await all.isVisible()) {
            await all.click();
            await expect(all).toBeHidden();
        }
    }
}

async function connectStripe(page: Page): Promise<void> {
    await page.goto('/admin/modules');

    const stripe = page.locator('[data-slot=card]').filter({
        has: page.getByRole('heading', { name: 'Stripe', exact: true }),
    });
    await stripe.getByRole('button', { name: /^(Set up|Settings of) Stripe$/ }).click();
    await stripe.getByLabel('Secret key').fill(env.stripe.secretKey);
    await stripe.getByLabel('Webhook signing secret').fill(env.stripe.webhookSecret);
    const saved = page.waitForResponse((response) => response.request().method() === 'PUT');
    await stripe.getByRole('button', { name: /^(Switch on|Save)$/ }).click();
    await saved;
    await expect(stripe.getByText('On', { exact: true }), 'Stripe should accept the key').toBeVisible();
}

async function look(page: Page): Promise<Omit<Run, 'id' | 'apiKey'>> {
    await page.goto('/admin/modules');
    const { modules } = await pageProps<{ modules: { id: string; enabled: boolean; stored: string[] }[] }>(page);
    const stripe = modules.find((module) => module.id === 'stripe');

    await page.goto('/admin/settings/locations');
    const settings = await pageProps<{
        store: { currency: string };
        locations: { id: number; name: string; sells_online: boolean }[];
    }>(page);
    const location = settings.locations.find((each) => each.sells_online);
    expect(location, 'the store needs a location that sells online').toBeDefined();

    return {
        currency: settings.store.currency,
        locationId: location!.id,
        locationName: location!.name,
        stripe: stripe?.enabled === true,
        webhook: stripe?.stored.includes('webhook_secret') === true,
    };
}

async function addRates(page: Page, id: string, currency: string): Promise<void> {
    await page.goto('/admin/settings');

    const delivery = await open(page, card(page, 'Delivery rates').getByRole('button', { name: 'Add' }));
    await delivery.getByLabel('Name').fill(id);
    await delivery.getByLabel('Price').fill(typeMoney(rates.shipping, currency));
    await delivery.getByLabel('Countries').fill(country);
    await delivery.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByRole('status')).toContainText('Shipping rate saved.');

    await page.goto('/admin/settings/taxes');

    const tax = await open(page, card(page, 'Tax rates').getByRole('button', { name: 'Add' }));
    await tax.getByLabel('Name').fill(id);
    await tax.getByLabel('Percent').fill(String(rates.taxPercent));
    await tax.getByLabel('Country').fill(country);
    await tax.getByLabel('State or province').fill(id);
    await tax.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByRole('status')).toContainText('Tax rate saved.');
}

async function addDiscount(page: Page, id: string): Promise<void> {
    await page.goto('/admin/discounts');

    const dialog = await open(page, page.getByRole('button', { name: 'Add discount' }));
    await dialog.getByLabel('Code').fill(id);
    await dialog.getByLabel('Percent').fill(String(rates.discountPercent));
    await dialog.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByRole('cell', { name: id, exact: true })).toBeVisible();
}

async function addKey(page: Page, id: string): Promise<string> {
    await page.goto('/admin/integrations');

    const dialog = await open(page, page.getByRole('button', { name: 'Add API key' }));
    await dialog.getByLabel('Name').fill(id);

    for (const scope of [
        'read_products',
        'write_products',
        'read_inventory',
        'write_inventory',
        'read_orders',
        'write_orders',
    ]) {
        await dialog.getByLabel(scope).check();
    }

    await dialog.getByRole('button', { name: 'Create key' }).click();

    return page.getByRole('status').locator('code').innerText();
}

function card(page: Page, title: string): Locator {
    return page.locator('[data-slot=card]').filter({ has: page.getByRole('heading', { name: title, exact: true }) });
}

async function open(page: Page, trigger: Locator): Promise<Locator> {
    await trigger.click();

    return page.getByRole('dialog');
}
