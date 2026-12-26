import { Head, router, useForm, usePage } from '@inertiajs/react';
import { type FormEvent, type ReactNode, useState } from 'react';

import { EditDialog } from '@/components/admin';
import { AddressFields, type Regions } from '@/components/address';
import { CheckoutPage, Lines, Totals } from '@/components/checkout';
import { Button } from '@/components/ui/button';
import { formatDay, formatMoney } from '@/lib/money';
import type { Subscription as FullSubscription, SubscriptionLine } from '@/lib/subscriptions';
import type { Address } from '@/types';

interface Props {
    token: string;
    subscription: Pick<
        FullSubscription,
        | 'status'
        | 'every'
        | 'email'
        | 'currency'
        | 'address'
        | 'card_label'
        | 'next_at'
        | 'try_at'
        | 'trouble'
        | 'problem'
        | 'subtotal'
        | 'taxes_included'
    > & { items: SubscriptionLine[] };
    /** What the next order comes to with delivery and tax, or null while nobody can tell. */
    total: number | null;
    /** Whether an order is being paid for right now. */
    charging: boolean;
    countries: string[];
    regions: Regions;
    store: { name: string; url: string };
}

export default function Show({ token, subscription, total, charging, countries, regions, store }: Props) {
    const { flash } = usePage();
    const money = (amount: number) => formatMoney(amount, subscription.currency);
    const page = `/subscriptions/${token}`;
    const active = subscription.status === 'active';
    const over = subscription.status === 'canceled';
    const { address } = subscription;

    return (
        <CheckoutPage store={store}>
            <Head title="Your subscription" />
            <main className="mx-auto grid max-w-xl gap-6 px-4 py-10 text-sm">
                {flash.success && (
                    <p role="status" className="rounded-lg border bg-success-soft px-4 py-3 text-success">
                        {flash.success}
                    </p>
                )}
                <div className="grid gap-2">
                    <p className="text-muted-foreground">Your subscription, {subscription.every}</p>
                    <h1 className="text-2xl font-semibold tracking-tight">{headline(subscription)}</h1>
                    <p>{explain(subscription, charging)}</p>
                </div>
                <div className="grid gap-5 rounded-xl border bg-canvas p-5">
                    <Lines currency={subscription.currency} lines={subscription.items} />
                    {!over && (
                        <Totals
                            rows={[
                                ['Subtotal', money(subscription.subtotal)],
                                [
                                    subscription.taxes_included ? 'Delivery' : 'Delivery and tax',
                                    total === null ? 'Comes on top' : money(total - subscription.subtotal),
                                ],
                            ]}
                            total={money(total ?? subscription.subtotal)}
                        />
                    )}
                </div>
                {!over && (
                    <>
                        <Section title="Card" text={subscription.card_label || 'None yet'}>
                            <Act href={`${page}/card`} label="Use another card" />
                        </Section>
                        <Section
                            title="Address"
                            text={[
                                address.address1,
                                address.address2,
                                address.city,
                                address.region,
                                address.postal_code,
                            ]
                                .filter(Boolean)
                                .join(', ')}
                        >
                            <EditDialog
                                title="Change the address"
                                trigger={
                                    <Button variant="outline" size="sm">
                                        Change address
                                    </Button>
                                }
                            >
                                {(close) => <AddressForm {...{ page, address, countries, regions }} close={close} />}
                            </EditDialog>
                        </Section>
                        <Section
                            title="Need a break?"
                            text={
                                active
                                    ? 'Skip one order, or pause until you want it again.'
                                    : "Resume whenever you like. We'll tell you when the next order is."
                            }
                        >
                            {active ? (
                                <>
                                    <Act href={`${page}/skips`} label="Skip the next order" />
                                    <Act href={`${page}/pause`} label="Pause" />
                                </>
                            ) : (
                                <Act href={`${page}/pause`} method="delete" label="Resume" />
                            )}
                        </Section>
                        <Section title="Cancel" text="You won't be charged for it again.">
                            <EditDialog
                                title="Cancel your subscription?"
                                trigger={
                                    <Button variant="outline" size="sm">
                                        Cancel subscription
                                    </Button>
                                }
                            >
                                {() => (
                                    <div className="grid gap-4 text-sm">
                                        <p>
                                            You won't get any more orders from it. Orders that you've already paid for
                                            still come.
                                        </p>
                                        <Act
                                            href={`${page}/cancellation`}
                                            label="Yes, cancel it"
                                            variant="destructive"
                                        />
                                    </div>
                                )}
                            </EditDialog>
                        </Section>
                    </>
                )}
            </main>
        </CheckoutPage>
    );
}

function isDue(next: string): boolean {
    return new Date(next) <= new Date();
}

function headline({ status, trouble, next_at: next }: Props['subscription']): string {
    switch (status) {
        case 'canceled':
            return 'This subscription is canceled';
        case 'paused':
            return trouble === 'card' ? 'Your card needs a look' : 'Your subscription is paused';
        case 'active':
            if (trouble === 'card') {
                return 'Your card needs a look';
            }

            if (trouble === 'goods') {
                return 'Your next order is running late';
            }

            return isDue(next) ? 'Your next order is coming up' : `Next order on ${formatDay(next)}`;
    }
}

function explain(subscription: Props['subscription'], charging: boolean): string {
    const { status, trouble, problem, next_at: next, try_at: tryAt, email } = subscription;

    if (charging) {
        return status === 'active'
            ? "We're placing your next order right now."
            : "One last order was already being paid for. If that goes through, you'll still get it.";
    }

    if (status === 'canceled') {
        return "You won't get any more orders from it, and we won't charge your card for it again.";
    }

    if (trouble === 'card') {
        return status === 'active' && tryAt
            ? `It was declined, so you haven't paid anything. We'll try again on ${formatDay(tryAt)}, or right away once you give us another card.`
            : "It was declined a few times, so we've paused your subscription. Give us another card, and it picks up where it left off.";
    }

    if (status === 'paused') {
        return "You won't get any orders, and we won't charge you, until you resume it.";
    }

    if (trouble === 'goods') {
        return `${problem} We haven't charged you, and we check again every day.`;
    }

    if (isDue(next)) {
        return `We'll place it soon, charge your card, and send the receipt to ${email}.`;
    }

    return `We charge your card that day, and send the receipt to ${email}.`;
}

function Section({ title, text, children }: { title: string; text: string; children: ReactNode }) {
    return (
        <section className="flex flex-wrap items-center justify-between gap-3 border-t pt-5">
            <div className="min-w-0 flex-1 basis-60">
                <h2 className="font-semibold">{title}</h2>
                <p className="break-words text-muted-foreground">{text}</p>
            </div>
            <div className="flex flex-wrap gap-2">{children}</div>
        </section>
    );
}

interface ActProps {
    href: string;
    label: string;
    method?: 'post' | 'delete';
    variant?: 'outline' | 'destructive';
}

function Act({ href, label, method = 'post', variant = 'outline' }: ActProps) {
    const [busy, setBusy] = useState(false);
    const [refused, setRefused] = useState('');

    const act = () =>
        router.visit(href, {
            method,
            preserveScroll: true,
            onStart: () => {
                setBusy(true);
                setRefused('');
            },
            onFinish: () => setBusy(false),
            onError: (errors) => setRefused(Object.values(errors).join(' ')),
        });

    return (
        <div className="grid gap-1">
            <Button size="sm" variant={variant} disabled={busy} onClick={act} className="w-fit">
                {label}
            </Button>
            {refused && (
                <p role="alert" className="max-w-60 text-xs text-destructive">
                    {refused}
                </p>
            )}
        </div>
    );
}

interface AddressFormProps {
    page: string;
    address: Address;
    countries: string[];
    regions: Regions;
    close: () => void;
}

function AddressForm({ page, address, countries, regions, close }: AddressFormProps) {
    const form = useForm({ address });
    const errors = form.errors as Record<string, string | undefined>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(`${page}/address`, { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4 text-sm">
            <AddressFields
                kind="shipping"
                legend="Where your next orders go"
                address={form.data.address}
                countries={countries}
                regions={regions}
                errorOf={(key) => errors[`address.${key}`]}
                onChange={(changed) => form.setData('address', changed)}
            />
            {errors.subscription && (
                <p role="alert" className="text-destructive">
                    {errors.subscription}
                </p>
            )}
            <Button disabled={form.processing} className="w-fit">
                Save address
            </Button>
        </form>
    );
}
