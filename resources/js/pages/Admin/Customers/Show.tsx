import { Link, router, useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { ChangedWith, EditDialog, Empty, PageHeader, Pager } from '@/components/admin';
import { StoreCredit } from '@/components/store-credit';
import { TextAreaField } from '@/components/field';
import { personOf } from '@/components/lookups';
import { OrdersTable } from '@/components/orders-table';
import { Stars } from '@/components/stars';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { useCan } from '@/lib/access';
import { customerLabel, customerNumber } from '@/lib/customers';
import { formatDate } from '@/lib/money';
import { formatPoints } from '@/lib/rewards';
import { AddressLines } from '@/pages/Admin/Orders/Show';
import type { CreditEntry, Customer, Order, Paginated, Review } from '@/types';

interface Phone {
    store_id: number;
    phone: string;
    status: 'joined' | 'invited' | 'stopped';
    since: string | null;
}

interface Props {
    customer: Customer;
    /** Null for people who can't see orders. */
    orders: Paginated<Order> | null;
    reviews: Review[];
    /** Whether they get the marketing emails of each store. */
    subscriptions: Subscription[];
    /** The latest changes to their store credit. */
    credit: CreditEntry[];
    /** What they have in the store that staff are working on. */
    points: number;
    /** Their numbers that joined, stopped, or were asked about texts, in every store. */
    phones: Phone[];
    /** Whether Slate can send texts. */
    texting: boolean;
}

interface Subscription {
    store_id: number;
    store: string;
    subscribed: boolean;
    /** Why this address gets no marketing emails, or empty. */
    suppression: string;
}

const suppressions: Record<string, string> = {
    unsubscribed: 'Unsubscribed from marketing emails',
    bounced: "Emails to this address don't arrive",
    complained: 'Marked an email as spam, so Slate sends no more marketing emails',
};

export default function Show({ customer, orders, reviews, subscriptions, credit, points, phones, texting }: Props) {
    const { stores = [], desks } = usePage().props;
    const can = useCan();
    const rewards = can('rewards.view') && desks?.includes('rewards');
    const form = useForm({ note: customer.note });
    const label = customerLabel(personOf(customer));
    const number = customerNumber(customer.id);

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(`/admin/customers/${customer.id}`);
    };

    return (
        <>
            <PageHeader
                title={label}
                description={label === number ? undefined : number}
                back={{ href: '/admin/customers', label: 'Customers' }}
            >
                {customer.email && can('orders.create') && (
                    <Button asChild variant="outline">
                        <Link href={`/admin/orders/create?customer=${customer.id}`}>Enter an order</Link>
                    </Button>
                )}
            </PageHeader>
            <div className="grid items-start gap-6 lg:grid-cols-3">
                {orders && (
                    <Card className="lg:col-span-2">
                        <CardContent className="grid gap-4">
                            {orders.data.length > 0 ? (
                                <OrdersTable orders={orders.data} compact />
                            ) : (
                                <Empty>No orders yet.</Empty>
                            )}
                            <Pager page={orders} />
                        </CardContent>
                    </Card>
                )}
                <div className="grid gap-6">
                    <ChangedWith permission="credit.change">
                        <StoreCredit customer={customer} entries={credit} />
                    </ChangedWith>
                    {rewards && (
                        <Card>
                            <CardContent className="flex flex-wrap items-center justify-between gap-3">
                                <p className="font-medium tabular-nums">{formatPoints(points)}</p>
                                <Button asChild variant="outline" size="sm">
                                    <Link href={`/admin/rewards/customers/${customer.id}`}>Rewards</Link>
                                </Button>
                            </CardContent>
                        </Card>
                    )}
                    <Card>
                        <CardContent className="grid gap-4 text-sm">
                            {customer.email && <p className="break-all">{customer.email}</p>}
                            {customer.phone && <p>{customer.phone}</p>}
                            {customer.company && (
                                <p>
                                    Buys for{' '}
                                    {can('wholesale.view') && desks?.includes('wholesale') ? (
                                        <Link
                                            href={`/admin/wholesale/accounts/${customer.company.id}`}
                                            className="underline"
                                        >
                                            {customer.company.name}
                                        </Link>
                                    ) : (
                                        `${customer.company.name}${desks?.includes('wholesale') ? '' : ', at the usual prices while Wholesale is off'}`
                                    )}
                                </p>
                            )}
                            {customer.addresses
                                .toSorted((a, b) => Number(b.is_default) - Number(a.is_default))
                                .map((address) => (
                                    <div key={address.id}>
                                        {address.is_default && customer.addresses.length > 1 && (
                                            <p className="text-muted-foreground">Default address</p>
                                        )}
                                        <AddressLines address={address} />
                                    </div>
                                ))}
                            {stores.map((store) => {
                                const subscription = subscriptions.find((s) => s.store_id === store.id);

                                return (
                                    <div key={store.id} className="grid justify-items-start gap-2">
                                        {stores.length > 1 && <p className="text-muted-foreground">{store.name}</p>}
                                        {subscription && (
                                            <MarketingEmails
                                                customer={customer}
                                                subscription={subscription}
                                                named={stores.length > 1}
                                            />
                                        )}
                                        {(texting || phones.length > 0) && (
                                            <Texts phones={phones.filter((phone) => phone.store_id === store.id)} />
                                        )}
                                    </div>
                                );
                            })}
                            <p>
                                {customer.signed_in_at
                                    ? `Last signed in on ${formatDate(customer.signed_in_at)}`
                                    : 'Has never signed in to an account'}
                            </p>
                            {reviews.length > 0 && (
                                <div className="grid gap-2">
                                    <p className="text-muted-foreground">Reviews</p>
                                    {reviews.map((review) => (
                                        <Link
                                            key={review.id}
                                            href={`/admin/reviews?search=${encodeURIComponent(review.product?.title ?? '')}`}
                                            className="flex flex-wrap items-center gap-2 underline-offset-4 hover:underline"
                                        >
                                            <Stars rating={review.rating} />
                                            {review.product?.title}
                                        </Link>
                                    ))}
                                </div>
                            )}
                            <ChangedWith permission="customers.edit">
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
                            </ChangedWith>
                        </CardContent>
                    </Card>
                </div>
            </div>
        </>
    );
}

const texts: Record<Phone['status'], string> = {
    joined: 'Gets texts',
    invited: "Was asked about texts, but hasn't replied",
    stopped: 'Stopped texts',
};

/** Their numbers in one store. */
function Texts({ phones }: { phones: Phone[] }) {
    if (phones.length === 0) {
        return <p>Hasn&apos;t asked for texts</p>;
    }

    return phones.map(({ phone, status, since }) => (
        <p key={phone}>
            {texts[status]}: {phone}
            {since && <span className="block text-muted-foreground">{formatDate(since)}</span>}
        </p>
    ));
}

interface MarketingEmailsProps {
    customer: Customer;
    subscription: Subscription;
    /** Whether the question has to say which store it is about. */
    named: boolean;
}

function MarketingEmails({ customer, subscription, named }: MarketingEmailsProps) {
    const { subscribed, suppression } = subscription;
    const changes = useCan()('customers.edit');
    const path = `/admin/customers/${customer.id}/subscription`;

    return (
        <>
            <p>
                {subscribed
                    ? 'Wants marketing emails'
                    : suppression
                      ? suppressions[suppression]
                      : 'Has not agreed to marketing emails'}
            </p>
            {subscribed && changes && (
                <Button
                    variant="outline"
                    size="sm"
                    onClick={() =>
                        router.put(
                            path,
                            { store_id: subscription.store_id, subscribed: false },
                            { preserveScroll: true },
                        )
                    }
                >
                    Unsubscribe
                </Button>
            )}
            {!subscribed && changes && suppression !== 'complained' && (
                <EditDialog
                    title={named ? `Subscribe this customer to ${subscription.store}?` : 'Subscribe this customer?'}
                    trigger={
                        <Button variant="outline" size="sm">
                            Subscribe
                        </Button>
                    }
                >
                    {(close) => (
                        <div className="grid gap-4 text-sm">
                            <p>Only do this if they asked you to. Slate keeps a record that staff subscribed them.</p>
                            <Button
                                onClick={() =>
                                    router.put(
                                        path,
                                        { store_id: subscription.store_id, subscribed: true },
                                        { preserveScroll: true, onSuccess: close },
                                    )
                                }
                            >
                                They asked for it
                            </Button>
                        </div>
                    )}
                </EditDialog>
            )}
        </>
    );
}
