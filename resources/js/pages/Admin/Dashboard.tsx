import { Link, usePage } from '@inertiajs/react';

import { Empty, PageHeader } from '@/components/admin';
import { OrdersTable } from '@/components/orders-table';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useMoney } from '@/lib/money';
import type { Order } from '@/types';

interface Props {
    summary: {
        sales: number;
        orders: number;
        unfulfilled: number;
        attention: number;
        low_stock: number;
        products: number;
        problems: number;
    };
    recent: Order[];
    test_payments: string[];
}

export default function Dashboard({ summary, recent, test_payments }: Props) {
    const { money } = useMoney();
    const { auth } = usePage().props;
    const manages = auth?.role !== 'fulfillment';

    return (
        <>
            <PageHeader title="Home" />
            {summary.products === 0 && manages && (
                <Empty>
                    There are no products yet.{' '}
                    <Link href="/admin/products/create" className="underline">
                        Add one
                    </Link>{' '}
                    or{' '}
                    <Link href="/admin/import" className="underline">
                        import them from Shopify
                    </Link>
                    .
                </Empty>
            )}
            <dl className="grid grid-cols-2 gap-4 lg:grid-cols-4">
                <Figure label="Sales, last 30 days" value={money(summary.sales)} />
                <Figure label="Orders, last 30 days" value={summary.orders} />
                <Figure label="Orders to send" value={summary.unfulfilled} />
                <Figure label="Variants with 3 or fewer left" value={summary.low_stock} />
            </dl>
            {test_payments.length > 0 && (
                <p className="rounded-md border border-destructive/40 bg-background p-4 text-sm">
                    {test_payments.join(' and ')} is in test mode. Shoppers can place orders without paying, so
                    don&rsquo;t send them anything.
                </p>
            )}
            {summary.attention > 0 && (
                <p className="rounded-md border border-destructive/40 bg-background p-4 text-sm">
                    {summary.attention} {summary.attention === 1 ? 'order needs' : 'orders need'} someone to look at
                    them.
                </p>
            )}
            {summary.problems > 0 && auth?.role === 'owner' && (
                <p className="rounded-md border border-destructive/40 bg-background p-4 text-sm">
                    {summary.problems}{' '}
                    {summary.problems === 1 ? 'connection problem needs' : 'connection problems need'} attention. See{' '}
                    <Link href="/admin/modules" className="underline">
                        modules
                    </Link>{' '}
                    and{' '}
                    <Link href="/admin/integrations" className="underline">
                        webhooks
                    </Link>
                    .
                </p>
            )}
            <Card>
                <CardHeader>
                    <CardTitle>
                        <h2>Latest orders</h2>
                    </CardTitle>
                </CardHeader>
                <CardContent>
                    {recent.length > 0 ? <OrdersTable orders={recent} /> : <Empty>Orders will show up here.</Empty>}
                </CardContent>
            </Card>
        </>
    );
}

function Figure({ label, value }: { label: string; value: string | number }) {
    return (
        <div className="rounded-xl border bg-background p-4">
            <dt className="text-sm text-muted-foreground">{label}</dt>
            <dd className="mt-1 text-2xl font-semibold tabular-nums">{value}</dd>
        </div>
    );
}
