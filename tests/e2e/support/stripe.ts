import { expect, type Page, test } from '@playwright/test';

import { minutes } from './env';

/** Stripe's test cards. See https://docs.stripe.com/testing. */
export const cards = {
    works: '4242424242424242',
    declined: '4000000000000002',
    asksForAuthentication: '4000000000003220',
};

const orderPage = /\/checkout\/orders\/\w+/;

/**
 * Fills in a card on the page that Stripe hosts, and pays.
 *
 * This is the only file that knows what Stripe's page looks like. Stripe can
 * change it at any time, so look here first when every payment fails at once.
 */
export async function payWithCard(page: Page, number: string): Promise<void> {
    const card = page.locator('#cardNumber').filter({ visible: true });
    const chooseCard = page.getByTestId('card-accordion-item-button');

    await expect(card.or(chooseCard).first(), "Stripe's page should ask for a card").toBeAttached({ timeout: 30_000 });

    if (!(await card.isVisible())) {
        // Stripe lays this button over the whole row without a size, so it can't be clicked the usual way...
        await chooseCard.dispatchEvent('click');
    }

    await card.fill(number);
    await page.locator('#cardExpiry').fill('12 / 34');
    await page.locator('#cardCvc').fill('123');

    const name = page.locator('#billingName');
    if (await name.isVisible()) {
        await name.fill('E2E Shopper');
    }

    const country = page.locator('#billingCountry');
    if (await country.isVisible()) {
        await country.selectOption('US');
    }

    const postalCode = page.locator('#billingPostalCode');
    if (await postalCode.isVisible()) {
        await postalCode.fill('49426');
    }

    // Saving the card with Link would ask for a phone number...
    const saveCard = page.locator('#enableStripePass');
    if ((await saveCard.count()) > 0 && (await saveCard.isChecked())) {
        await saveCard.uncheck({ force: true });
    }

    await page.getByTestId('hosted-payment-submit-button').click();
}

/** Answers the bank's question that a 3D Secure card brings up. */
export async function authenticate(page: Page): Promise<void> {
    // The question is a few frames deep, and how deep has changed before...
    await expect(async () => {
        for (const frame of page.frames()) {
            const complete = frame.locator('#test-source-authorize-3ds');

            if (await complete.isVisible().catch(() => false)) {
                await complete.click({ timeout: 2000 });

                return;
            }
        }

        throw new Error("Stripe's 3D Secure test page didn't show up.");
    }).toPass({ timeout: patience() });
}

/** Waits until Stripe took the payment and sent the shopper back to their order. */
export async function returnToOrder(page: Page): Promise<void> {
    await expect(page, hint).toHaveURL(orderPage, { timeout: patience() });
}

const hint =
    'Stripe should take the payment and send the shopper back. If the screenshot shows a captcha, ' +
    'run `npm run e2e:headed` and answer it in the browser.';

/** With a visible browser, there is time for a person to answer a captcha. */
export function patience(): number {
    if (test.info().project.use.headless === false) {
        test.info().setTimeout(minutes(10));

        return minutes(4);
    }

    return minutes(1);
}
