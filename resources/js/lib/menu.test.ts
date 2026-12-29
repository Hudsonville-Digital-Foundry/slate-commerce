import { describe, expect, test } from 'vite-plus/test';

import type { Can, Permission } from '@/lib/access';
import { barAreas, entryOf, groups, locate, openTabs } from '@/lib/menu';

const areas = groups.flatMap((group) => group.areas);
const allow =
    (...granted: Permission[]): Can =>
    (...needed) =>
        needed.every((permission) => granted.includes(permission));

describe('the menu', () => {
    test.each([
        ['/admin', 'Home', '/admin'],
        ['/admin/products/12', 'Products', '/admin/products'],
        ['/admin/inventory?search=mug', 'Products', '/admin/inventory'],
        ['/admin/dashboards/3', 'Reports', '/admin/reports'],
        ['/admin/print-files', 'Prints', '/admin/prints'],
        ['/admin/marketing', 'Marketing', '/admin/marketing'],
        ['/admin/marketing/campaigns/4', 'Marketing', '/admin/marketing/campaigns'],
        ['/admin/website?kind=post', 'Website', '/admin/website'],
        ['/admin/website?kind=page&search=a', 'Website', '/admin/website?kind=page'],
        ['/admin/website/settings', 'Website', '/admin/website/settings'],
        ['/admin/site/', 'Website', '/admin/site'],
        ['/admin/settings/taxes', 'Settings', '/admin/settings/taxes'],
    ])('finds %s', (url, area, tab) => {
        const here = locate(url);

        expect([here?.area.label, here?.tab.to]).toEqual([area, tab]);
    });

    test('has no place for pages of its own', () => {
        expect(locate('/admin/account')).toBeNull();
        expect(locate('/admin/sites')).toBeNull();
    });

    test('puts what someone can open in the bar of a phone', () => {
        const labels = (can: Can, desks?: string[]) =>
            barAreas(can, desks).map((area) => entryOf(area, can, desks)?.label);

        expect(labels(() => true)).toEqual(['Home', 'Orders', 'Products', 'Customers']);
        expect(labels(allow('repairs.view', 'inventory.view'), ['repairs'])).toEqual(['Home', 'Inventory', 'Repairs']);
        expect(labels(allow('repairs.view'))).toEqual(['Home']);
    });

    test('lists each page once', () => {
        const pages = areas.flatMap((area) => area.tabs.map((tab) => tab.to));

        expect(new Set(pages).size).toBe(pages.length);
    });

    test('names the only page that someone can open', () => {
        const [products, website, marketing] = ['Products', 'Website', 'Marketing'].map((label) =>
            areas.find((area) => area.label === label)!,
        );

        expect(entryOf(products!, allow('inventory.view'))).toEqual({ to: '/admin/inventory', label: 'Inventory' });
        expect(entryOf(website!, allow('site.publish'))).toEqual({ to: '/admin/site', label: 'Site files' });
        expect(entryOf(marketing!, allow('marketing.view'))?.label).toBe('Marketing');
        expect(entryOf(website!, allow())).toBeUndefined();
    });

    test('leaves out what belongs to a module that is off', () => {
        const website = areas.find((area) => area.label === 'Website')!;
        const labels = (...desks: string[]) =>
            openTabs(website, allow('website.manage'), desks).map((tab) => tab.label);

        expect(labels()).not.toContain('Events');
        expect(labels('events')).toContain('Events');
    });
});
