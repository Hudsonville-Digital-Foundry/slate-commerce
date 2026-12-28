import { goToStripe, continueToPayment, fillCheckout } from './support/checkout';
import { minutes } from './support/env';
import { expect, test } from './support/fixtures';
import { rates } from './support/run';
import { formatMoney } from './support/slate';
import { authenticate, cards, patience, payWithCard, returnToOrder } from './support/stripe';

test.beforeEach(({ run }) => {
    expect(run.stripe, 'Switch on Stripe in the admin, under Modules, to run these tests').toBe(true);
});

test('a shopper pays the right amount and gets their order', async ({ page, admin, slate, run, email, addProduct }) => {
    const product = await addProduct({ name: 'Mug', price: 2500, stock: 5 });
    const variant = product.variants[0]!;
    const cart = await slate.cartWith(variant, 2);
    const money = (amount: number) => formatMoney(amount, run.currency);

    // 50.00, less 10%, plus 10% tax on what is left, plus delivery...
    const discount = (5000 * rates.discountPercent) / 100;
    const tax = ((5000 - discount) * rates.taxPercent) / 100;
    const total = 5000 - discount + tax + rates.shipping;

    await fillCheckout(page, run, cart, email);
    await page.getByLabel('Discount code').fill(run.id);
    await page.getByRole('button', { name: 'Apply' }).click();

    const summary = page.getByRole('complementary', { name: 'Your order' });
    await expect(summary).toContainText(`Total${money(total)}`);
    await expect(summary).toContainText(`Tax${money(tax)}`);

    await continueToPayment(page);
    expect(await slate.stock(variant.id), 'stock is held while the shopper pays').toEqual({ onHand: 5, committed: 2 });

    await payWithCard(page, cards.works);
    await returnToOrder(page);
    await expect(page.getByRole('heading', { name: 'Thank you for your order' })).toBeVisible();

    const [order, ...others] = await slate.ordersOf(email);
    expect(others).toEqual([]);
    expect(order).toMatchObject({
        payment_status: 'paid',
        payments: [{ provider: 'stripe', status: 'paid' }],
        fulfillment_status: 'unfulfilled',
        subtotal: 5000,
        discount_total: discount,
        shipping_total: rates.shipping,
        tax_total: tax,
        total,
        // Slate writes here when Stripe took another amount than the order's total...
        attention: '',
    });
    expect(await slate.cart(cart.token)).toMatchObject({ completed: true });

    await admin.goto(`/admin/orders?search=${order!.number}`);
    await admin.getByRole('link', { name: order!.number, exact: true }).click();
    await expect(admin.getByRole('heading', { name: `Order ${order!.number}` })).toBeVisible();
    await expect(admin.getByText(email)).toBeVisible();
    await expect(admin.getByText('Paid', { exact: true })).toBeVisible();
});

test('a declined card can be replaced by one that works', async ({ page, slate, run, email, addProduct }) => {
    const product = await addProduct({ name: 'Declined' });
    await goToStripe(page, run, await slate.cartWith(product.variants[0]!, 1), email);

    await payWithCard(page, cards.declined);
    await expect(page.getByText(/card (was|has been) declined/i).first()).toBeVisible({ timeout: patience() });
    expect(await slate.ordersOf(email)).toMatchObject([{ payment_status: 'pending' }]);

    await payWithCard(page, cards.works);
    await returnToOrder(page);
    expect(await slate.ordersOf(email)).toMatchObject([{ payment_status: 'paid' }]);
});

test('a card that asks for 3D Secure works', async ({ page, slate, run, email, addProduct }) => {
    const product = await addProduct({ name: 'Secure' });
    await goToStripe(page, run, await slate.cartWith(product.variants[0]!, 1), email);

    await payWithCard(page, cards.asksForAuthentication);
    await authenticate(page);
    await returnToOrder(page);
    expect(await slate.ordersOf(email)).toMatchObject([{ payment_status: 'paid' }]);
});

test('a shopper who leaves Stripe can check out again', async ({ page, slate, run, email, addProduct }) => {
    const product = await addProduct({ name: 'Second thoughts', stock: 1 });
    const cart = await slate.cartWith(product.variants[0]!, 1);

    await goToStripe(page, run, cart, email);
    expect(await slate.stock(product.variants[0]!.id)).toEqual({ onHand: 1, committed: 1 });

    // The last unit is held for the shopper's own first attempt, so they can still have it...
    await goToStripe(page, run, cart, email);
    await payWithCard(page, cards.works);
    await returnToOrder(page);

    expect(await slate.ordersOf(email)).toMatchObject([{ status: 'canceled' }, { payment_status: 'paid' }]);
    expect(await slate.stock(product.variants[0]!.id)).toEqual({ onHand: 1, committed: 1 });
});

test('staff can cancel an order before it is paid', async ({ page, admin, slate, run, email, addProduct }) => {
    const product = await addProduct({ name: 'Canceled', stock: 4 });
    await goToStripe(page, run, await slate.cartWith(product.variants[0]!, 3), email);
    const [order] = await slate.ordersOf(email);

    await admin.goto(`/admin/orders/${order!.id}`);
    await admin.getByRole('button', { name: 'Cancel order' }).click();
    await admin.getByRole('dialog').getByRole('button', { name: 'Cancel order' }).click();
    await expect(admin.getByText('Canceled', { exact: true })).toBeVisible();

    expect(await slate.stock(product.variants[0]!.id)).toEqual({ onHand: 4, committed: 0 });
});

test("Stripe's webhook settles an order when the shopper never comes back", async ({
    page,
    slate,
    run,
    email,
    addProduct,
}) => {
    test.skip(!run.webhook, 'Stripe has no webhook signing secret in the admin, under Modules.');

    const product = await addProduct({ name: 'Webhook' });
    await goToStripe(page, run, await slate.cartWith(product.variants[0]!, 1), email);

    // Slate also settles an order when its page is opened, so keep the shopper away from it...
    await page.route('**/checkout/orders/**', (route) => route.abort());
    await payWithCard(page, cards.works);

    await expect
        .poll(async () => (await slate.ordersOf(email))[0]?.payment_status, {
            message:
                'The webhook should mark the order as paid. If it stays pending, check the deliveries of the webhook in ' +
                "Stripe's dashboard: its address, its checkout.session events and its signing secret.",
            timeout: Math.max(patience(), minutes(1.5)),
        })
        .toBe('paid');
});

test('a webhook that Stripe did not sign is refused', async ({ request }) => {
    const response = await request.post('/api/webhooks/payments/stripe', {
        headers: { 'Stripe-Signature': `t=${Math.floor(Date.now() / 1000)},v1=${'0'.repeat(64)}` },
        data: { type: 'checkout.session.completed', data: { object: { id: 'cs_test_invented' } } },
    });

    expect(response.status()).toBe(400);
});
