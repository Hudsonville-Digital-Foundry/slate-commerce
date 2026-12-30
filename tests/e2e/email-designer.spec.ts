import type { Locator } from '@playwright/test';

import { expect, test } from './support/fixtures';

test('staff start an email from a template, and drag a part into it', async ({ admin, run }) => {
    await admin.goto('/admin/marketing/campaigns/create');
    await admin.getByRole('button', { name: /^Newsletter/ }).click();

    const email = admin.getByRole('region', { name: 'Email' });
    const story = email.getByRole('button', { name: 'Heading: [Your first story]' });
    await story.scrollIntoViewIfNeeded();
    await expect(story).toBeVisible();

    const from = (await admin.getByRole('button', { name: 'Button', exact: true }).boundingBox())!;
    const to = (await story.boundingBox())!;
    await admin.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
    await admin.mouse.down();
    await admin.mouse.move(to.x + 40, to.y + to.height + 4, { steps: 10 });
    await admin.mouse.up();
    await admin.getByLabel('What it says').fill(`${run.id} story`);

    // A click right after a drop counts as part of it, and the tests are fast enough to notice...
    const select = (part: Locator, position?: { x: number; y: number }) =>
        expect(async () => {
            await part.click({ position });
            await expect(part).toHaveAttribute('aria-pressed', 'true', { timeout: 500 });
        }).toPass();

    // What is inside columns stays in reach while the columns are selected...
    await select(email.getByRole('button', { name: 'Two columns' }).first(), { x: 5, y: 2 });
    await select(story);
    await email.getByRole('button', { name: `Button: ${run.id} story` }).click();

    const parts = email.locator('button[aria-keyshortcuts]');
    const names = () => parts.evaluateAll((all) => all.map((each) => each.getAttribute('aria-label')));
    const moved = async () => {
        const all = await names();

        return all.indexOf(`Button: ${run.id} story`) - all.indexOf('Heading: [Your first story]');
    };
    await expect.poll(moved).toBe(1);

    await admin.getByRole('button', { name: 'Undo' }).click();
    await expect.poll(async () => (await names()).includes(`Button: ${run.id} story`)).toBe(false);
    await admin.getByRole('button', { name: 'Redo' }).click();
    await expect.poll(moved).toBe(1);

    await admin.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(admin.getByRole('button', { name: 'Saved' })).toBeVisible();
    await admin.reload();
    await expect.poll(moved).toBe(1);
});

test('staff fill two columns with the keyboard alone', async ({ admin }) => {
    await admin.goto('/admin/marketing/campaigns/create');
    await admin.getByRole('button', { name: /^Start empty/ }).press('Enter');
    await admin.getByRole('button', { name: 'Two columns' }).press('Enter');
    await admin
        .getByRole('group', { name: 'Add to the right side' })
        .getByRole('button', { name: 'Heading' })
        .press('Enter');
    await expect(admin.getByRole('complementary', { name: 'Parts' })).toBeFocused();
    await admin.keyboard.press('Tab');
    await admin.keyboard.press('Tab');
    await admin.keyboard.type('On the right');

    const email = admin.getByRole('region', { name: 'Email' });
    const heading = email.getByRole('button', { name: 'Heading: On the right' });
    await expect(heading).toBeVisible();
    const columns = (await email.getByRole('button', { name: 'Two columns' }).boundingBox())!;
    expect((await heading.boundingBox())!.x).toBeGreaterThan(columns.x + columns.width / 2 - 20);
});
