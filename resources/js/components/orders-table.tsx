import { Link } from '@inertiajs/react';

import { Status } from '@/components/admin';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { formatDate, useMoney } from '@/lib/money';
import type { Order } from '@/types';

const channels: Record<string, string> = { online: 'Online store', square: 'Square', import: 'Imported' };

export function channelName(channel: string) {
    return channels[channel] ?? channel;
}

export function OrdersTable({ orders, compact }: { orders: Order[]; compact?: boolean }) {
    const { money } = useMoney();

    return (
        <Table>
            <TableHeader>
                <TableRow>
                    <TableHead>Order</TableHead>
                    <TableHead>Placed</TableHead>
                    {!compact && <TableHead>Customer</TableHead>}
                    {!compact && <TableHead>Channel</TableHead>}
                    <TableHead>Payment</TableHead>
                    <TableHead>Delivery</TableHead>
                    <TableHead className="text-right">Total</TableHead>
                </TableRow>
            </TableHeader>
            <TableBody>
                {orders.map((order) => (
                    <TableRow key={order.id}>
                        <TableCell className="font-medium">
                            <Link href={`/admin/orders/${order.id}`} className="underline-offset-4 hover:underline">
                                {order.number}
                            </Link>
                            {order.attention && <span className="ml-2 text-destructive">Needs attention</span>}
                        </TableCell>
                        <TableCell>{formatDate(order.placed_at)}</TableCell>
                        {!compact && <TableCell>{order.email}</TableCell>}
                        {!compact && <TableCell>{channelName(order.channel)}</TableCell>}
                        <TableCell>
                            <Status value={order.payment_status} />
                        </TableCell>
                        <TableCell>
                            {order.payment_status !== 'canceled' && <Status value={order.fulfillment_status} />}
                        </TableCell>
                        <TableCell className="text-right tabular-nums">{money(order.total, order.currency)}</TableCell>
                    </TableRow>
                ))}
            </TableBody>
        </Table>
    );
}
