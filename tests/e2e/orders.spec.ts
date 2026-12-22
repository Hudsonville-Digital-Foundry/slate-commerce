import { goToStripe } from './support/checkout';
import { expect, test } from './support/fixtures';
import { formatMoney, typeMoney } from './support/slate';
import { cards, payWithCard, returnToOrder } from './support/stripe';

test.beforeEach(({ run }) => {
    expect(run.stripe, 'Switch on Stripe in the admin, under Modules, to run these tests').toBe(true);
});

test('staff send an order in two parcels, and the shopper can follow it', async ({
    page,
    admin,
    slate,
    run,
    email,
    addProduct,
}) => {
    const product = await addProduct({ name: 'Parcel', stock: 5 });
    const variant = product.variants[0]!;
    await goToStripe(page, run, await slate.cartWith(variant, 2), email);
    await payWithCard(page, cards.works);
    await returnToOrder(page);
    const [order] = await slate.ordersOf(email);

    await admin.goto(`/admin/orders/${order!.id}`);
    await admin.getByRole('button', { name: 'Send items' }).click();
    await admin.getByRole('dialog').getByRole('spinbutton').fill('1');
    await admin.getByLabel('Carrier').fill('UPS');
    await admin.getByLabel('Tracking number').fill('1Z999');
    await admin.getByLabel('Tracking link').fill('https://example.com/track/1Z999');
    await admin.getByRole('button', { name: 'Mark as sent and email the customer' }).click();
    await expect(admin.getByText('Partly sent', { exact: true })).toBeVisible();
    expect(await slate.stock(variant.id)).toEqual({ onHand: 4, committed: 1 });

    await page.reload();
    await expect(page.getByText('Part of your order is on its way.')).toBeVisible();
    await expect(page.getByRole('link', { name: '1Z999' })).toHaveAttribute('href', 'https://example.com/track/1Z999');

    await admin.getByRole('button', { name: 'Send items' }).click();
    await admin.getByRole('button', { name: 'Mark as sent and email the customer' }).click();
    await expect(admin.getByText('Sent', { exact: true })).toBeVisible();
    expect(await slate.stock(variant.id)).toEqual({ onHand: 3, committed: 0 });
});

test('staff refund part of an order, then the rest', async ({ page, admin, slate, run, email, addProduct }) => {
    const product = await addProduct({ name: 'Refund', stock: 5 });
    const variant = product.variants[0]!;
    await goToStripe(page, run, await slate.cartWith(variant, 2), email);
    await payWithCard(page, cards.works);
    await returnToOrder(page);
    const [order] = await slate.ordersOf(email);
    const money = (amount: number) => formatMoney(amount, run.currency);
    const dialog = admin.getByRole('dialog');

    await admin.goto(`/admin/orders/${order!.id}`);
    await admin.getByRole('button', { name: 'Refund' }).click();
    await dialog.getByLabel('Amount').fill(typeMoney(1000, run.currency));
    await dialog.getByRole('button', { name: `Refund ${money(1000)}` }).click();
    await expect(admin.getByText('Partly refunded', { exact: true })).toBeVisible({ timeout: 30_000 });
    expect(await slate.order(order!.id)).toMatchObject({ payment_status: 'partially_refunded', refunded_total: 1000 });
    expect(await slate.stock(variant.id)).toEqual({ onHand: 5, committed: 2 });

    // The rest comes with both units, which go back on sale...
    await admin.getByRole('button', { name: 'Refund' }).click();
    await dialog.getByRole('spinbutton').fill('2');
    await dialog.getByRole('button', { name: `Refund ${money(order!.total - 1000)}` }).click();
    await expect(admin.getByText('Refunded', { exact: true }).first()).toBeVisible({ timeout: 30_000 });
    await expect
        .poll(async () => (await slate.order(order!.id)).payment_status, { message: 'Stripe should take both refunds' })
        .toBe('refunded');
    expect(await slate.stock(variant.id)).toEqual({ onHand: 5, committed: 0 });

    await page.reload();
    await expect(page.getByRole('heading', { name: 'This order was refunded' })).toBeVisible();
});
