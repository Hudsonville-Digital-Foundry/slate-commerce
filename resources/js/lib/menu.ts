import { usePage } from '@inertiajs/react';
import {
    CalendarDays,
    ChartColumn,
    Gift,
    HandCoins,
    Handshake,
    House,
    type LucideIcon,
    Megaphone,
    Newspaper,
    Package,
    Printer,
    Puzzle,
    RefreshCw,
    Repeat,
    Server,
    Settings,
    ShoppingBag,
    SquareStack,
    Store,
    TicketPercent,
    Upload,
    UserCog,
    Users,
    Wrench,
} from 'lucide-react';

import { type Can, type Permission, useCan } from '@/lib/access';
import { fromPractice } from '@/lib/practice/paths';

export interface Tab {
    to: string;
    label: string;
    needs: Permission | null;
    /** The module that has to be on. */
    desk?: string;
    /** Other addresses that belong to it. */
    also?: string[];
}

export interface Area {
    label: string;
    icon: LucideIcon;
    tabs: Tab[];
}

function page(
    to: string,
    label: string,
    icon: LucideIcon,
    needs: Permission | null,
    more: Pick<Tab, 'desk' | 'also'> = {},
): Area {
    return { label, icon, tabs: [{ to, label, needs, ...more }] };
}

/** The menu. An area with several pages shows them as tabs below its title. */
export const groups: { name: string; areas: Area[] }[] = [
    {
        name: 'Store',
        areas: [
            page('/admin', 'Home', House, null),
            page('/admin/reports', 'Reports', ChartColumn, 'reports.view', { also: ['/admin/dashboards'] }),
            page('/admin/orders', 'Orders', ShoppingBag, 'orders.view'),
            {
                label: 'Products',
                icon: Package,
                tabs: [
                    { to: '/admin/products', label: 'Products', needs: 'products.view' },
                    { to: '/admin/collections', label: 'Collections', needs: 'products.view' },
                    { to: '/admin/inventory', label: 'Inventory', needs: 'inventory.view' },
                    { to: '/admin/reviews', label: 'Reviews', needs: 'reviews.view' },
                ],
            },
            page('/admin/singles', 'Singles', SquareStack, 'singles.view', { desk: 'singles' }),
            page('/admin/trade-ins', 'Trade-ins', HandCoins, 'tradeins.view', { desk: 'trade_ins' }),
            page('/admin/consignments', 'Consignment', Handshake, 'consignment.view', {
                desk: 'consignment',
                also: ['/admin/consignors'],
            }),
            {
                label: 'Repairs',
                icon: Wrench,
                tabs: [
                    { to: '/admin/repairs', label: 'Repairs', needs: 'repairs.view', desk: 'repairs' },
                    { to: '/admin/parts', label: 'Parts', needs: 'repairs.view', desk: 'repairs' },
                    { to: '/admin/guides', label: 'Repair guides', needs: 'repairs.view', desk: 'repairs' },
                ],
            },
            page('/admin/prints', 'Prints', Printer, 'prints.view', { desk: 'prints', also: ['/admin/print-files'] }),
            page('/admin/rewards', 'Rewards', Gift, 'rewards.view', { desk: 'rewards' }),
            page('/admin/subscriptions', 'Subscriptions', Repeat, 'subscriptions.view', {
                desk: 'subscriptions',
                also: ['/admin/subscription-plans'],
            }),
            page('/admin/events', 'Events', CalendarDays, 'events.view', { desk: 'events' }),
            page('/admin/customers', 'Customers', Users, 'customers.view'),
            page('/admin/wholesale', 'Wholesale', Store, 'wholesale.view', { desk: 'wholesale' }),
            page('/admin/discounts', 'Discounts', TicketPercent, 'discounts.view'),
            {
                label: 'Marketing',
                icon: Megaphone,
                tabs: [
                    { to: '/admin/marketing', label: 'Overview', needs: 'marketing.view' },
                    { to: '/admin/marketing/campaigns', label: 'Campaigns', needs: 'marketing.view' },
                    { to: '/admin/marketing/segments', label: 'Segments', needs: 'marketing.view' },
                    { to: '/admin/marketing/texts', label: 'Text messages', needs: 'marketing.view' },
                    { to: '/admin/marketing/social', label: 'Social media', needs: 'marketing.view' },
                    { to: '/admin/marketing/settings', label: 'Settings', needs: 'marketing.view' },
                ],
            },
            {
                label: 'Website',
                icon: Newspaper,
                tabs: [
                    { to: '/admin/website', label: 'Blog posts', needs: 'website.manage' },
                    { to: '/admin/website?kind=page', label: 'Pages', needs: 'website.manage' },
                    { to: '/admin/website?kind=event', label: 'Events', needs: 'website.manage', desk: 'events' },
                    { to: '/admin/website?kind=guide', label: 'Guides', needs: 'website.manage', desk: 'repairs' },
                    { to: '/admin/redirects', label: 'Redirects', needs: 'website.manage' },
                    { to: '/admin/site', label: 'Site files', needs: 'site.publish' },
                    { to: '/admin/website/branding', label: 'Branding', needs: 'website.manage' },
                    { to: '/admin/website/emails', label: 'Emails', needs: 'website.manage' },
                    { to: '/admin/website/settings', label: 'Settings', needs: 'website.manage' },
                ],
            },
        ],
    },
    {
        name: 'Setup',
        areas: [
            {
                label: 'Settings',
                icon: Settings,
                tabs: [
                    { to: '/admin/settings', label: 'Delivery', needs: 'settings.manage' },
                    { to: '/admin/settings/taxes', label: 'Tax', needs: 'settings.manage' },
                    { to: '/admin/settings/locations', label: 'Locations', needs: 'settings.manage' },
                    { to: '/admin/email', label: 'Email', needs: 'email.manage' },
                    { to: '/admin/stores', label: 'Stores', needs: 'stores.manage' },
                ],
            },
            page('/admin/modules', 'Modules', Puzzle, 'modules.manage'),
            {
                label: 'Sync',
                icon: RefreshCw,
                tabs: [
                    { to: '/admin/sync', label: 'Overview', needs: 'sync.view' },
                    { to: '/admin/sync/products', label: 'Products', needs: 'sync.view' },
                    { to: '/admin/sync/selling', label: "Where it's sold", needs: 'sync.view' },
                    { to: '/admin/sync/matches', label: 'Matches', needs: 'sync.view' },
                    { to: '/admin/sync/comparison', label: 'Comparison', needs: 'sync.view' },
                    { to: '/admin/sync/jobs', label: 'Jobs', needs: 'sync.view' },
                    { to: '/admin/sync/rules', label: 'Rules', needs: 'sync.setup' },
                ],
            },
            page('/admin/import', 'Import', Upload, 'imports.run'),
            {
                label: 'Staff',
                icon: UserCog,
                tabs: [
                    { to: '/admin/staff', label: 'People', needs: 'staff.manage' },
                    { to: '/admin/staff/roles', label: 'Roles', needs: 'staff.manage' },
                ],
            },
            {
                label: 'System',
                icon: Server,
                tabs: [
                    { to: '/admin/updates', label: 'Updates', needs: 'system.manage' },
                    { to: '/admin/backups', label: 'Backups', needs: 'system.manage' },
                    { to: '/admin/monitor', label: 'System monitor', needs: 'monitor.view' },
                    { to: '/admin/storage', label: 'Image storage', needs: 'modules.manage' },
                    { to: '/admin/integrations', label: 'API and webhooks', needs: 'api.manage' },
                    { to: '/admin/assistants', label: 'AI assistants', needs: 'assistants.connect' },
                ],
            },
        ],
    },
];

const areas = groups.flatMap((group) => group.areas);

function split(url: string): [path: string, kind: string | null] {
    const [path = '', query = ''] = fromPractice(url).split('?');

    return [path.replace(/(.)\/$/, '$1'), new URLSearchParams(query).get('kind')];
}

/** How much of the address belongs to the tab, so that the closest one wins. */
function closeness({ to, also = [] }: Tab, url: string) {
    const [path, kind] = split(url);
    const [own, ownKind] = split(to);
    const roots = [own, ...also].filter((root) => path === root || (root !== '/admin' && path.startsWith(`${root}/`)));

    if (roots.length === 0 || (ownKind && ownKind !== kind)) {
        return 0;
    }

    return Math.max(...roots.map((root) => root.length)) + (ownKind ? 1 : 0);
}

/** Finds which part of the admin an address is in. */
export function locate(url: string): { area: Area; tab: Tab } | null {
    let best = 0;
    let found: { area: Area; tab: Tab } | null = null;

    for (const area of areas) {
        for (const tab of area.tabs) {
            const close = closeness(tab, url);

            if (close > best) {
                [best, found] = [close, { area, tab }];
            }
        }
    }

    return found;
}

/** The pages of an area that someone can open. */
export function openTabs(area: Area, can: Can, desks: string[] = []) {
    return area.tabs.filter(({ needs, desk }) => (!needs || can(needs)) && (!desk || desks.includes(desk)));
}

/** What the menu shows of an area. With a single page left, that page's own name says more. */
export function entryOf(area: Area, can: Can, desks?: string[]) {
    const [first, ...others] = openTabs(area, can, desks);

    return first && { to: first.to, label: others.length > 0 ? area.label : nameOf(area, first) };
}

// "Overview" or "Settings" means nothing outside its area...
function nameOf(area: Area, tab: Tab) {
    return ['Overview', 'People', 'Settings'].includes(tab.label) ? area.label : tab.label;
}

// What people reach for while they walk around the shop. The first four that someone can open are in the bar.
const handy = [
    '/admin',
    '/admin/orders',
    '/admin/products',
    '/admin/customers',
    '/admin/repairs',
    '/admin/trade-ins',
    '/admin/singles',
    '/admin/events',
    '/admin/prints',
    '/admin/reports',
];

/** The areas in the bar at the bottom of a phone, next to the button for the whole menu. */
export function barAreas(can: Can, desks?: string[]) {
    return handy
        .flatMap((to) => areas.filter((area) => area.tabs[0]?.to === to && entryOf(area, can, desks)))
        .slice(0, 4);
}

/** The tabs of the page that is open, or none when it has no others next to it. */
export function useTabs() {
    const { url, props } = usePage();
    const can = useCan();
    const here = locate(url);
    const tabs = here ? openTabs(here.area, can, props.desks) : [];

    return here && tabs.length > 1 ? { name: here.area.label, tabs, current: here.tab.to } : null;
}
