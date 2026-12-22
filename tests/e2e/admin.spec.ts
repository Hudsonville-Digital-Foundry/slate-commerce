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
