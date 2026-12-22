import { SearchX, ShoppingBag } from 'lucide-react';

import { Empty, PageHeader, Pager, Search } from '@/components/admin';
import { Select } from '@/components/field';
import { OrdersTable } from '@/components/orders-table';
import { Card, CardContent } from '@/components/ui/card';
import type { Order, Paginated } from '@/types';

interface Props {
    orders: Paginated<Order>;
    filters: { search: string; payment: string; fulfillment: string; channel: string };
}

export default function Index({ orders, filters }: Props) {
    const filtered = Object.values(filters).some(Boolean);

    return (
        <>
            <PageHeader title="Orders" />
            <Search path="/admin/orders" placeholder="Order number or email" filters={filters}>
                <Select
                    name="payment"
                    aria-label="Payment"
                    defaultValue={filters.payment}
                    options={[
                        ['', 'Any payment'],
                        ['paid', 'Paid'],
                        ['pending', 'Payment pending'],
                        ['partially_refunded', 'Partly refunded'],
                        ['refunded', 'Refunded'],
                        ['canceled', 'Canceled'],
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
                <Select
                    name="channel"
                    aria-label="Channel"
                    defaultValue={filters.channel}
                    options={[
                        ['', 'Any channel'],
                        ['online', 'Online store'],
                        ['square', 'Square'],
                        ['import', 'Imported'],
                    ]}
                />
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
                        : 'When a shopper checks out, their order shows up here.'}
                </Empty>
            )}
            <Pager page={orders} />
        </>
    );
}
