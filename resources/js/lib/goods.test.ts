import { expect, test } from 'vitest';

import { describeLimits, type Goods } from '@/lib/goods';

const money = (amount: number) => `$${amount / 100}`;
const tag = (name: string): Goods => ({ kind: 'tag', tag: name, name });

test('says what something is good for', () => {
    const none = { applies_to: [], highest_price: 0, most_off: 0 };

    expect(describeLimits(none, money)).toBe('');
    expect(describeLimits({ ...none, highest_price: 2000 }, money)).toBe('For items up to $20 each');
    expect(describeLimits({ applies_to: [tag('Boosters')], highest_price: 500, most_off: 1000 }, money)).toBe(
        'For Boosters, up to $5 each, $10 off at most',
    );
    expect(describeLimits({ ...none, applies_to: ['A', 'B', 'C', 'D', 'E'].map(tag) }, money)).toBe(
        'For A, B, C, or 2 more',
    );
    expect(describeLimits({ ...none, applies_to: [{ kind: 'product', id: 1 }] }, money)).toBe('For a deleted product');
});
