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
