import { Link, router, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

import { Confirm, Notice, PageHeader, Status } from '@/components/admin';
import { Properties } from '@/components/properties';
import { useStoreName } from '@/components/stores';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { formatDate, formatDay, useMoney } from '@/lib/money';
import { nameOf, type Subscription } from '@/lib/subscriptions';

interface Props {
    subscription: Subscription;
    orders: {
        id: number;
        number: string;
        status: string;
        payment_status: string;
        total: number;
        placed_at: string;
    }[];
}

export default function Show({ subscription: s, orders }: Props) {
    const { money } = useMoney();
    const storeName = useStoreName();
    const refused = usePage().props.errors.subscription;
    const page = `/admin/subscriptions/${s.id}`;
    const amount = (value: number) => money(value, s.currency);
    const act = (href: string, method: 'post' | 'delete' = 'post') =>
        router.visit(href, { method, preserveScroll: true });

    return (
        <>
            <PageHeader title={nameOf(s)} back={{ href: '/admin/subscriptions', label: 'Subscriptions' }}>
                {s.status !== 'canceled' && (
                    <Confirm
                        label="Cancel subscription"
                        question="Cancel this subscription? The customer gets an email, and it can't be started again."
                        method="post"
                        href={`${page}/cancellation`}
                    />
                )}
                {s.status === 'active' && (
                    <>
                        <Button variant="outline" onClick={() => act(`${page}/skips`)}>
                            Skip next order
                        </Button>
                        <Button variant="outline" onClick={() => act(`${page}/pause`)}>
                            Pause
                        </Button>
                    </>
                )}
                {s.status === 'paused' && <Button onClick={() => act(`${page}/pause`, 'delete')}>Resume</Button>}
            </PageHeader>
            <p className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
                <Status value={s.status} />
                {[storeName(s.store_id), s.every, `since ${formatDay(s.created_at)}`].filter(Boolean).join(', ')}
            </p>
            {refused && <Notice tone="danger">{refused}</Notice>}
            {s.problem && s.status !== 'canceled' && (
                <Notice tone={s.trouble === 'other' ? 'danger' : 'warning'}>
                    {s.problem}
                    {s.try_at && s.status === 'active' && ` Slate tries again on ${formatDate(s.try_at)}.`}
                </Notice>
            )}
            <div className="grid items-start gap-6 lg:grid-cols-3">
                <div className="grid gap-6 lg:col-span-2">
                    <Section title="Every order">
                        <ul className="divide-y">
                            {s.lines.map((line) => (
                                <li key={line.id} className="flex justify-between gap-4 py-3 first:pt-0">
                                    <div>
                                        <Link
                                            href={`/admin/products/${line.product_id}`}
                                            className="font-medium underline-offset-4 hover:underline"
                                        >
                                            {line.title}
                                        </Link>
                                        <p className="text-muted-foreground">{line.variant_title}</p>
                                        <Properties of={line.properties} />
                                    </div>
                                    <p className="text-right tabular-nums">
                                        {amount(line.price)} × {line.quantity}
                                        <br />
                                        {amount(line.price * line.quantity)}
                                    </p>
                                </li>
                            ))}
                        </ul>
                        <p className="border-t pt-4 text-muted-foreground">
                            {amount(s.subtotal)} each time, plus {s.taxes_included ? 'delivery' : 'delivery and tax'}.
                            These prices stay the same when you change the product's price.
                        </p>
                    </Section>
                    <Section title="Orders">
                        <ul className="divide-y">
                            {orders.map((order) => (
                                <li
                                    key={order.id}
                                    className="flex flex-wrap items-center justify-between gap-3 py-3 first:pt-0"
                                >
                                    <span>
                                        <Link
                                            href={`/admin/orders/${order.id}`}
                                            className="font-medium underline-offset-4 hover:underline"
                                        >
                                            {order.number}
                                        </Link>
                                        <span className="text-muted-foreground"> {formatDate(order.placed_at)}</span>
                                    </span>
                                    <span className="flex items-center gap-3 tabular-nums">
                                        <Status
                                            value={order.status === 'canceled' ? 'canceled' : order.payment_status}
                                        />
                                        {amount(order.total)}
                                    </span>
                                </li>
                            ))}
                        </ul>
                    </Section>
                </div>
                <div className="grid gap-6">
                    <Section title="Details">
                        <dl className="grid gap-3">
                            <Fact name="Next order" value={s.status === 'active' ? formatDay(s.next_at) : 'None'} />
                            <Fact name="Email" value={s.email} />
                            <Fact name="Card" value={s.card_label || 'None'} />
                            <Fact
                                name="Address"
                                value={[
                                    `${s.address.first_name} ${s.address.last_name}`.trim(),
                                    s.address.address1,
                                    s.address.address2,
                                    [s.address.city, s.address.region, s.address.postal_code]
                                        .filter(Boolean)
                                        .join(', '),
                                    s.address.country,
                                ]
                                    .filter(Boolean)
                                    .join('\n')}
                            />
                        </dl>
                        {s.customer && (
                            <Link
                                href={`/admin/customers/${s.customer.id}`}
                                className="w-fit underline underline-offset-4"
                            >
                                See the customer
                            </Link>
                        )}
                    </Section>
                    <Section title="History">
                        <ul className="grid gap-3">
                            {s.events?.map((event) => (
                                <li key={event.id}>
                                    <p className="break-words">{event.body}</p>
                                    <p className="text-muted-foreground">
                                        {[formatDate(event.created_at), event.user && `by ${event.user.name}`]
                                            .filter(Boolean)
                                            .join(', ')}
                                    </p>
                                </li>
                            ))}
                        </ul>
                    </Section>
                </div>
            </div>
        </>
    );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>{title}</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4 text-sm">{children}</CardContent>
        </Card>
    );
}

function Fact({ name, value }: { name: string; value: string }) {
    return (
        <div>
            <dt className="text-muted-foreground">{name}</dt>
            <dd className="break-words whitespace-pre-line">{value}</dd>
        </div>
    );
}
