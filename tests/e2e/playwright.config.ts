import { defineConfig, devices } from '@playwright/test';

import { env, minutes } from './support/env';

export default defineConfig({
    outputDir: 'results',
    // The tests share one store, and Stripe limits how fast test accounts may go...
    workers: 1,
    fullyParallel: false,
    forbidOnly: !!process.env.CI,
    timeout: minutes(2),
    expect: { timeout: 15_000 },
    reporter: [['list'], ['html', { outputFolder: 'report', open: 'never' }]],
    use: {
        ...devices['Desktop Chrome'],
        baseURL: env.url,
        locale: 'en-US',
        actionTimeout: 15_000,
        screenshot: 'only-on-failure',
    },
    projects: [
        { name: 'set up', testMatch: 'setup.ts', teardown: 'clean up' },
        { name: 'clean up', testMatch: 'teardown.ts' },
        {
            name: 'store',
            testMatch: '*.spec.ts',
            dependencies: ['set up'],
            use: { trace: 'retain-on-failure' },
        },
    ],
});
