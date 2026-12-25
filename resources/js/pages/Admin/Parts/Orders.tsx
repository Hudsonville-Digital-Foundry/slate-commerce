import { Link } from '@inertiajs/react';
import { PackageOpen } from 'lucide-react';

import { Empty, PageHeader, Pager, Status } from '@/components/admin';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { formatDate, useMoney } from '@/lib/money';
import { costOf, type PartOrder, stateOf } from '@/lib/parts';
import type { Paginated } from '@/types';

export default function Orders({ orders }: { orders: Paginated<PartOrder> }) {
    const { money } = useMoney();

    return (
        <>
            <PageHeader
                title="Orders of parts"
                description="What you bought from suppliers."
                back={{ href: '/admin/parts', label: 'Parts' }}
            >
                <Button asChild>
                    <Link href="/admin/parts/orders/create">Order parts</Link>
                </Button>
            </PageHeader>
            {orders.data.length === 0 ? (
                <Empty icon={PackageOpen} title="Nothing ordered yet">
                    When you save what you ordered, the repairs that wait for it show that it's on the way.
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Order</TableHead>
                                    <TableHead>Supplier</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead className="text-right">Arrived</TableHead>
                                    <TableHead className="text-right">Cost</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {orders.data.map((order) => (
                                    <TableRow key={order.id}>
                                        <TableCell>
                                            <Link
                                                href={`/admin/parts/orders/${order.id}`}
                                                className="font-medium underline-offset-4 hover:underline"
                                            >
                                                {order.number}
                                            </Link>
                                            <p className="text-xs text-muted-foreground">
                                                {formatDate(order.created_at)}
                                            </p>
                                        </TableCell>
                                        <TableCell>{order.supplier?.name}</TableCell>
                                        <TableCell>
                                            <Status value={stateOf(order)} />
                                        </TableCell>
                                        <TableCell className="text-right tabular-nums">
                                            {order.items.reduce((sum, i) => sum + i.received_quantity, 0)} of{' '}
                                            {order.items.reduce((sum, i) => sum + i.quantity, 0)}
                                        </TableCell>
                                        <TableCell className="text-right tabular-nums">
                                            {money(costOf(order.items))}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={orders} />
        </>
    );
}
