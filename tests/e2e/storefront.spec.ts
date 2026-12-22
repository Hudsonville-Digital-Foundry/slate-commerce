import { expect, test } from './support/fixtures';
import type { Cart, Product } from './support/slate';

test('a product for sale can be found, and a draft cannot', async ({ slate, run, request, addProduct }) => {
    const active = await addProduct({ name: 'Active' });
    const draft = await addProduct({ name: 'Draft', status: 'draft' });

    const found = await slate.storefront<{ data: Product[] }>('GET', `/products?search=${run.id}`);
    expect(found.data.map((product) => product.id)).toEqual([active.id]);

    expect((await request.get(`/api/storefront/products/${active.handle}`)).status()).toBe(200);
    expect((await request.get(`/api/storefront/products/${draft.handle}`)).status()).toBe(404);
});

test('a cart adds up, and takes a discount code', async ({ slate, run, addProduct }) => {
    const mug = await addProduct({ name: 'Mug', price: 1800 });
    const tee = await addProduct({ name: 'Tee', price: 2800 });

    const { token } = await slate.cartWith(mug.variants[0]!, 2);
    let cart = await slate.storefront<Cart>('POST', `/carts/${token}/items`, {
        variant_id: tee.variants[0]!.id,
        quantity: 1,
    });
    expect(cart.subtotal).toBe(6400);

    cart = await slate.storefront<Cart>('PUT', `/carts/${token}/items`, {
        variant_id: mug.variants[0]!.id,
        quantity: 0,
    });
    expect(cart.lines).toHaveLength(1);
    expect(cart.subtotal).toBe(2800);

    cart = await slate.storefront<Cart>('PUT', `/carts/${token}/discount`, { code: run.id.toLowerCase() });
    expect(cart.discount_total).toBe(280);

    cart = await slate.storefront<Cart>('PUT', `/carts/${token}/discount`, { code: 'NOT-A-CODE' });
    expect(cart.discount_total).toBe(0);
    expect(cart.problems.map((problem) => problem.field)).toEqual(['discount_code']);
});

test('nobody can check out more than there is in stock', async ({ page, slate, addProduct }) => {
    const product = await addProduct({ name: 'Scarce', stock: 1 });
    const cart = await slate.cartWith(product.variants[0]!, 2);

    await page.goto(cart.checkout_url);
    await expect(page.getByRole('alert')).toContainText(`There are only 1 of ${product.title} left.`);
    await expect(page.getByRole('button', { name: 'Continue to payment' })).toBeDisabled();
});
