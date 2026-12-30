import type { Order, Repair, Subscription } from '@slate-commerce/storefront';
import { expect, test } from 'vitest';

import { stateOfOrder, tasksOf } from '@/lib/account';

const order = {
    number: '1001',
    status: 'open',
    payment_status: 'paid',
    fulfillment_status: 'partial',
    due_at: null,
    url: '/o',
} as Order;

test('an order says what matters most about it', () => {
    expect(stateOfOrder(order)).toBe('Partly sent');
    expect(stateOfOrder({ ...order, payment_status: 'refunded' })).toBe('Refunded');
    expect(stateOfOrder({ ...order, payment_status: 'pending', due_at: '2027-01-08T12:00:00Z' })).toMatch(/^Pay by /);
    expect(stateOfOrder({ ...order, status: 'canceled', payment_status: 'refunded' })).toBe('Canceled');
});

test('only what waits for the customer is a task', () => {
    const repair = { device: 'console', url: '/r' } as Repair;
    const subscription = { needs_card: true, url: '/s' } as Subscription;

    expect(tasksOf([order], [{ ...repair, status: 'working' }], [{ ...subscription, needs_card: false }])).toEqual([]);
    expect(
        tasksOf(
            [{ ...order, due_at: '2027-01-08T12:00:00Z' }],
            [
                { ...repair, status: 'estimated' },
                { ...repair, status: 'ready' },
            ],
            [subscription],
        ).map(({ action }) => action),
    ).toEqual(['See the price', 'See the repair', 'Use another card', 'Pay for it']);
});
