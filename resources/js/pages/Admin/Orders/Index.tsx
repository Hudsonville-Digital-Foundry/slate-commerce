import { Link } from '@inertiajs/react';
import { SearchX, ShoppingBag } from 'lucide-react';

import { Empty, PageHeader, Pager, Search } from '@/components/admin';
import { Select } from '@/components/field';
import { OrdersTable } from '@/components/orders-table';
import { Button } from '@/components/ui/button';
import { StoreFilter } from '@/components/stores';
import { Card, CardContent } from '@/components/ui/card';
import { useCan } from '@/lib/access';
import type { Order, Paginated } from '@/types';

interface Props {
    orders: Paginated<Order>;
    filters: { search: string; payment: string; status: string; fulfillment: string; source: string; store_id: number };
    sources: { id: string; name: string }[];
}

export default function Index({ orders, filters, sources }: Props) {
    const manages = useCan()('orders.create');
    const filtered = Object.values(filters).some(Boolean);

    return (
        <>
            <PageHeader title="Orders">
                {manages && (
                    <Button asChild>
                        <Link href="/admin/orders/create">Enter an order</Link>
                    </Button>
                )}
            </PageHeader>
            <Search path="/admin/orders" placeholder="Order number, PO number, or email" filters={filters}>
                <StoreFilter value={filters.store_id} />
                <Select
                    name="status"
                    aria-label="Status"
                    defaultValue={filters.status}
                    options={[
                        ['', 'Any status'],
                        ['open', 'Open'],
                        ['pending', 'Waiting for payment'],
                        ['completed', 'Completed'],
                        ['canceled', 'Canceled'],
                    ]}
                />
                <Select
                    name="payment"
                    aria-label="Payment"
                    defaultValue={filters.payment}
                    options={[
                        ['', 'Any payment'],
                        ['paid', 'Paid'],
                        ['pending', 'Payment pending'],
                        ['overdue', 'Overdue'],
                        ['partially_refunded', 'Partly refunded'],
                        ['refunded', 'Refunded'],
                    ]}
                />
                <Select
                    name="fulfillment"
                    aria-label="Delivery"
                    defaultValue={filters.fulfillment}
                    options={[
                        ['', 'Any delivery'],
                        ['unfulfilled', 'Not sent'],
                        ['partial', 'Partly sent'],
                        ['fulfilled', 'Sent'],
                    ]}
                />
                {(sources.length > 1 || filters.source) && (
                    <Select
                        name="source"
                        aria-label="From"
                        defaultValue={filters.source}
                        options={[
                            ['', 'From anywhere'],
                            ...sources.map(({ id, name }): [string, string] => [id, name]),
                        ]}
                    />
                )}
            </Search>
            {orders.data.length > 0 ? (
                <Card>
                    <CardContent>
                        <OrdersTable orders={orders.data} />
                    </CardContent>
                </Card>
            ) : (
                <Empty icon={filtered ? SearchX : ShoppingBag} title={filtered ? 'No orders match' : 'No orders yet'}>
                    {filtered
                        ? 'Try another search, or clear the filters.'
                        : 'When a shopper checks out, or an order comes in from a system you sync with, it shows up here.'}
                </Empty>
            )}
            <Pager page={orders} />
        </>
    );
}
