import { readFileSync } from 'node:fs';

import { files } from './env';

/** What one run of the tests added to the store, and what it found there. */
export interface Run {
    /** Starts the name of everything this run adds, and is the region of its tax rate. */
    id: string;
    apiKey: string;
    currency: string;
    locationId: number;
    locationName: string;
    stripe: boolean;
    webhook: boolean;
}

/** Everything the tests add starts with this, so that the clean up can find it. */
export const prefix = 'E2E';

/**
 * Orders go to Antarctica, and to a region named after the run, so that the
 * store's own delivery and tax rates don't change what the tests expect.
 */
export const country = 'AQ';

export const rates = { shipping: 700, taxPercent: 10, discountPercent: 10 };

export function readRun(): Run {
    return JSON.parse(readFileSync(files.run, 'utf8')) as Run;
}
