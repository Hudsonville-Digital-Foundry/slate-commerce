import { Link, router, useForm, usePage } from '@inertiajs/react';
import { ExternalLink } from 'lucide-react';
import { type FormEvent, useState } from 'react';

import { ChangedWith, Confirm, EditDialog, Notice, PageHeader, Status } from '@/components/admin';
import { CheckField, MoneyField, SelectField, TextAreaField, TextField } from '@/components/field';
import { isOverdue, isOwed, originOf } from '@/components/orders-table';
import { OrderPrints } from '@/components/print-jobs';
import { Contents, Made, Properties } from '@/components/properties';
import { LabelForm, Labels, type PackingDesk } from '@/components/shipping-labels';
import { useStoreName } from '@/components/stores';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useCan } from '@/lib/access';
import { buyerOf } from '@/lib/customers';
import { formatDate, formatDay, useMoney } from '@/lib/money';
import { fromGrams, usePreferredWeightUnit } from '@/lib/units';
import type { Address, Order, OrderItem, PrintsDesk } from '@/types';

export default function Show({ order, desk, prints }: { order: Order; desk: PackingDesk; prints: PrintsDesk }) {
    const { money } = useMoney();
    const storeName = useStoreName();
    const { desks } = usePage().props;
    const can = useCan();
    const amount = (value: number) => money(value, order.currency);
    const collected = ['paid', 'partially_refunded', 'refunded'].includes(order.payment_status);
    const owed = isOwed(order);
    const later = owed && new Date(order.due_at ?? '') > new Date(order.placed_at);
    const sendable = collected || later;
    const [unit] = usePreferredWeightUnit();
    const weight = order.items.reduce(
        (sum, item) => sum + (item.requires_shipping ? item.weight_grams * left(item) : 0),
        0,
    );
    const toSend = order.items.some((item) => left(item) > 0);
    const open = order.status === 'open';
    const sellsLabel =
        desk.sells &&
        order.shipping_address !== null &&
        !order.labels.some((label) => label.status === 'buying') &&
        order.items.some((item) => item.requires_shipping && left(item) > 0);
    const untouched = order.items.every((item) => item.fulfilled_quantity === 0);
    const titleOf = (id: number) => order.items.find((item) => item.id === id)?.title;

    return (
        <>
            <PageHeader title={`Order ${order.number}`} back={{ href: '/admin/orders', label: 'Orders' }}>
                {(order.status === 'pending' || (open && untouched)) && !order.origin && can('orders.refund') && (
                    <Confirm
                        label="Cancel order"
                        question={
                            order.status === 'pending'
                                ? "Cancel this order? The customer won't be able to pay for it anymore."
                                : owed
                                  ? "Cancel this order? The customer won't have to pay, and the items go back on sale."
                                  : order.source === 'online'
                                    ? 'Cancel this order? The customer gets back what they paid, and the items go back on sale.'
                                    : "Cancel this order? Slate can't return the money, because it wasn't paid here."
                        }
                        method="post"
                        href={`/admin/orders/${order.id}/cancel`}
                    />
                )}
                {owed && can('orders.create') && (
                    <>
                        <Button variant="outline" asChild>
                            <Link href={`/admin/orders/${order.id}/reminders`} method="post" as="button" preserveScroll>
                                Send reminder
                            </Link>
                        </Button>
                        <EditDialog
                            title="Mark as paid"
                            trigger={<Button variant={later ? 'outline' : 'default'}>Mark as paid</Button>}
                        >
                            {(close) => <PaymentForm order={order} close={close} />}
                        </EditDialog>
                    </>
                )}
                {collected &&
                    order.source === 'online' &&
                    order.refunded_total < order.total &&
                    can('orders.refund') && (
                        <EditDialog title="Refund" trigger={<Button variant="outline">Refund</Button>}>
                            {(close) => <RefundForm order={order} close={close} />}
                        </EditDialog>
                    )}
                {sendable && toSend && open && !order.origin && can('orders.send') && (
                    <EditDialog
                        title="Send items"
                        trigger={<Button variant={sellsLabel ? 'outline' : 'default'}>Send items</Button>}
                    >
                        {(close) => <ShipmentForm order={order} close={close} />}
                    </EditDialog>
                )}
                {sendable && open && sellsLabel && can('orders.send') && (
                    <EditDialog title="Buy a shipping label" trigger={<Button>Buy shipping label</Button>}>
                        {(close) => <LabelForm order={order} desk={desk} left={left} close={close} />}
                    </EditDialog>
                )}
            </PageHeader>
            <p className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
                <Status value={isOverdue(order) ? 'overdue' : order.payment_status} />
                <Status value={order.status === 'canceled' ? 'canceled' : order.fulfillment_status} />
                {storeName(order.store_id) && `${storeName(order.store_id)}, `}
                {order.placed_by ? `Entered by ${order.placed_by.name}` : originOf(order)},{' '}
                {formatDate(order.placed_at)}
            </p>
            {order.subscription_id !== null && (
                <Notice tone="info">
                    This order came from a{' '}
                    {can('subscriptions.view') && desks?.includes('subscriptions') ? (
                        <Link href={`/admin/subscriptions/${order.subscription_id}`}>subscription</Link>
                    ) : (
                        'subscription'
                    )}
                    .
                </Notice>
            )}
            {order.origin && <Origin order={order} />}
            {order.attention && (
                <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-destructive/25 bg-danger-soft p-4 text-sm">
                    <p>{order.attention}</p>
                    {can('orders.send') && (
                        <Button
                            variant="outline"
                            size="sm"
                            onClick={() =>
                                router.put(`/admin/orders/${order.id}`, { note: order.note, clear_attention: true })
                            }
                        >
                            I have dealt with this
                        </Button>
                    )}
                </div>
            )}
            <div className="grid items-start gap-6 lg:grid-cols-3">
                <div className="grid gap-6 lg:col-span-2">
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>Items</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-4 text-sm">
                            <ul className="divide-y">
                                {order.items.map((item) => (
                                    <li key={item.id} className="flex justify-between gap-4 py-3 first:pt-0">
                                        <div>
                                            <p className="font-medium">{item.title}</p>
                                            <p className="text-muted-foreground">
                                                {[item.variant_title, item.sku].filter(Boolean).join(', ')}
                                            </p>
                                            {item.plan && (
                                                <p className="text-muted-foreground">Subscribed, {item.plan.every}</p>
                                            )}
                                            <Made of={item.made_quantity} quantity={item.quantity} />
                                            <Contents of={item.bundle} quantity={item.quantity} />
                                            <Properties of={item.properties} />
                                            <p className="text-muted-foreground">{progress(item)}</p>
                                        </div>
                                        <p className="text-right tabular-nums">
                                            {amount(item.price)} × {item.quantity}
                                            <br />
                                            {amount(item.price * item.quantity)}
                                        </p>
                                    </li>
                                ))}
                            </ul>
                            <dl className="grid grid-cols-[1fr_auto] gap-2 border-t pt-4 tabular-nums">
                                <Line label="Subtotal" value={amount(order.subtotal)} />
                                {order.discount_total > 0 && (
                                    <Line label={discountLabel(order)} value={amount(-order.discount_total)} />
                                )}
                                <Line
                                    label={order.shipping_method || 'Delivery'}
                                    value={amount(order.shipping_total)}
                                />
                                {!order.taxes_included && (
                                    <Line label={taxLabel(order)} value={amount(order.tax_total)} />
                                )}
                                <Line label="Total" value={amount(order.total)} strong />
                                {order.taxes_included && (
                                    <Line
                                        label={`${taxLabel(order)}, included in the total`}
                                        value={amount(order.tax_total)}
                                    />
                                )}
                                {order.tip_total > 0 && (
                                    <Line label="Tip, on top of the total" value={amount(order.tip_total)} />
                                )}
                                {order.refunded_total > 0 && (
                                    <Line label="Refunded" value={amount(-order.refunded_total)} />
                                )}
                            </dl>
                        </CardContent>
                    </Card>
                    <OrderPrints orderId={order.id} desk={prints} />
                    <Labels order={order} />
                    {(order.fulfillments.length > 0 || order.refunds.length > 0) && (
                        <Card>
                            <CardHeader>
                                <CardTitle>
                                    <h2>History</h2>
                                </CardTitle>
                            </CardHeader>
                            <CardContent>
                                <ul className="grid gap-3 text-sm">
                                    {order.fulfillments.map((f) => (
                                        <li key={`f${f.id}`}>
                                            <p>
                                                {f.status === 'canceled' ? 'Not sent after all:' : 'Sent'}{' '}
                                                {f.items
                                                    .map((i) => `${titleOf(i.order_item_id)} × ${i.quantity}`)
                                                    .join(', ')}
                                            </p>
                                            <p className="text-muted-foreground">
                                                {[
                                                    formatDate(f.created_at),
                                                    f.user && `by ${f.user.name}`,
                                                    `${f.tracking_company} ${f.service}`.trim(),
                                                    f.tracking_number,
                                                ]
                                                    .filter(Boolean)
                                                    .join(', ')}
                                            </p>
                                        </li>
                                    ))}
                                    {order.refunds.map((r) => (
                                        <li key={`r${r.id}`}>
                                            <p>
                                                {refundText[r.status]} {amount(r.amount)}
                                                {r.as_credit && ' as store credit'}
                                            </p>
                                            <p className="text-muted-foreground">
                                                {[
                                                    formatDate(r.created_at),
                                                    r.user && `by ${r.user.name}`,
                                                    r.reason,
                                                    r.error,
                                                ]
                                                    .filter(Boolean)
                                                    .join(', ')}
                                            </p>
                                        </li>
                                    ))}
                                </ul>
                            </CardContent>
                        </Card>
                    )}
                </div>
                <div className="grid gap-6">
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>Customer</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-3 text-sm">
                            {order.customer_id && can('customers.view') ? (
                                <Link href={`/admin/customers/${order.customer_id}`} className="break-all underline">
                                    {buyerOf(order)}
                                </Link>
                            ) : (
                                <p className="break-all">
                                    {buyerOf(order) || (order.origin ? 'No email address' : 'Sold in person')}
                                </p>
                            )}
                            {order.company &&
                                (can('wholesale.view') && desks?.includes('wholesale') ? (
                                    <Link
                                        href={`/admin/wholesale/accounts/${order.company.id}`}
                                        className="w-fit underline"
                                    >
                                        {order.company.name}
                                    </Link>
                                ) : (
                                    <p>{order.company.name}</p>
                                ))}
                            {order.po_number && <p>PO number {order.po_number}</p>}
                            {order.text_phone && <p>Wants texts at {order.text_phone}</p>}
                            {owed && order.due_at && (
                                <p>
                                    {later
                                        ? `Has to pay ${amount(order.total)} by ${formatDay(order.due_at)}`
                                        : `Has to pay ${amount(order.total)} before you send it`}
                                </p>
                            )}
                            {order.tax_exempt && (
                                <p className="text-muted-foreground">
                                    Tax exempt{order.tax_certificate && `, certificate ${order.tax_certificate}`}
                                </p>
                            )}
                            {order.shipping_address && <AddressLines address={order.shipping_address} />}
                            {order.billing_address && (
                                <div>
                                    <p className="text-muted-foreground">Billing address</p>
                                    <AddressLines address={order.billing_address} />
                                </div>
                            )}
                            {order.payments
                                .filter((p) => p.status === 'paid')
                                .map((p) => (
                                    <p key={p.id} className="text-muted-foreground">
                                        Paid {amount(p.amount)} with {providers[p.provider] ?? p.provider}
                                        {[p.note && ` (${p.note})`, p.user && `, recorded by ${p.user.name}`]}
                                    </p>
                                ))}
                            {weight > 0 && (
                                <p className="text-muted-foreground">
                                    {fromGrams(weight, unit)} {unit} to send
                                </p>
                            )}
                        </CardContent>
                    </Card>
                    <ChangedWith permission="orders.send">
                        <Note order={order} />
                    </ChangedWith>
                </div>
            </div>
        </>
    );
}

function Origin({ order }: { order: Order }) {
    return (
        <Card>
            <CardContent className="flex flex-wrap items-center justify-between gap-3 text-sm">
                <div>
                    <p className="font-medium">
                        Copied from {originOf(order)}
                        {order.origin_place && ` (${order.origin_place})`}
                        {order.external_buyer && `, bought by ${order.external_buyer}`}
                    </p>
                    <p className="text-muted-foreground">
                        Send and refund it in {order.origin}. What happens to it there shows up here.
                    </p>
                </div>
                {order.external_url && (
                    <Button asChild variant="outline" size="sm">
                        <a href={order.external_url} target="_blank" rel="noreferrer">
                            Open in {order.origin}
                            <ExternalLink aria-hidden />
                        </a>
                    </Button>
                )}
            </CardContent>
        </Card>
    );
}

const providers: Record<string, string> = {
    stripe: 'Stripe',
    paypal: 'PayPal',
    test_payments: 'test payments',
    check: 'a check',
    transfer: 'a bank transfer',
    cash: 'cash',
    other: 'something else',
    store_credit: 'store credit',
};

const refundText: Record<string, string> = {
    pending: 'Still sending a refund of',
    succeeded: 'Refunded',
    failed: 'Could not refund',
};

function discountLabel({ discounts }: Order) {
    const names = discounts.map((d) => d.title || d.code).join(', ');

    return names ? `Discount (${names})` : 'Discount';
}

/** Names the taxes, such as "Tax (State, City)". */
function taxLabel({ tax_lines: lines }: Order) {
    const names = [...new Set(lines.map((line) => line.name))].join(', ');

    return names && names !== 'Tax' ? `Tax (${names})` : 'Tax';
}

function left(item: OrderItem) {
    return item.quantity - item.fulfilled_quantity - item.removed_quantity;
}

function progress(item: OrderItem) {
    return [
        left(item) > 0 && `${left(item)} to send`,
        item.fulfilled_quantity > 0 && `${item.fulfilled_quantity} sent`,
        item.removed_quantity > 0 && `${item.removed_quantity} removed`,
        item.returned_quantity > 0 && `${item.returned_quantity} returned`,
    ]
        .filter(Boolean)
        .join(', ');
}

export function Line({ label, value, strong }: { label: string; value: string; strong?: boolean }) {
    return (
        <>
            <dt className={strong ? 'font-semibold' : 'text-muted-foreground'}>{label}</dt>
            <dd className={strong ? 'text-right font-semibold' : 'text-right'}>{value}</dd>
        </>
    );
}

export function AddressLines({ address }: { address: Address }) {
    const lines = [
        `${address.first_name} ${address.last_name}`.trim(),
        address.company,
        address.address1,
        address.address2,
        [address.city, address.region, address.postal_code].filter(Boolean).join(', '),
        address.country,
        address.phone,
    ].filter(Boolean);

    return <address className="whitespace-pre-line not-italic">{lines.join('\n')}</address>;
}

function Note({ order }: { order: Order }) {
    const form = useForm({ note: order.note });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(`/admin/orders/${order.id}`, { preserveScroll: true });
    };

    return (
        <Card>
            <CardContent>
                <form onSubmit={submit} className="grid gap-3">
                    <TextAreaField
                        label="Note for staff"
                        value={form.data.note}
                        error={form.errors.note}
                        onChange={(note) => form.setData('note', note)}
                    />
                    <Button variant="outline" size="sm" disabled={form.processing || !form.isDirty}>
                        Save note
                    </Button>
                </form>
            </CardContent>
        </Card>
    );
}

interface QuantitiesProps {
    items: OrderItem[];
    limit: (item: OrderItem) => number;
    values: Record<string, number>;
    onChange: (values: Record<string, number>) => void;
}

function Quantities({ items, limit, values, onChange }: QuantitiesProps) {
    return items
        .filter((item) => limit(item) > 0)
        .map((item) => (
            <TextField
                key={item.id}
                type="number"
                min={0}
                max={limit(item)}
                label={[item.title, item.variant_title].filter(Boolean).join(', ')}
                help={`Up to ${limit(item)}`}
                value={String(values[item.id] ?? 0)}
                onChange={(value) => onChange({ ...values, [item.id]: Number(value) })}
            />
        ));
}

function ShipmentForm({ order, close }: { order: Order; close: () => void }) {
    const form = useForm({
        quantities: Object.fromEntries(order.items.map((item) => [item.id, left(item)])) as Record<string, number>,
        tracking_company: '',
        service: '',
        tracking_number: '',
        tracking_url: '',
    });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`/admin/orders/${order.id}/fulfillments`, { onSuccess: close, preserveScroll: true });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <Quantities
                items={order.items}
                limit={left}
                values={form.data.quantities}
                onChange={(quantities) => form.setData('quantities', quantities)}
            />
            <Problem message={form.errors.quantities} />
            <TextField
                label="Carrier"
                value={form.data.tracking_company}
                error={form.errors.tracking_company}
                onChange={(value) => form.setData('tracking_company', value)}
            />
            <TextField
                label="Service"
                help="Such as Ground or Express. You can leave it empty."
                value={form.data.service}
                error={form.errors.service}
                onChange={(value) => form.setData('service', value)}
            />
            <TextField
                label="Tracking number"
                value={form.data.tracking_number}
                error={form.errors.tracking_number}
                onChange={(value) => form.setData('tracking_number', value)}
            />
            <TextField
                label="Tracking link"
                type="url"
                value={form.data.tracking_url}
                error={form.errors.tracking_url}
                onChange={(value) => form.setData('tracking_url', value)}
            />
            <Button disabled={form.processing}>Mark as sent and email the customer</Button>
        </form>
    );
}

function PaymentForm({ order, close }: { order: Order; close: () => void }) {
    const { money } = useMoney();
    const form = useForm({ method: 'check', note: '' });
    const errors = form.errors as Record<string, string | undefined>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`/admin/orders/${order.id}/payments`, { onSuccess: close, preserveScroll: true });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <p className="text-sm text-muted-foreground">
                Only do this when you have the whole {money(order.total, order.currency)}. The customer gets an email.
            </p>
            <SelectField
                label="Paid with"
                value={form.data.method}
                error={errors.method}
                options={[
                    ['check', 'Check'],
                    ['transfer', 'Bank transfer'],
                    ['cash', 'Cash'],
                    ['other', 'Something else'],
                ]}
                onChange={(method) => form.setData('method', method)}
            />
            <TextField
                label="Reference"
                help="Such as the number of the check. Only staff see this."
                value={form.data.note}
                error={errors.note}
                onChange={(note) => form.setData('note', note)}
            />
            <Problem message={errors.order} />
            <Button disabled={form.processing}>Mark as paid</Button>
        </form>
    );
}

const byHand = ['check', 'transfer', 'cash', 'other'];

function RefundForm({ order, close }: { order: Order; close: () => void }) {
    const { money } = useMoney();
    const [key] = useState(() => crypto.getRandomValues(new Uint32Array(4)).join('-'));
    const form = useForm({
        key,
        amount: order.total - order.refunded_total,
        reason: '',
        restock: {} as Record<string, number>,
        as_credit: false,
    });
    const errors = form.errors as Record<string, string | undefined>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`/admin/orders/${order.id}/refunds`, { onSuccess: close, preserveScroll: true });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <MoneyField
                label="Amount"
                currency={order.currency}
                value={form.data.amount}
                error={errors.amount ?? errors.order}
                onChange={(amount) => form.setData('amount', amount)}
            />
            <fieldset className="grid gap-4 rounded-md border p-4">
                <legend className="px-1 text-sm font-medium">Put back on sale</legend>
                <Quantities
                    items={order.items}
                    limit={(item) => left(item) + item.fulfilled_quantity - item.returned_quantity}
                    values={form.data.restock}
                    onChange={(restock) => form.setData('restock', restock)}
                />
                <Problem message={errors.restock} />
            </fieldset>
            <TextField
                label="Reason"
                help="Only staff see this."
                value={form.data.reason}
                error={form.errors.reason}
                onChange={(reason) => form.setData('reason', reason)}
            />
            {order.payments.some((p) => p.status === 'paid' && byHand.includes(p.provider)) && (
                <p className="text-sm text-muted-foreground">
                    This order wasn&apos;t paid online, so return the money yourself. Slate only writes it down and
                    tells the customer.
                </p>
            )}
            {order.customer_id && (
                <CheckField
                    label="Give store credit instead of money"
                    checked={form.data.as_credit}
                    onChange={(asCredit) => form.setData('as_credit', asCredit)}
                />
            )}
            <Button disabled={form.processing}>Refund {money(form.data.amount, order.currency)}</Button>
        </form>
    );
}

function Problem({ message }: { message?: string }) {
    return message ? (
        <p role="alert" className="text-sm text-destructive">
            {message}
        </p>
    ) : null;
}
