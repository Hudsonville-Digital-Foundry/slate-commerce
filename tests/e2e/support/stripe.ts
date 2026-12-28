import { expect, type Frame, type Page, test } from '@playwright/test';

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
    const form = await cardForm(page);

    await fieldOf(form, 'number').fill(number);
    await fieldOf(form, 'expiry').fill('12 / 34');
    await fieldOf(form, 'cvc').fill('123');

    const name = form.locator('#billingName');
    if (await name.isVisible()) {
        await name.fill('E2E Shopper');
    }

    const country = form.locator('#billingCountry, select[name=country]').first();
    if (await country.isVisible()) {
        await country.selectOption('US');
    }

    const postalCode = form.locator('#billingPostalCode, input[name=postalCode]').first();
    if (await postalCode.isVisible()) {
        await postalCode.fill('49426');
    }

    // Saving the card with Link would ask for a phone number...
    const saveCard = form.locator('#enableStripePass');
    if ((await saveCard.count()) > 0 && (await saveCard.isChecked())) {
        await saveCard.uncheck({ force: true });
    }

    await page.getByTestId('hosted-payment-submit-button').click();
}

const fields = {
    number: '#cardNumber, input[name=number]',
    expiry: '#cardExpiry, input[name=expiry]',
    cvc: '#cardCvc, input[name=cvc]',
};

const fieldOf = (form: Frame, name: keyof typeof fields) => form.locator(fields[name]).filter({ visible: true });

/** Finds the part of the page that asks for a card, which can be a frame inside it. */
async function cardForm(page: Page): Promise<Frame> {
    let found: Frame | undefined;

    await expect(async () => {
        for (const frame of page.frames()) {
            if (await fieldOf(frame, 'number').first().isVisible()) {
                found = frame;

                return;
            }

            // Stripe lays this button over the whole row without a size, so it can't be clicked the usual way...
            const chooseCard = frame.getByTestId('card-accordion-item-button');
            if ((await chooseCard.count()) > 0) {
                await chooseCard.first().dispatchEvent('click');
            }
        }

        throw new Error(`Stripe's page should ask for a card. It has:\n${(await outline(page)).join('\n')}`);
    }).toPass({ timeout: 30_000 });

    return found!;
}

/** What each frame of the page asks for, without what is filled in. */
function outline(page: Page): Promise<string[]> {
    return Promise.all(
        page.frames().map(async (frame) => {
            const { host, pathname } = new URL(frame.url(), 'https://nowhere');
            const parts = await frame
                .locator('input, select, button, iframe')
                .evaluateAll((all) =>
                    all.map((each) =>
                        [
                            each.tagName,
                            each.id,
                            each.getAttribute('name'),
                            each.getAttribute('data-testid'),
                            each.getAttribute('title'),
                        ]
                            .filter(Boolean)
                            .join(' '),
                    ),
                )
                .catch(() => []);

            return `${host}${pathname.slice(0, 40)}: ${parts.join(', ')}`;
        }),
    );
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
