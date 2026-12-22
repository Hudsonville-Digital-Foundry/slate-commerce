import { defineConfig, devices } from '@playwright/test';

export default defineConfig({
    testMatch: '*.spec.ts',
    outputDir: 'results',
    // The tests share one WordPress, and change its theme and plugins...
    workers: 1,
    forbidOnly: !!process.env.CI,
    timeout: 60_000,
    reporter: 'list',
    use: {
        ...devices['Desktop Chrome'],
        baseURL: 'http://localhost:8080',
        locale: 'en-US',
        screenshot: 'only-on-failure',
        launchOptions: { executablePath: process.env.CHROMIUM_PATH },
    },
});
