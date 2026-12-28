import { existsSync } from 'node:fs';
import path from 'node:path';

const folder = path.resolve(import.meta.dirname, '..');
const file = path.join(folder, '.env');

if (existsSync(file)) {
    process.loadEnvFile(file);
}

function required(name: string): string {
    const value = process.env[name];

    if (!value) {
        throw new Error(`Set ${name}, in the environment or in tests/e2e/.env. See docs/e2e.md.`);
    }

    return value;
}

export const env = {
    url: new URL(required('SLATE_E2E_URL')).origin,
    email: required('SLATE_E2E_EMAIL'),
    password: required('SLATE_E2E_PASSWORD'),
    shopURL: process.env.SLATE_E2E_SHOP_URL ?? '',
    allModules: process.env.SLATE_E2E_ALL_MODULES === 'true',
    stripe: {
        secretKey: process.env.SLATE_E2E_STRIPE_KEY ?? '',
        webhookSecret: process.env.SLATE_E2E_STRIPE_WEBHOOK_SECRET ?? '',
    },
};

/** What the setup leaves for the tests. Both files hold secrets, so git ignores them. */
export const files = {
    session: path.join(folder, '.state', 'session.json'),
    run: path.join(folder, '.state', 'run.json'),
};

export const minutes = (count: number) => count * 60_000;
