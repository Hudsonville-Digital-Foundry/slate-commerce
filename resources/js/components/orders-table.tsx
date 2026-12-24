import { Link } from '@inertiajs/react';

import { Status } from '@/components/admin';
import { useStoreName } from '@/components/stores';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { formatDate, useMoney } from '@/lib/money';
import type { Order } from '@/types';

export const sources: Record<string, string> = {
    online: 'Online store',
    shopify: 'Shopify',
    lightspeed: 'Lightspeed R-Series',
    woocommerce: 'WooCommerce',
    square: 'Square',
    import: 'Imported',
};

export function sourceName(source: string) {
    return sources[source] ?? source;
}

/** Says where an order came from, such as "Shopify #1001". */
export function originOf(order: Order) {
    return order.origin ? `${order.origin} ${order.external_number}`.trim() : sourceName(order.source);
}

export function OrdersTable({ orders, compact }: { orders: Order[]; compact?: boolean }) {
    const { money } = useMoney();
    const storeName = useStoreName();

    return (
        <Table>
            <TableHeader>
                <TableRow>
                    <TableHead>Order</TableHead>
                    <TableHead>Placed</TableHead>
                    {!compact && <TableHead>Customer</TableHead>}
                    {!compact && <TableHead>From</TableHead>}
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
                            {order.origin && (
                                <p
                                    className={`text-xs font-normal text-muted-foreground ${compact ? '' : 'md:hidden'}`}
                                >
                                    {originOf(order)}
                                </p>
                            )}
                        </TableCell>
                        <TableCell>{formatDate(order.placed_at)}</TableCell>
                        {!compact && <TableCell>{order.email}</TableCell>}
                        {!compact && (
                            <TableCell>
                                {order.origin || sourceName(order.source)}
                                {order.origin && (
                                    <p className="text-xs text-muted-foreground">
                                        {[order.external_number, order.origin_place].filter(Boolean).join(', ')}
                                    </p>
                                )}
                                {storeName(order.store_id) && (
                                    <p className="text-xs text-muted-foreground">{storeName(order.store_id)}</p>
                                )}
                            </TableCell>
                        )}
                        <TableCell>
                            <Status value={order.payment_status} />
                        </TableCell>
                        <TableCell>
                            <Status value={order.status === 'canceled' ? 'canceled' : order.fulfillment_status} />
                        </TableCell>
                        <TableCell className="text-right tabular-nums">{money(order.total, order.currency)}</TableCell>
                    </TableRow>
                ))}
            </TableBody>
        </Table>
    );
}
