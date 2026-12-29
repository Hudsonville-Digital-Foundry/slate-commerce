import { Link, router, usePage } from '@inertiajs/react';
import {
    ArrowRight,
    Banknote,
    Boxes,
    Check,
    type LucideIcon,
    PackageCheck,
    ShoppingBag,
    TrendingUp,
} from 'lucide-react';

import { Empty, Notice, PageHeader } from '@/components/admin';
import { Select } from '@/components/field';
import { OrdersTable } from '@/components/orders-table';
import { Button } from '@/components/ui/button';
import { Card, CardAction, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useCan } from '@/lib/access';
import { useMoney } from '@/lib/money';
import { cn } from '@/lib/utils';
import type { Order } from '@/types';

interface Setup {
    products: boolean;
    delivery: boolean;
    payments: boolean;
    site: boolean;
}

interface Props {
    summary: {
        sales: number;
        orders: number;
        unfulfilled: number;
        overdue: number;
        attention: number;
        low_stock: number;
        products: number;
        problems: number;
        reviews: number;
        applications: number;
    };
    filters: { store_id: number };
    recent: Order[];
    setup?: Setup;
    test_payments?: string[];
    test_tax?: string;
    /** A version of Slate that isn't installed yet. Only owners get to know. */
    newer?: { tag_name: string } | null;
}

export default function Dashboard({
    summary,
    filters,
    recent,
    setup,
    test_payments: testPayments = [],
    test_tax: testTax,
    newer,
}: Props) {
    const { money } = useMoney();
    const { store, stores = [] } = usePage().props;
    const can = useCan();
    const several = stores.length > 1;
    const shown = several ? (stores.find(({ id }) => id === filters.store_id)?.name ?? 'your stores') : store.name;

    return (
        <>
            <PageHeader
                title="Home"
                description={`Here's how ${shown} ${shown === 'your stores' ? 'are' : 'is'} doing.`}
            >
                {several && (
                    <Select
                        aria-label="Store"
                        value={String(filters.store_id || '')}
                        options={[
                            ['', 'All stores'],
                            ...stores.map(({ id, name }): [string, string] => [String(id), name]),
                        ]}
                        onChange={({ target }) => router.get('/admin', target.value ? { store_id: target.value } : {})}
                    />
                )}
            </PageHeader>
            {testPayments.length > 0 && (
                <Notice tone="danger">
                    {testPayments.join(' and ')} is in test mode. Shoppers can place orders without paying, so
                    don&rsquo;t send them anything.
                </Notice>
            )}
            {testTax && (
                <Notice tone="danger">
                    {testTax} has a test key. The tax it works out may be wrong, and your sales aren&rsquo;t in your tax
                    reports.
                </Notice>
            )}
            {summary.attention > 0 && (
                <Notice tone="danger">
                    {summary.attention} {summary.attention === 1 ? 'order needs' : 'orders need'} someone to look at
                    them.
                </Notice>
            )}
            {summary.overdue > 0 && (
                <Notice>
                    {summary.overdue} {summary.overdue === 1 ? 'order' : 'orders'} should have been paid by now.{' '}
                    <Link
                        href={`/admin/orders?payment=overdue${filters.store_id ? `&store_id=${filters.store_id}` : ''}`}
                    >
                        See who owes you
                    </Link>
                </Notice>
            )}
            {summary.problems > 0 && (
                <Notice>
                    {summary.problems}{' '}
                    {summary.problems === 1 ? 'connection problem needs' : 'connection problems need'} attention. See{' '}
                    <Link href="/admin/modules">modules</Link> and <Link href="/admin/integrations">webhooks</Link>.
                </Notice>
            )}
            {summary.reviews > 0 && (
                <Notice tone="info">
                    {summary.reviews} {summary.reviews === 1 ? 'review is' : 'reviews are'} waiting for you.{' '}
                    <Link href="/admin/reviews?status=pending">Read and publish</Link>
                </Notice>
            )}
            {summary.applications > 0 && (
                <Notice tone="info">
                    {summary.applications} {summary.applications === 1 ? 'business wants' : 'businesses want'} to buy
                    wholesale. <Link href="/admin/wholesale/applications?status=pending">Read and decide</Link>
                </Notice>
            )}
            {newer && (
                <Notice tone="info">
                    Slate {newer.tag_name} is out. <Link href="/admin/updates">See how to install it</Link>
                </Notice>
            )}
            {setup && <GettingStarted setup={setup} />}
            <dl className="grid grid-cols-2 gap-4 lg:grid-cols-4">
                {can('sales.view') && (
                    <>
                        <Figure icon={Banknote} label="Sales" hint="Last 30 days" value={money(summary.sales)} />
                        <Figure icon={TrendingUp} label="Orders" hint="Last 30 days" value={summary.orders} />
                    </>
                )}
                {can('orders.view') && (
                    <Figure
                        icon={PackageCheck}
                        label="Orders to send"
                        hint="Paid, or paid later"
                        value={summary.unfulfilled}
                        href={`/admin/orders?status=open${filters.store_id ? `&store_id=${filters.store_id}` : ''}`}
                    />
                )}
                {can('inventory.view') && (
                    <Figure
                        icon={Boxes}
                        label="Low on stock"
                        hint="Variants with 3 or fewer left"
                        value={summary.low_stock}
                        href="/admin/inventory"
                    />
                )}
            </dl>
            {can('orders.view') && (
                <Card>
                    <CardHeader>
                        <CardTitle>
                            <h2>Latest orders</h2>
                        </CardTitle>
                        {recent.length > 0 && (
                            <CardAction>
                                <Button asChild variant="ghost" size="sm">
                                    <Link href="/admin/orders">
                                        All orders <ArrowRight aria-hidden />
                                    </Link>
                                </Button>
                            </CardAction>
                        )}
                    </CardHeader>
                    <CardContent>
                        {recent.length > 0 ? (
                            <OrdersTable orders={recent} />
                        ) : (
                            <Empty icon={ShoppingBag} title="No orders yet">
                                When a shopper checks out, their order shows up here.
                            </Empty>
                        )}
                    </CardContent>
                </Card>
            )}
        </>
    );
}

function GettingStarted({ setup }: { setup: Setup }) {
    const can = useCan();
    const { store, stores = [] } = usePage().props;
    const several = stores.length > 1;
    const steps: [done: boolean, title: string, about: string, href: string, action: string, mine: boolean][] = [
        [
            setup.products,
            'Add your products',
            'Add them one at a time, or bring them over from Shopify.',
            '/admin/products/create',
            'Add a product',
            can('products.edit'),
        ],
        [
            setup.delivery,
            'Set delivery and tax',
            'Shoppers choose a delivery rate at checkout. Tax is added on top of your prices, unless you choose that they include it.',
            '/admin/settings',
            'Open delivery',
            can('settings.manage'),
        ],
        [
            setup.payments,
            'Take payments',
            'Switch on a payment module so that shoppers can pay. Modules also has extras for your kind of shop.',
            '/admin/modules',
            'Open modules',
            can('modules.manage'),
        ],
        [
            setup.site,
            'Publish your storefront',
            'Deploy a site for shoppers to browse, such as the Astro starter.',
            '/admin/site',
            'Open site files',
            can('site.publish'),
        ],
    ];
    const done = steps.filter(([finished]) => finished).length;

    if (done === steps.length) {
        return null;
    }

    const next = steps.findIndex(([finished]) => !finished);

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>{several ? `Get ${store.name} ready to sell` : 'Get ready to sell'}</h2>
                </CardTitle>
                <p className="text-sm text-muted-foreground">
                    {done} of {steps.length} steps done
                </p>
                <div
                    role="progressbar"
                    aria-label="Setup progress"
                    aria-valuemin={0}
                    aria-valuemax={steps.length}
                    aria-valuenow={done}
                    className="mt-1 h-1.5 overflow-hidden rounded-full bg-muted"
                >
                    <div
                        className="h-full rounded-full bg-brand-strong transition-[width]"
                        style={{ width: `${(done / steps.length) * 100}%` }}
                    />
                </div>
            </CardHeader>
            <CardContent>
                <ol className="grid gap-1">
                    {steps.map(([finished, title, about, href, action, mine], index) => (
                        <li
                            key={title}
                            className={cn(
                                'flex flex-wrap items-center gap-x-3 gap-y-2 rounded-lg px-3 py-2.5',
                                index === next && 'bg-accent/60',
                            )}
                        >
                            <span
                                className={cn(
                                    'grid size-6 shrink-0 place-items-center rounded-full border text-xs font-medium',
                                    finished
                                        ? 'border-transparent bg-brand-strong text-background'
                                        : 'border-input text-muted-foreground',
                                )}
                            >
                                {finished ? <Check className="size-3.5" aria-hidden /> : index + 1}
                            </span>
                            <div className="min-w-0 flex-1 basis-56 text-sm">
                                <p className={cn('font-medium', finished && 'text-muted-foreground')}>
                                    {title}
                                    {finished && <span className="sr-only">, done</span>}
                                </p>
                                {!finished && <p className="text-muted-foreground">{about}</p>}
                            </div>
                            {!finished &&
                                (mine ? (
                                    <Button asChild size="sm" variant={index === next ? 'default' : 'outline'}>
                                        <Link href={href}>{action}</Link>
                                    </Button>
                                ) : (
                                    <span className="text-sm text-muted-foreground">An owner does this</span>
                                ))}
                        </li>
                    ))}
                </ol>
            </CardContent>
        </Card>
    );
}

interface FigureProps {
    icon: LucideIcon;
    label: string;
    hint: string;
    value: string | number;
    href?: string;
}

function Figure({ icon: Icon, label, hint, value, href }: FigureProps) {
    return (
        <div
            className={cn(
                'relative rounded-xl border bg-card p-4 shadow-sm',
                href && 'transition-colors focus-within:border-ring hover:border-input',
            )}
        >
            <dt className="flex items-start justify-between gap-2 text-sm text-muted-foreground">
                {href ? (
                    <Link href={href} className="outline-none after:absolute after:inset-0 after:rounded-xl">
                        {label}
                    </Link>
                ) : (
                    label
                )}
                <Icon className="size-4 shrink-0" aria-hidden />
            </dt>
            <dd className="mt-2">
                <span className="block text-2xl font-semibold tracking-tight tabular-nums">{value}</span>
                <span className="block text-xs text-muted-foreground">{hint}</span>
            </dd>
        </div>
    );
}
