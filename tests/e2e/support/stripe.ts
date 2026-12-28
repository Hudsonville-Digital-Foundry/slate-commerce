import { expect, type Frame, type Locator, type Page, test } from '@playwright/test';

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

    const name = form.locator('#billingName').or(form.getByLabel('Name on card'));
    if (await name.isVisible()) {
        await name.fill('E2E Shopper');
    }

    const country = form
        .locator('#billingCountry')
        .or(form.getByRole('combobox', { name: /^Country/ }))
        .first();
    if (await country.isVisible()) {
        await country.selectOption('US');
    }

    const postalCode = form
        .locator('#billingPostalCode')
        .or(form.getByRole('textbox', { name: /^(ZIP|Postal)/ }))
        .first();
    if (await postalCode.isVisible()) {
        await postalCode.fill('49426');
    }

    // Saving the card with Link would ask for a phone number...
    const saveCard = form
        .locator('#enableStripePass')
        .or(form.getByRole('checkbox', { name: /^Save my info/ }))
        .first();
    if ((await saveCard.count()) > 0 && (await saveCard.isChecked())) {
        await saveCard.uncheck({ force: true });
    }

    await press(
        form
            .getByTestId('hosted-payment-submit-button')
            .or(form.getByRole('button', { name: 'Pay', exact: true }))
            .first(),
    );
}

/**
 * Clicks until the button is disabled or gone. Stripe's page moves while it's
 * still working something out, and then a click can get lost.
 */
async function press(button: Locator): Promise<void> {
    const pressed = await button.elementHandle({ timeout: 10_000 });

    await expect(async () => {
        await pressed!.click({ timeout: 2000 }).catch(() => undefined);
        await expect
            .poll(() => pressed!.isEnabled().catch(() => false), { timeout: 3000, intervals: [50] })
            .toBe(false);
    }, 'The button should do something').toPass({ timeout: 30_000 });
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

            // Stripe lays the older button over the whole row without a size, so it can't be clicked the usual way...
            const chooseCard = frame
                .getByTestId('card-accordion-item-button')
                .or(frame.getByRole('button', { name: 'Card', exact: true }));
            if ((await chooseCard.count()) > 0) {
                await chooseCard.first().dispatchEvent('click');
            }
        }

        throw new Error(`Stripe's page should ask for a card. It has:\n${(await outline(page)).join('\n')}`);
    }).toPass({ timeout: 30_000 });

    return found!;
}

/** What someone sees in each frame of the page. */
async function outline(page: Page): Promise<string[]> {
    const seen = await Promise.all(
        page.frames().map(async (frame) => {
            const { host, pathname } = new URL(frame.url(), 'https://nowhere');
            const parts = await frame
                .locator('body')
                .ariaSnapshot({ timeout: 2000 })
                .catch(() => '');

            return parts && `${host}${pathname.slice(0, 40)}\n${parts}`;
        }),
    );

    return seen.filter(Boolean);
}

/** Answers the bank's question that a 3D Secure card brings up. */
export async function authenticate(page: Page): Promise<void> {
    // The question is a few frames deep, and how deep has changed before...
    await expect(async () => {
        for (const frame of page.frames()) {
            const complete = frame.locator('#test-source-authorize-3ds');

            if (await complete.isVisible().catch(() => false)) {
                await press(complete);

                return;
            }
        }

        throw new Error("Stripe's 3D Secure test page didn't show up.");
    }).toPass({ timeout: patience() });
}

/** Waits until Stripe took the payment and sent the shopper back to their order. */
export async function returnToOrder(page: Page): Promise<void> {
    try {
        await expect(page, hint).toHaveURL(orderPage, { timeout: patience() });
    } catch (error) {
        // The page often says why, in a frame that the report doesn't show...
        console.log((await outline(page)).join('\n'));

        throw error;
    }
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

/** Waits until Stripe says that it didn't take the card. */
export async function expectDeclined(page: Page): Promise<void> {
    await expect(async () => {
        for (const frame of page.frames()) {
            if (
                await frame
                    .getByText(/card (was|has been) declined/i)
                    .first()
                    .isVisible()
            ) {
                return;
            }
        }

        throw new Error('Stripe should say that the card was declined.');
    }).toPass({ timeout: patience() });
}
