import { env } from './support/env';
import { expect, test } from './support/fixtures';
import type { Product } from './support/slate';

test.skip(!env.shopURL, 'Set SLATE_E2E_SHOP_URL to test a shop that was built from templates/astro.');

test('a shopper goes from the shop to the checkout', async ({ page, slate }) => {
    // The shop only has pages for products that existed when it was built, so use one of those...
    const { data } = await slate.storefront<{ data: (Product & { available: boolean })[] }>(
        'GET',
        '/products?per_page=100&sort=title',
    );

    await page.goto(env.shopURL);
    const links = await page.locator('a.card').evaluateAll((all) => all.map((link) => link.getAttribute('href')));
    const product = data.find((each) => each.available && links.includes(`/products/${each.handle}`));
    expect(product, 'the shop should list a product that is in stock').toBeDefined();

    await page.locator(`a.card[href="/products/${product!.handle}"]`).click();
    await expect(page.getByRole('heading', { name: product!.title, level: 1 })).toBeVisible();

    // The first choice of size or color can be sold out...
    const wanted = (product!.variants as (Product['variants'][number] & { available: boolean })[]).find(
        (v) => v.available,
    );
    await page.goto(`${page.url().split('?')[0]}?variant=${wanted!.id}`);
    await page.getByRole('button', { name: 'Add to cart' }).click();
    await page.getByRole('link', { name: 'Go to your cart' }).click();

    await expect(page.getByRole('link', { name: product!.title })).toBeVisible();
    await page.getByRole('link', { name: 'Check out' }).click();
    await expect(page.getByRole('heading', { name: 'Checkout' })).toBeVisible();
    await expect(page.getByRole('complementary', { name: 'Your order' })).toContainText(product!.title);
});

test('staff preview a product that shoppers cannot see', async ({ admin, page, run }) => {
    const title = `${run.id} Not yet`;

    await admin.goto('/admin/products/create');
    await admin.getByLabel('Title').first().fill(title);
    await admin.getByRole('button', { name: 'Save' }).click();
    await expect(admin.getByRole('heading', { name: title, level: 1 })).toBeVisible();

    const opened = admin.waitForEvent('popup');
    await admin.getByRole('link', { name: 'Preview' }).click();
    const preview = await opened;
    await expect(preview.getByRole('heading', { name: title, level: 1 })).toBeVisible();
    await expect(preview.getByText('This is a preview.')).toBeVisible();

    // The link also works for someone who isn't signed in, and nothing else does...
    await page.goto(preview.url());
    await expect(page.getByRole('heading', { name: title, level: 1 })).toBeVisible();
    await page.goto(`${preview.url().split('?')[0]}?slate_preview=invented`);
    await expect(page.getByText('This preview link has expired.')).toBeVisible();

    await admin.getByRole('button', { name: 'Delete' }).click();
    await admin.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
    await expect(admin).toHaveURL(/\/admin\/products$/);
});
