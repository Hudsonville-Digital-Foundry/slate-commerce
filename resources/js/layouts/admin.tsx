import { Link, router, usePage } from '@inertiajs/react';
import {
    Activity,
    BookOpen,
    Boxes,
    CalendarDays,
    ChartColumn,
    CircleArrowUp,
    CircleCheck,
    Cog,
    ExternalLink,
    Gift,
    Globe,
    HandCoins,
    Handshake,
    House,
    Images,
    KeyRound,
    Layers,
    LogOut,
    type LucideIcon,
    Mail,
    Megaphone,
    Menu,
    Newspaper,
    Package,
    Printer,
    Puzzle,
    RefreshCw,
    Repeat,
    Settings,
    ShoppingBag,
    Signpost,
    Sparkles,
    SquareStack,
    Star,
    Store,
    TicketPercent,
    Upload,
    UserCog,
    Users,
    Wrench,
    X,
} from 'lucide-react';
import { type ReactNode, useEffect, useState } from 'react';

import { Notice } from '@/components/admin';
import { Select } from '@/components/field';
import { Mark } from '@/components/mark';
import { Button } from '@/components/ui/button';
import { WhatsNew, whatsNewPath } from '@/components/whats-new';
import { isReadOnly, type Permission, ReadOnly, useCan } from '@/lib/access';
import { forget } from '@/lib/check-in';
import { cn } from '@/lib/utils';

type Entry = [path: string, label: string, icon: LucideIcon, needs: Permission | null, desk?: string];

const groups: { name: string; entries: Entry[] }[] = [
    {
        name: 'Store',
        entries: [
            ['/admin', 'Home', House, null],
            ['/admin/reports', 'Reports', ChartColumn, 'reports.view'],
            ['/admin/orders', 'Orders', ShoppingBag, 'orders.view'],
            ['/admin/products', 'Products', Package, 'products.view'],
            ['/admin/singles', 'Singles', SquareStack, 'singles.view', 'singles'],
            ['/admin/collections', 'Collections', Layers, 'products.view'],
            ['/admin/inventory', 'Inventory', Boxes, 'inventory.view'],
            ['/admin/trade-ins', 'Trade-ins', HandCoins, 'tradeins.view', 'trade_ins'],
            ['/admin/consignments', 'Consignment', Handshake, 'consignment.view', 'consignment'],
            ['/admin/repairs', 'Repairs', Wrench, 'repairs.view', 'repairs'],
            ['/admin/parts', 'Parts', Cog, 'repairs.view', 'repairs'],
            ['/admin/guides', 'Repair guides', BookOpen, 'repairs.view', 'repairs'],
            ['/admin/prints', 'Prints', Printer, 'prints.view', 'prints'],
            ['/admin/rewards', 'Rewards', Gift, 'rewards.view', 'rewards'],
            ['/admin/subscriptions', 'Subscriptions', Repeat, 'subscriptions.view', 'subscriptions'],
            ['/admin/events', 'Events', CalendarDays, 'events.view', 'events'],
            ['/admin/customers', 'Customers', Users, 'customers.view'],
            ['/admin/wholesale', 'Wholesale', Store, 'wholesale.view', 'wholesale'],
            ['/admin/reviews', 'Reviews', Star, 'reviews.view'],
            ['/admin/discounts', 'Discounts', TicketPercent, 'discounts.view'],
            ['/admin/marketing', 'Marketing', Megaphone, 'marketing.view'],
            ['/admin/website', 'Website', Newspaper, 'website.manage'],
        ],
    },
    {
        name: 'Setup',
        entries: [
            ['/admin/settings', 'Settings', Settings, 'settings.manage'],
            ['/admin/import', 'Import', Upload, 'imports.run'],
            ['/admin/sync', 'Sync', RefreshCw, 'sync.view'],
            ['/admin/redirects', 'Redirects', Signpost, 'website.manage'],
            ['/admin/modules', 'Modules', Puzzle, 'modules.manage'],
            ['/admin/email', 'Email', Mail, 'email.manage'],
            ['/admin/site', 'Site', Globe, 'site.publish'],
            ['/admin/storage', 'Image storage', Images, 'modules.manage'],
            ['/admin/integrations', 'API and webhooks', KeyRound, 'api.manage'],
            ['/admin/stores', 'Stores', Store, 'stores.manage'],
            ['/admin/staff', 'Staff', UserCog, 'staff.manage'],
            ['/admin/monitor', 'System monitor', Activity, 'monitor.view'],
            ['/admin/updates', 'Updates', CircleArrowUp, 'system.manage'],
        ],
    },
];

// These parts of the admin are about one store at a time.
const perStore: Permission[] = [
    'discounts.view',
    'marketing.view',
    'website.manage',
    'settings.manage',
    'site.publish',
    'wholesale.view',
    'rewards.manage',
];

export function AdminLayout({ children }: { children: ReactNode }) {
    const { props, url, flash } = usePage();
    const can = useCan();
    const path = (url.split('?')[0] ?? '').replace(/(.)\/$/, '$1');
    const readOnly = isReadOnly(path, can);
    const [open, setOpen] = useState(false);
    const [dismissed, setDismissed] = useState<unknown>(null);

    useEffect(() => setOpen(false), [url]);

    // Another tab may have changed the store since, and this page's forms are
    // still about the one that it shows.
    const managed = props.store.id;
    useEffect(
        () =>
            router.on('before', ({ detail: { visit } }) => {
                if (visit.method === 'get') {
                    return;
                }
                if (readOnly && !['/admin/logout', whatsNewPath].includes(visit.url.pathname)) {
                    return false;
                }
                visit.headers['X-Store'] = String(managed);
            }),
        [managed, readOnly],
    );

    return (
        <div className="min-h-screen md:grid md:grid-cols-[240px_1fr]">
            <a
                href="#content"
                className="sr-only z-50 rounded-md bg-primary px-3 py-2 text-sm text-primary-foreground focus:not-sr-only focus:fixed focus:top-2 focus:left-2"
            >
                Skip to the page
            </a>
            <aside className="sticky top-0 z-20 flex flex-col border-b bg-background md:h-screen md:border-r md:border-b-0">
                <div className="flex items-center gap-2.5 px-4 py-3 md:py-4">
                    <Mark />
                    <p className="min-w-0 flex-1 truncate font-semibold tracking-tight">{props.store.name}</p>
                    <Button
                        variant="ghost"
                        size="icon-sm"
                        className="md:hidden"
                        aria-expanded={open}
                        aria-controls="admin-menu"
                        aria-label={open ? 'Close the menu' : 'Open the menu'}
                        onClick={() => setOpen(!open)}
                    >
                        {open ? <X /> : <Menu />}
                    </Button>
                </div>
                <div
                    id="admin-menu"
                    className={cn(
                        'flex-1 flex-col overflow-y-auto border-t px-3 pb-3 md:flex md:border-t-0',
                        open ? 'flex max-h-[calc(100vh-3.5rem)]' : 'hidden',
                    )}
                >
                    {perStore.some((permission) => can(permission)) && <StoreSwitcher path={path} />}
                    <nav aria-label="Admin" className="flex-1">
                        {groups.map(({ name, entries }) => {
                            const allowed = entries.filter(
                                ([, , , needs, desk]) =>
                                    (!needs || can(needs)) && (!desk || props.desks?.includes(desk)),
                            );

                            if (allowed.length === 0) {
                                return null;
                            }

                            return (
                                <div key={name} className="mt-4 first:mt-2">
                                    <p className="px-2 pb-1 text-xs font-medium text-muted-foreground">{name}</p>
                                    <ul className="grid gap-0.5">
                                        {allowed.map(([to, label, Icon]) => {
                                            const active =
                                                to === '/admin'
                                                    ? path === to
                                                    : path.startsWith(to) ||
                                                      (to === '/admin/reports' && path.startsWith('/admin/dashboards'));

                                            return (
                                                <li key={to}>
                                                    <Link
                                                        href={to}
                                                        aria-current={active ? 'page' : undefined}
                                                        className={cn(
                                                            'relative flex items-center gap-2.5 rounded-md px-2 py-1.5 text-sm text-muted-foreground transition-colors outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring',
                                                            active &&
                                                                'bg-accent font-medium text-foreground before:absolute before:inset-y-1.5 before:-left-3 before:w-1 before:rounded-r before:bg-brand-strong hover:bg-accent',
                                                        )}
                                                    >
                                                        <Icon className="size-4" aria-hidden />
                                                        {label}
                                                    </Link>
                                                </li>
                                            );
                                        })}
                                    </ul>
                                </div>
                            );
                        })}
                    </nav>
                    <a
                        href={props.store.url}
                        target="_blank"
                        rel="noreferrer"
                        className="mt-4 flex items-center gap-2.5 rounded-md px-2 py-1.5 text-sm text-muted-foreground outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
                    >
                        <ExternalLink className="size-4" aria-hidden />
                        View your store
                    </a>
                    <Link
                        href={whatsNewPath}
                        aria-current={path === whatsNewPath ? 'page' : undefined}
                        className="flex items-center gap-2.5 rounded-md px-2 py-1.5 text-sm text-muted-foreground outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring aria-[current=page]:bg-accent aria-[current=page]:font-medium aria-[current=page]:text-foreground"
                    >
                        <Sparkles className="size-4" aria-hidden />
                        What&rsquo;s new
                    </Link>
                    <div className="mt-2 flex items-center gap-1 border-t pt-2">
                        <Link
                            href="/admin/account"
                            aria-current={path === '/admin/account' ? 'page' : undefined}
                            title={`Your account, ${props.auth?.email}`}
                            className="flex min-w-0 flex-1 items-center gap-2.5 rounded-md px-2 py-1.5 outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring aria-[current=page]:bg-accent"
                        >
                            <span
                                aria-hidden
                                className="grid size-8 shrink-0 place-items-center rounded-full bg-accent text-xs font-semibold"
                            >
                                {initials(props.auth?.name ?? '')}
                            </span>
                            <div className="min-w-0 flex-1 text-sm leading-tight">
                                <p className="truncate font-medium">{props.auth?.name}</p>
                                <p className="text-xs text-muted-foreground">{props.auth?.role}</p>
                            </div>
                        </Link>
                        <Button
                            variant="ghost"
                            size="icon-sm"
                            aria-label="Sign out"
                            title="Sign out"
                            onClick={() => {
                                forget();
                                router.post('/admin/logout');
                            }}
                        >
                            <LogOut />
                        </Button>
                    </div>
                </div>
            </aside>
            <main id="content" className="mx-auto w-full max-w-6xl min-w-0 space-y-6 p-4 pb-16 md:p-8 md:pb-16">
                {flash.success && dismissed !== flash && (
                    <Flash message={flash.success} secret={flash.secret} dismiss={() => setDismissed(flash)} />
                )}
                {props.paused && path !== '/admin/pause' && (
                    <Notice>
                        This copy of your store is paused. It doesn't sync, send emails or texts, publish posts, or take
                        payments.{' '}
                        {can('system.manage') ? (
                            <Link href="/admin/pause">Switch everything on</Link>
                        ) : (
                            'The owner can switch everything on.'
                        )}
                    </Notice>
                )}
                {readOnly && (
                    <Notice tone="info">You can look around here, but your role can&apos;t change anything.</Notice>
                )}
                <ReadOnly value={readOnly}>
                    <div className={cn('space-y-6', readOnly && 'read-only')}>{children}</div>
                </ReadOnly>
            </main>
            <WhatsNew />
        </div>
    );
}

/** Chooses the store whose settings, discounts and pages the admin shows. */
function StoreSwitcher({ path }: { path: string }) {
    const { store, stores = [] } = usePage().props;

    if (stores.length < 2) {
        return null;
    }

    // What a deeper page shows may belong to the store that is left...
    const section = path.split('/').slice(0, 3).join('/');

    return (
        <Select
            aria-label="Store you're working on"
            className="mt-3 mb-3 w-full shrink-0 md:mt-0.5"
            value={String(store.id)}
            options={stores.map(({ id, name }) => [String(id), name])}
            onChange={(event) => router.get(section, { store: event.target.value })}
        />
    );
}

function Flash({ message, secret, dismiss }: { message: string; secret?: string; dismiss: () => void }) {
    return (
        <div role="status" className="flex items-start gap-3 rounded-lg border bg-card px-4 py-3 text-sm shadow-sm">
            <CircleCheck className="mt-0.5 size-4 shrink-0 text-brand-strong" aria-hidden />
            <div className="min-w-0 flex-1">
                {message}
                {secret && (
                    <code className="mt-2 block rounded bg-muted p-2 font-mono text-sm break-all">{secret}</code>
                )}
            </div>
            {!secret && (
                <button
                    type="button"
                    aria-label="Dismiss"
                    className="rounded text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
                    onClick={dismiss}
                >
                    <X className="size-4" aria-hidden />
                </button>
            )}
        </div>
    );
}

function initials(name: string) {
    const words = name.trim().split(/\s+/);

    return ((words[0]?.[0] ?? '') + (words.length > 1 ? (words.at(-1)?.[0] ?? '') : '')).toUpperCase();
}
