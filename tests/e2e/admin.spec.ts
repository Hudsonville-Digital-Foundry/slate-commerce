import { expect, test } from './support/fixtures';
import { type Product, typeMoney } from './support/slate';

test('the admin asks people to sign in, and refuses a wrong password', async ({ page }) => {
    await page.goto('/admin/orders');
    await expect(page).toHaveURL(/\/login$/);

    await page.getByLabel('Email').fill('nobody@example.com');
    await page.getByLabel('Password').fill('not the password');
    await page.getByRole('button', { name: 'Sign in' }).click();
    await expect(page.locator('[aria-invalid=true]')).toBeVisible();
    await expect(page).toHaveURL(/\/login$/);
});

test('the admin API needs a key', async ({ request }) => {
    const anonymous = await request.get('/api/admin/orders');
    expect(anonymous.status()).toBe(401);

    const invented = await request.get('/api/admin/orders', { headers: { Authorization: 'Bearer slate_invented' } });
    expect(invented.status()).toBe(401);
});

test('a product added in the admin goes on sale with its stock', async ({ admin, slate, run }) => {
    const title = `${run.id} Handmade`;

    await admin.goto('/admin/products/create');
    await admin.getByLabel('Title').first().fill(title);
    await admin.getByLabel('Status').selectOption('active');
    await admin.getByLabel(`Price (${run.currency})`).fill(typeMoney(4200, run.currency));
    await admin.getByLabel('SKU').fill(`${run.id}-HANDMADE`);
    await admin.getByRole('button', { name: 'Save' }).click();
    await expect(admin.getByRole('heading', { name: title, level: 1 })).toBeVisible();

    const find = async () => {
        const { data } = await slate.storefront<{ data: (Product & { available: boolean })[] }>(
            'GET',
            `/products?search=${encodeURIComponent(title)}`,
        );

        return data[0];
    };
    const product = await find();
    expect(product).toMatchObject({ title, available: false, variants: [{ price: 4200 }] });

    await admin.goto(`/admin/inventory?search=${encodeURIComponent(title)}`);
    await admin.getByRole('button', { name: `0 on hand at ${run.locationName}. Change it` }).click();
    await admin.getByLabel('Units on the shelf').fill('3');
    await admin.getByRole('button', { name: 'Save' }).click();
    await expect(admin.getByRole('button', { name: `3 on hand at ${run.locationName}. Change it` })).toBeVisible();
    expect(await find()).toMatchObject({ available: true });

    await admin.goto(`/admin/products/${product!.id}`);
    await admin.getByRole('button', { name: 'Delete' }).click();
    await admin.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await expect(admin).toHaveURL(/\/admin\/products$/);
    expect(await find()).toBeUndefined();
});

test("the values of a product's options make its variants, and a new value leaves them alone", async ({
    admin,
    slate,
    run,
}) => {
    const title = `${run.id} Tee`;
    const save = async () => {
        const saved = admin.waitForResponse((r) => ['POST', 'PUT'].includes(r.request().method()));
        await admin.getByRole('button', { name: 'Save' }).click();
        await saved;
    };
    const variants = async () => {
        const { variants: found } = await slate.admin<Product>('GET', `/products/${admin.url().split('/').pop()}`);

        return found;
    };

    await admin.goto('/admin/products/create');
    await admin.getByLabel('Title').first().fill(title);
    await admin.getByLabel(`Price (${run.currency})`).fill(typeMoney(3000, run.currency));

    for (const [index, name, values] of [
        [1, 'Size', 'S, M'],
        [2, 'Color', 'Red, Blue'],
    ] as const) {
        await admin.getByRole('button', { name: 'Add option' }).click();
        await admin.getByLabel(`Option ${index}`, { exact: true }).fill(name);
        await admin.getByLabel(`Add values of ${name}`).fill(values);
        await admin.getByLabel(`Add values of ${name}`).press('Enter');
    }

    await admin.getByRole('button', { name: 'Remove M / Blue' }).click();
    await save();
    await expect(admin.getByRole('heading', { name: title, level: 1 })).toBeVisible();
    const before = await variants();
    expect(before.map(({ option_values: values }) => values.join(' / '))).toEqual(['S / Red', 'S / Blue', 'M / Red']);

    // Without leaving the page, so that the form has to know what was saved...
    await admin.getByLabel('Rename Red').fill('Crimson');
    await admin.getByLabel('Rename Red').press('Enter');
    await admin.getByLabel('Add values of Size').fill('L');
    await admin.getByLabel('Add values of Size').press('Enter');
    await save();
    await expect.poll(async () => (await variants()).length).toBe(5);

    const after = await variants();
    expect(after.map(({ option_values: values }) => values.join(' / '))).toEqual([
        'S / Crimson',
        'S / Blue',
        'M / Crimson',
        'L / Crimson',
        'L / Blue',
    ]);
    expect(after.slice(0, 3).map(({ id }) => id)).toEqual(before.map(({ id }) => id));
    expect(after.every(({ price }) => price === 3000)).toBe(true);

    await admin.getByRole('button', { name: 'Delete' }).click();
    await admin.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await expect(admin).toHaveURL(/\/admin\/products$/);
});
