import { usePage } from '@inertiajs/react';
import { createContext } from 'react';

/** The permissions in access/permissions.go. */
export type Permission =
    | 'sales.view'
    | 'costs.view'
    | 'reports.view'
    | 'reports.manage'
    | 'orders.view'
    | 'orders.send'
    | 'orders.create'
    | 'orders.refund'
    | 'products.view'
    | 'products.edit'
    | 'inventory.view'
    | 'inventory.count'
    | 'singles.view'
    | 'singles.manage'
    | 'discounts.view'
    | 'discounts.manage'
    | 'reviews.view'
    | 'reviews.manage'
    | 'customers.view'
    | 'customers.edit'
    | 'credit.change'
    | 'subscriptions.view'
    | 'subscriptions.manage'
    | 'wholesale.view'
    | 'wholesale.manage'
    | 'rewards.view'
    | 'rewards.use'
    | 'rewards.manage'
    | 'tradeins.view'
    | 'tradeins.take'
    | 'tradeins.manage'
    | 'consignment.view'
    | 'consignment.take'
    | 'consignment.manage'
    | 'repairs.view'
    | 'repairs.work'
    | 'repairs.manage'
    | 'prints.view'
    | 'prints.work'
    | 'prints.manage'
    | 'events.view'
    | 'events.work'
    | 'events.manage'
    | 'marketing.view'
    | 'marketing.manage'
    | 'website.manage'
    | 'settings.manage'
    | 'imports.run'
    | 'sync.view'
    | 'sync.follow'
    | 'sync.setup'
    | 'modules.manage'
    | 'email.manage'
    | 'site.publish'
    | 'api.manage'
    | 'assistants.connect'
    | 'stores.manage'
    | 'staff.manage'
    | 'monitor.view'
    | 'system.manage';

export type Can = (...permissions: Permission[]) => boolean;

/** Tells whether whoever is signed in has every one of the permissions. */
export function useCan(): Can {
    const granted = usePage().props.auth?.can ?? [];

    return (...permissions) => permissions.every((permission) => granted.includes(permission));
}

/** Whether someone can see the page but change nothing on it. */
export const ReadOnly = createContext(false);

// What lets someone change something in a part of the admin that others can only look at.
const changes: [prefix: string, permissions: Permission[]][] = [
    ['/admin/orders', ['orders.send', 'orders.create', 'orders.refund', 'prints.work']],
    ['/admin/products', ['products.edit']],
    ['/admin/collections', ['products.edit']],
    ['/admin/inventory', ['inventory.count']],
    ['/admin/singles', ['singles.manage']],
    ['/admin/discounts', ['discounts.manage']],
    ['/admin/reviews', ['reviews.manage']],
    ['/admin/customers', ['customers.edit', 'credit.change']],
    ['/admin/subscription', ['subscriptions.manage']],
    ['/admin/wholesale', ['wholesale.manage']],
    ['/admin/rewards', ['rewards.use', 'rewards.manage']],
    ['/admin/trade-ins', ['tradeins.take', 'tradeins.manage']],
    ['/admin/consignments', ['consignment.take', 'consignment.manage']],
    ['/admin/repairs', ['repairs.work']],
    ['/admin/parts', ['repairs.work']],
    ['/admin/guides', ['repairs.work']],
    ['/admin/prints', ['prints.work', 'prints.manage']],
    ['/admin/events', ['events.work', 'events.manage']],
    ['/admin/marketing', ['marketing.manage']],
    ['/admin/sync', ['sync.follow', 'sync.setup']],
];

export function isReadOnly(path: string, can: Can) {
    const area = changes.find(([prefix]) => path.startsWith(prefix));

    return area !== undefined && !area[1].some((permission) => can(permission));
}
