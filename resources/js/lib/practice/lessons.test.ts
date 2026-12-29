import { describe, expect, test } from 'vite-plus/test';

import type { Can, Permission } from '@/lib/access';
import { groups } from '@/lib/menu';
import { areas, lessonsFor } from '@/lib/practice/lessons';
import { fromPractice, isPractice, toPractice } from '@/lib/practice/paths';

const allow =
    (...granted: Permission[]): Can =>
    (...needed) =>
        needed.every((permission) => granted.includes(permission));

describe('the lessons', () => {
    test('say something about every part of the menu', () => {
        const labels = groups.flatMap((group) => group.areas.map(({ label }) => label));

        expect(labels.filter((label) => label !== 'Home' && !areas[label])).toEqual([]);
    });

    test('fit what someone may do, and the modules that are on', () => {
        const can = allow('orders.view', 'orders.send', 'tradeins.view', 'tradeins.take');
        const ids = (desks: string[]) => lessonsFor({ can, desks }).map(({ id }) => id);

        expect(ids([])).toEqual(['look-around', 'send-order']);
        expect(ids(['trade_ins'])).toEqual(['look-around', 'send-order', 'take-trade-in']);
    });
});

test.each(['/admin', '/admin/orders', '/admin/orders/9000000001?tab=a'])('%s has its place in practice', (url) => {
    expect(isPractice(url)).toBe(false);
    expect(isPractice(toPractice(url))).toBe(true);
    expect(fromPractice(toPractice(url))).toBe(url);
});
