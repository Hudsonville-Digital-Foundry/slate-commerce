import { existsSync, rmSync } from 'node:fs';

import { expect, type Page, test } from '@playwright/test';

import { files } from './support/env';
import { prefix } from './support/run';

// Everything named like a run goes, so this also tidies up after runs that were cut short.
test('remove what the tests added', async ({ browser }) => {
    test.skip(!existsSync(files.session), 'Nobody signed in, so nothing was added.');

    const context = await browser.newContext({ storageState: files.session });
    const page = await context.newPage();

    await deleteAll(page, '/admin/settings', 'listitem');
    await deleteAll(page, '/admin/settings/taxes', 'listitem');
    await deleteAll(page, '/admin/discounts', 'row');
    await deleteAll(page, '/admin/integrations', 'listitem');

    await context.close();
    rmSync(files.session);
    rmSync(files.run, { force: true });
});

async function deleteAll(page: Page, path: string, role: 'listitem' | 'row'): Promise<void> {
    await page.goto(path);

    const ours = page.getByRole(role).filter({ hasText: new RegExp(`^${prefix}[0-9A-Z]{8}`) });

    for (let left = await ours.count(); left > 0; left--) {
        await ours.first().getByRole('button', { name: 'Delete' }).click();
        await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
        await expect(ours).toHaveCount(left - 1);
    }
}
