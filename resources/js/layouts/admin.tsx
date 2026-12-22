import { Link, router, usePage } from '@inertiajs/react';
import {
    Boxes,
    Globe,
    House,
    KeyRound,
    Layers,
    LogOut,
    type LucideIcon,
    Package,
    Puzzle,
    RefreshCw,
    Settings,
    ShoppingBag,
    TicketPercent,
    Upload,
    UserCog,
    Users,
} from 'lucide-react';
import type { ReactNode } from 'react';

import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';

type Entry = [path: string, label: string, icon: LucideIcon];

const everyone: Entry[] = [
    ['/admin', 'Home', House],
    ['/admin/orders', 'Orders', ShoppingBag],
    ['/admin/inventory', 'Inventory', Boxes],
];
const managers: Entry[] = [
    ['/admin/products', 'Products', Package],
    ['/admin/collections', 'Collections', Layers],
    ['/admin/customers', 'Customers', Users],
    ['/admin/discounts', 'Discounts', TicketPercent],
    ['/admin/import', 'Import', Upload],
    ['/admin/sync', 'Sync', RefreshCw],
    ['/admin/settings', 'Settings', Settings],
];
const owners: Entry[] = [
    ['/admin/modules', 'Modules', Puzzle],
    ['/admin/site', 'Site', Globe],
    ['/admin/integrations', 'API and webhooks', KeyRound],
    ['/admin/staff', 'Staff', UserCog],
];

export function AdminLayout({ children }: { children: ReactNode }) {
    const { props, url, flash } = usePage();
    const role = props.auth?.role;
    const entries = [
        ...everyone,
        ...(role === 'owner' || role === 'manager' ? managers : []),
        ...(role === 'owner' ? owners : []),
    ];
    const path = url.split('?')[0] ?? '';

    return (
        <div className="min-h-screen bg-muted/40 md:grid md:grid-cols-[220px_1fr]">
            <aside className="flex flex-col border-b bg-background p-3 md:sticky md:top-0 md:h-screen md:border-r md:border-b-0">
                <p className="truncate px-2 py-2 font-semibold">{props.store.name}</p>
                <nav aria-label="Admin" className="flex gap-1 overflow-x-auto md:flex-1 md:flex-col md:overflow-y-auto">
                    {entries.map(([to, label, Icon]) => {
                        const active = to === '/admin' ? path === to : path.startsWith(to);

                        return (
                            <Link
                                key={to}
                                href={to}
                                aria-current={active ? 'page' : undefined}
                                className={cn(
                                    'flex shrink-0 items-center gap-2 rounded-md px-2 py-1.5 text-sm text-muted-foreground hover:bg-accent hover:text-foreground',
                                    active && 'bg-accent font-medium text-foreground',
                                )}
                            >
                                <Icon className="size-4" aria-hidden />
                                {label}
                            </Link>
                        );
                    })}
                </nav>
                <div className="hidden items-center justify-between gap-2 border-t pt-3 pl-2 text-sm md:flex">
                    <span className="truncate" title={props.auth?.email}>
                        {props.auth?.name}
                    </span>
                    <SignOut />
                </div>
            </aside>
            <main className="mx-auto w-full max-w-6xl min-w-0 space-y-6 p-4 md:p-8">
                {flash.success && (
                    <div role="status" className="rounded-md border bg-background px-4 py-3 text-sm">
                        {flash.success}
                        {flash.secret && (
                            <code className="mt-2 block rounded bg-muted p-2 font-mono text-sm break-all">
                                {flash.secret}
                            </code>
                        )}
                    </div>
                )}
                {children}
                <div className="md:hidden">
                    <SignOut />
                </div>
            </main>
        </div>
    );
}

function SignOut() {
    return (
        <Button variant="ghost" size="icon-sm" aria-label="Sign out" onClick={() => router.post('/admin/logout')}>
            <LogOut />
        </Button>
    );
}
