import type { Locator, Page } from '@playwright/test';

import { minutes } from './support/env';
import { expect, test } from './support/fixtures';

const guide = (page: Page) => page.getByRole('region', { name: 'Practice guide' });

/** Does what the guide asks, the way someone who follows it would, until the lesson is over. */
async function follow(page: Page): Promise<number> {
    const card = guide(page);
    await expect(card).toBeVisible();

    for (let steps = 0; steps < 60; steps++) {
        const step = await card.getAttribute('data-step');

        if (step === 'finished') {
            return steps;
        }

        const next = card.getByRole('button', { name: /^(Next|Finish)$/ });
        const target = page.locator('[data-guide-target]').first();
        await expect(next.or(target).first(), `step ${step} should ask for something`).toBeVisible();

        if (await next.isVisible()) {
            await next.click();
        } else {
            await use(target, (await card.getAttribute('data-type')) ?? '');
        }

        // Some steps take two selections, such as looking someone up and choosing them...
        const again = async () => {
            if ((await card.getAttribute('data-step')) === step && !(await next.isVisible())) {
                await use(target, (await card.getAttribute('data-type')) ?? '');
            }

            return card.getAttribute('data-step');
        };
        await expect.poll(again, { message: `step ${step} should end`, intervals: [500, 1000] }).not.toBe(step);
    }

    throw new Error('The lesson never ended.');
}

async function use(target: Locator, type: string): Promise<void> {
    const options = { timeout: 2000 };
    const work = !type
        ? target.click(options)
        : (await target.evaluate((element) => element.tagName)) === 'SELECT'
          ? target.selectOption({ label: type }, options)
          : target.fill(type, options);
    // The step may have ended just before.
    await work.catch(() => undefined);
}

test('someone can finish every lesson, and nothing of it reaches the store', async ({ admin }) => {
    test.setTimeout(minutes(8));

    const reached: string[] = [];
    admin.on('request', (request) => {
        const { pathname } = new URL(request.url());
        if (!['GET', 'HEAD'].includes(request.method()) || /^\/(admin|api)\/(?!practice$)/.test(pathname)) {
            reached.push(`${request.method()} ${pathname}`);
        }
    });

    await admin.goto('/admin/practice');
    const lessons = await admin.getByRole('main').getByRole('listitem').getByRole('heading').allTextContents();
    expect(lessons.length, 'an owner with every module has every lesson').toBe(8);

    for (const title of lessons.map((lesson) => lesson.replace(/ \(done\)$/, ''))) {
        await test.step(title, async () => {
            await admin.getByRole('button', { name: new RegExp(`: ${title}$`) }).click();
            expect(await follow(admin)).toBeGreaterThan(3);
            await expect(admin.getByRole('main').getByText("You're practicing.")).toBeVisible();

            await guide(admin)
                .getByRole('button', { name: /^(Stop for now|Go to your store)$/ })
                .click();
            await expect(admin).toHaveURL(/\/admin$/);
            await admin.goto('/admin/practice');
            await expect(admin.getByRole('button', { name: `Do it again: ${title}` })).toBeVisible();
        });
    }

    expect(reached.filter((request) => request !== 'PUT /admin/tour')).toEqual([]);
});

test('someone can pause a lesson and go on where they stopped', async ({ admin }) => {
    await admin.goto('/admin/practice');
    await admin.getByRole('button', { name: /: Pack and send an order$/ }).click();
    await admin.locator('[data-guide-target]').click();
    await expect(guide(admin)).toHaveAttribute('data-step', '1');

    await guide(admin).getByRole('button', { name: 'Pause' }).click();
    await expect(admin).toHaveURL(/\/admin$/);
    await expect(guide(admin)).toBeHidden();

    await admin.getByRole('link', { name: /tour/i }).click();
    await admin.getByRole('button', { name: 'Go on: Pack and send an order' }).click();
    await expect(guide(admin)).toHaveAttribute('data-step', '1');

    // Loading a practice page again leaves the practice store, and never opens the real page behind it.
    await admin.reload();
    await expect(admin).toHaveURL(/\/admin\/practice$/);
});
