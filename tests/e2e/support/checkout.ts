import { expect, type Page } from '@playwright/test';

import { country, prefix, type Run } from './run';
import type { Cart } from './slate';

/** Fills in Slate's checkout page, up to the button that leads to the payment. */
export async function fillCheckout(page: Page, run: Run, cart: Cart, email: string): Promise<void> {
    await page.goto(cart.checkout_url);
    await page.getByLabel('Email').fill(email);
    await page.getByLabel('First name').fill(prefix);
    await page.getByLabel('Last name').fill('Shopper');
    await page.getByLabel('Address', { exact: true }).fill('1 Test Street');
    await page.getByLabel('City').fill('McMurdo');
    await page.getByLabel('State or province code (optional)').fill(run.id);

    // It is a list when every delivery rate names its countries, and a text field otherwise...
    const list = page.getByRole('combobox', { name: 'Country' });

    if (await list.isVisible()) {
        await list.selectOption(country);
    } else {
        await page.getByLabel('Country code').fill(country);
    }

    // The choice only shows once the server has priced it...
    const delivery = page.getByRole('radio', { name: run.id });
    await delivery.click();
    await expect(delivery).toBeChecked();
    await page.getByRole('radio', { name: 'Card', exact: true }).check();
}

/** Orders a cart and ends on Stripe's page. */
export async function goToStripe(page: Page, run: Run, cart: Cart, email: string): Promise<void> {
    await fillCheckout(page, run, cart, email);
    await continueToPayment(page);
}

export async function continueToPayment(page: Page): Promise<void> {
    const slate = new URL(page.url()).origin;
    const refused = page.getByRole('alert').or(page.locator('[aria-invalid=true] + p'));

    await page.getByRole('button', { name: 'Continue to payment' }).click();
    await expect
        .poll(
            async () => {
                if (new URL(page.url()).origin !== slate) {
                    return 'on the payment page';
                }

                return (await refused.allTextContents().catch(() => [])).join(' ') || 'still at checkout';
            },
            {
                message: 'Slate should send the shopper to Stripe. Its log says why if Stripe refused.',
                timeout: 30_000,
            },
        )
        .toBe('on the payment page');
}
