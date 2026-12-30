import { Head, useForm } from '@inertiajs/react';
import { Check, Download } from 'lucide-react';
import { type FormEvent, useState } from 'react';

import { CheckoutPage, Lines, Totals } from '@/components/checkout';
import { TextAreaField, TextField } from '@/components/field';
import { StarField, Stars } from '@/components/stars';
import { Button } from '@/components/ui/button';
import { formatDay, formatMoney } from '@/lib/money';
import { formatBytes } from '@/lib/units';
import type { Order as FullOrder, Review } from '@/types';

type OwnReview = Pick<Review, 'rating' | 'title' | 'body' | 'name' | 'status'>;

interface Props {
    order: Omit<
        FullOrder,
        | 'id'
        | 'note'
        | 'attention'
        | 'refunds'
        | 'shipping_address'
        | 'billing_address'
        | 'customer_id'
        | 'tax_lines'
        | 'payments'
    > & { owed: boolean; store_credit: number };
    /** What the customer can review, with what they wrote before. */
    reviews: { product_id: number; title: string; review: OwnReview | null }[];
    token: string;
    downloads: { name: string; size: number; url: string }[];
    cart_url: string;
    payment_url: string;
    /** The ways to pay for an order that was placed without paying. */
    payments: { id: string; label: string }[];
    /** Where the tickets are that this order paid for, or empty. */
    tickets_url: string;
    /** The subscriptions that the order started, or the one that it came from. */
    subscriptions: { every: string; next_at: string; url: string }[];
    store: { name: string; url: string };
}

const delivery: Record<string, string> = {
    unfulfilled: "We're getting your order ready.",
    partial: 'Part of your order is on its way.',
    fulfilled: 'Your order is on its way.',
};

function headline(status: string, payment: string): [title: string, text: string] {
    const refunded = 'It can take a few days before the money is back in your account.';

    switch (status === 'canceled' || payment !== 'refunded' ? status : payment) {
        case 'pending':
            return [
                "We're waiting for your payment",
                'If you have paid, this page shows it after a moment. Reload it to check.',
            ];
        case 'canceled':
            return ['This order was canceled', payment === 'refunded' ? refunded : 'You have not been charged.'];
        case 'refunded':
            return ['This order was refunded', refunded];
        default:
            return ['Thank you for your order', ''];
    }
}

export default function Order({
    order,
    reviews,
    token,
    downloads,
    cart_url: cartURL,
    payment_url: paymentURL,
    payments,
    tickets_url: ticketsURL,
    subscriptions,
    store,
}: Props) {
    const money = (amount: number) => formatMoney(amount, order.currency);
    const [title, text] = order.owed ? owedHeadline(order) : headline(order.status, order.payment_status);
    const collected =
        !order.owed && !['pending', 'canceled'].includes(order.status) && order.payment_status !== 'refunded';
    const rows: [string, string][] = [['Subtotal', money(order.subtotal)]];

    if (order.discount_total > 0) {
        rows.push([
            `Discount ${order.discounts.map((d) => d.code || d.title).join(', ')}`.trim(),
            money(-order.discount_total),
        ]);
    }

    const ships = order.items.some((item) => item.requires_shipping);
    if (ships) {
        rows.push([order.shipping_method || 'Delivery', money(order.shipping_total)]);
    }
    if (!order.taxes_included) {
        rows.push(['Tax', money(order.tax_total)]);
    }

    if (order.refunded_total > 0) {
        rows.push(['Refunded', money(order.refunded_total)]);
    }

    return (
        <CheckoutPage store={store}>
            <Head title={`Order ${order.number}`} />
            <main className="mx-auto grid max-w-xl gap-6 px-4 py-10 text-sm">
                <div className="grid gap-2">
                    {collected && order.payment_status === 'paid' && (
                        <span className="mb-1 grid size-10 place-items-center rounded-full bg-accent">
                            <Check className="size-5 text-brand-strong" aria-hidden />
                        </span>
                    )}
                    <p className="text-muted-foreground">
                        Order {order.number}
                        {order.po_number && `, your PO number ${order.po_number}`}
                    </p>
                    <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
                    <p>
                        {collected
                            ? `We sent a receipt to ${order.email}. ${ships ? (delivery[order.fulfillment_status] ?? '') : ''}`
                            : text}
                    </p>
                </div>
                {ticketsURL && (
                    <Button asChild className="w-fit">
                        <a href={ticketsURL}>See your tickets</a>
                    </Button>
                )}
                {collected &&
                    subscriptions.map((subscription) => (
                        <p key={subscription.url} className="rounded-xl border p-5">
                            You get this order {subscription.every}. The next one is on{' '}
                            {formatDay(subscription.next_at)}.{' '}
                            <a href={subscription.url} className="underline underline-offset-4">
                                Manage your subscription
                            </a>
                        </p>
                    ))}
                {downloads.length > 0 && (
                    <section className="grid gap-3 rounded-xl border p-5" aria-labelledby="files">
                        <h2 id="files" className="font-semibold">
                            Your files
                        </h2>
                        <ul className="grid gap-2">
                            {downloads.map((file) => (
                                <li key={file.url} className="flex items-center justify-between gap-3">
                                    <span className="min-w-0">
                                        <span className="block truncate font-medium">{file.name}</span>
                                        <span className="text-muted-foreground">{formatBytes(file.size)}</span>
                                    </span>
                                    <Button asChild variant="outline" size="sm">
                                        <a href={file.url} aria-label={`Download ${file.name}`}>
                                            <Download aria-hidden />
                                            Download
                                        </a>
                                    </Button>
                                </li>
                            ))}
                        </ul>
                        <p className="text-muted-foreground">Keep this page's address to download them again later.</p>
                    </section>
                )}
                {order.fulfillments
                    .filter((f) => f.tracking_number || f.tracking_url)
                    .map((f) => (
                        <p key={f.id}>
                            Tracking:{' '}
                            {f.tracking_url ? (
                                <a href={f.tracking_url} className="underline">
                                    {f.tracking_number || 'Follow your parcel'}
                                </a>
                            ) : (
                                `${f.tracking_company} ${f.tracking_number}`
                            )}
                        </p>
                    ))}
                {order.owed && payments.length > 0 && <PayForm token={token} payments={payments} />}
                {(paymentURL || cartURL) && (
                    <div className="flex gap-2">
                        {paymentURL && (
                            <Button asChild>
                                <a href={paymentURL}>Pay now</a>
                            </Button>
                        )}
                        {cartURL && (
                            <Button asChild variant="outline">
                                <a href={cartURL}>Back to checkout</a>
                            </Button>
                        )}
                    </div>
                )}
                <div className="grid gap-5 rounded-xl border bg-canvas p-5">
                    <Lines currency={order.currency} lines={order.items} />
                    <Totals
                        rows={rows}
                        total={money(order.total)}
                        includedTax={order.taxes_included && order.tax_total > 0 ? money(order.tax_total) : undefined}
                        credit={
                            order.store_credit > 0
                                ? {
                                      used: money(-order.store_credit),
                                      due: money(order.status === 'pending' ? order.total - order.store_credit : 0),
                                  }
                                : undefined
                        }
                    />
                </div>
                {reviews.length > 0 && (
                    <section className="grid gap-4 rounded-xl border p-5" aria-labelledby="reviews">
                        <div className="grid gap-1">
                            <h2 id="reviews" className="font-semibold">
                                What do you think?
                            </h2>
                            <p className="text-muted-foreground">Your review helps other shoppers choose.</p>
                        </div>
                        <ul className="grid gap-4 divide-y [&>li:not(:last-child)]:pb-4">
                            {reviews.map((each) => (
                                <li key={each.product_id} className="grid gap-3">
                                    <ReviewItem path={`/checkout/orders/${token}/reviews`} {...each} />
                                </li>
                            ))}
                        </ul>
                    </section>
                )}
                <div className="flex flex-wrap items-center gap-4">
                    {collected && (
                        <Button asChild variant="outline">
                            <a href={store.url}>Continue shopping</a>
                        </Button>
                    )}
                    <a href="/my-account" className="underline underline-offset-4">
                        See all your orders
                    </a>
                </div>
            </main>
        </CheckoutPage>
    );
}

function owedHeadline(order: Props['order']): [title: string, text: string] {
    const { due_at: due, placed_at: placed } = order;

    if (due && new Date(due) > new Date(placed)) {
        const sent = order.items.some((item) => item.requires_shipping)
            ? (delivery[order.fulfillment_status] ?? '')
            : '';

        return ['Thank you for your order', `${sent} Please pay by ${formatDay(due)}.`.trim()];
    }

    return ['Your order is waiting for your payment', "We'll get it ready as soon as you have paid."];
}

function PayForm({ token, payments }: { token: string; payments: Props['payments'] }) {
    const form = useForm({ provider: '' });
    const errors = form.errors as Record<string, string | undefined>;

    const pay = (provider: string) => {
        form.transform(() => ({ provider }));
        form.post(`/checkout/orders/${token}/payments`, { preserveScroll: true });
    };

    return (
        <section className="grid gap-3 rounded-xl border p-5" aria-labelledby="pay">
            <h2 id="pay" className="font-semibold">
                Pay now
            </h2>
            <div className="flex flex-wrap gap-2">
                {payments.map((payment, index) => (
                    <Button
                        key={payment.id}
                        type="button"
                        variant={index === 0 ? 'default' : 'outline'}
                        disabled={form.processing}
                        onClick={() => pay(payment.id)}
                    >
                        {payment.label}
                    </Button>
                ))}
            </div>
            <p className="text-muted-foreground">
                If you pay by check or bank transfer, this page shows it once we have the money.
            </p>
            {Object.values(errors).map((message) => (
                <p key={message} role="alert" className="text-destructive">
                    {message}
                </p>
            ))}
        </section>
    );
}

interface ReviewItemProps {
    path: string;
    product_id: number;
    title: string;
    review: OwnReview | null;
}

function ReviewItem({ path, product_id: productID, title, review }: ReviewItemProps) {
    const [open, setOpen] = useState(false);
    const form = useForm({
        product_id: productID,
        rating: review?.rating ?? 0,
        title: review?.title ?? '',
        body: review?.body ?? '',
        name: review?.name ?? '',
    });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(path, { preserveScroll: true, onSuccess: () => setOpen(false) });
    };

    return (
        <>
            <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
                <p className="mr-auto font-medium">{title}</p>
                {review && <Stars rating={review.rating} />}
                {!open && (
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        aria-label={`${review ? 'Change your review of' : 'Review'} ${title}`}
                        onClick={() => setOpen(true)}
                    >
                        {review ? 'Change' : 'Write a review'}
                    </Button>
                )}
            </div>
            {review && !open && (
                <p role="status" className="text-muted-foreground">
                    {review.status === 'published'
                        ? 'The shop shows your review.'
                        : review.status === 'pending'
                          ? 'Thank you. The store reads reviews before it shows them.'
                          : "The shop doesn't show this review."}
                </p>
            )}
            {open && (
                <form onSubmit={submit} className="grid gap-4">
                    <StarField
                        name={`rating-${productID}`}
                        value={form.data.rating}
                        error={form.errors.rating}
                        onChange={(rating) => form.setData('rating', rating)}
                    />
                    <TextField
                        label="Title (optional)"
                        maxLength={150}
                        value={form.data.title}
                        error={form.errors.title}
                        onChange={(value) => form.setData('title', value)}
                    />
                    <TextAreaField
                        label="Your review (optional)"
                        value={form.data.body}
                        error={form.errors.body}
                        onChange={(body) => form.setData('body', body)}
                    />
                    <TextField
                        label="Name to show (optional)"
                        help="We use your first name and an initial if you leave this empty."
                        maxLength={60}
                        value={form.data.name}
                        error={form.errors.name}
                        onChange={(name) => form.setData('name', name)}
                    />
                    <div className="flex gap-2">
                        <Button disabled={form.processing}>Send review</Button>
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>
                            Cancel
                        </Button>
                    </div>
                </form>
            )}
        </>
    );
}
