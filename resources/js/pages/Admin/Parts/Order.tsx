import { useForm } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { Confirm, PageHeader, Status } from '@/components/admin';
import { TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { formatDate, useMoney } from '@/lib/money';
import { costOf, nameOf, type PartOrder, stateOf } from '@/lib/parts';
import { newKey } from '@/lib/utils';

export default function Order({ order }: { order: PartOrder }) {
    const { money } = useMoney();
    const received = order.items.reduce((sum, item) => sum + item.received_quantity, 0);

    return (
        <>
            <PageHeader
                title={`Order ${order.number}`}
                description={[order.supplier?.name, formatDate(order.created_at), order.user?.name]
                    .filter(Boolean)
                    .join(', ')}
                back={{ href: '/admin/parts/orders', label: 'Orders of parts' }}
            >
                <Status value={stateOf(order)} />
                {order.status === 'ordered' && (
                    <Confirm
                        label={received > 0 ? "The rest isn't coming" : 'Cancel order'}
                        question="Stop waiting for this order?"
                        href={`/admin/parts/orders/${order.id}`}
                    />
                )}
            </PageHeader>
            <Card>
                <CardContent className="grid gap-4 text-sm">
                    {order.note && <p>{order.note}</p>}
                    {order.supplier?.contact && (
                        <p className="break-words text-muted-foreground">{order.supplier.contact}</p>
                    )}
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Part</TableHead>
                                <TableHead className="text-right">Ordered</TableHead>
                                <TableHead className="text-right">Arrived</TableHead>
                                <TableHead className="text-right">Cost of one</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {order.items.map((item) => (
                                <TableRow key={item.id}>
                                    <TableCell>
                                        {nameOf(item.variant)}
                                        <p className="text-xs text-muted-foreground">{item.variant?.sku}</p>
                                    </TableCell>
                                    <TableCell className="text-right tabular-nums">{item.quantity}</TableCell>
                                    <TableCell className="text-right tabular-nums">{item.received_quantity}</TableCell>
                                    <TableCell className="text-right tabular-nums">{money(item.cost)}</TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                    <p className="text-right">
                        Total <strong className="tabular-nums">{money(costOf(order.items))}</strong>
                    </p>
                </CardContent>
            </Card>
            {/* What is left changes with every delivery, and so does the form... */}
            {order.status === 'ordered' && <Receipt key={received} order={order} />}
        </>
    );
}

function Receipt({ order }: { order: PartOrder }) {
    const [key] = useState(newKey);
    const form = useForm({
        key,
        items: order.items.map(({ id, quantity, received_quantity }) => ({
            id,
            quantity: Math.max(0, quantity - received_quantity),
        })),
    });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`/admin/parts/orders/${order.id}/receipts`, { preserveScroll: true });
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>A delivery arrived</h2>
                </CardTitle>
            </CardHeader>
            <CardContent>
                <form onSubmit={submit} className="grid gap-4 text-sm">
                    <p className="text-muted-foreground">
                        Count what's in the box. It goes into your stock at {order.location?.name}.
                    </p>
                    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
                        {order.items.map((item, index) => (
                            <TextField
                                key={item.id}
                                label={nameOf(item.variant)}
                                type="number"
                                min={0}
                                required
                                value={String(form.data.items[index]?.quantity ?? 0)}
                                onChange={(quantity) =>
                                    form.setData(
                                        'items',
                                        form.data.items.with(index, { id: item.id, quantity: Number(quantity) }),
                                    )
                                }
                            />
                        ))}
                    </div>
                    {form.errors.items && (
                        <p role="alert" className="text-destructive">
                            {form.errors.items}
                        </p>
                    )}
                    <Button disabled={form.processing} className="w-fit">
                        Add to stock
                    </Button>
                </form>
            </CardContent>
        </Card>
    );
}
