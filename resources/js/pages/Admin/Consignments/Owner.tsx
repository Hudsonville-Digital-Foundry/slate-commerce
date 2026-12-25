import { Link, useForm } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { EditDialog, Empty, Notice, PageHeader, Pager, Status } from '@/components/admin';
import { MoneyField, SelectField, TextField } from '@/components/field';
import { CustomerField, personOf } from '@/components/lookups';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { type Consignment, stateOf } from '@/lib/consignment';
import { formatDate, useMoney } from '@/lib/money';
import { newKey } from '@/lib/utils';
import type { Customer, Paginated } from '@/types';

interface Entry {
    id: number;
    order_id: number | null;
    kind: 'sale' | 'return' | 'payout' | 'adjusted';
    quantity: number;
    amount: number;
    note: string;
    payable_at: string;
    happened_at: string;
    user?: { name: string } | null;
}

interface Props {
    customer: Customer;
    balance: { owed: number; payable: number };
    entries: Paginated<Entry>;
    consignments: Consignment[];
}

function describe({ kind, note, quantity }: Entry) {
    switch (kind) {
        case 'sale':
            return `Sold ${quantity} × ${note}`;
        case 'return':
            return quantity < 0 ? `${-quantity} × ${note} came back` : `Less for ${note}`;
        default:
            return note;
    }
}

export default function Owner({ customer, balance, entries, consignments }: Props) {
    const { money } = useMoney();
    const person = personOf(customer);

    return (
        <>
            <PageHeader
                title={person.name || person.email || 'Owner'}
                back={{ href: '/admin/consignors', label: 'Pay owners' }}
            />
            {balance.owed < 0 && (
                <Notice>
                    Something came back after you paid for it. The next sales make up for the {money(-balance.owed)}.
                </Notice>
            )}
            <div className="grid items-start gap-6 lg:grid-cols-3">
                <div className="grid gap-4 lg:col-span-2">
                    {entries.data.length === 0 ? (
                        <Empty title="Nothing sold yet">Sales show up here within a few minutes.</Empty>
                    ) : (
                        <Card>
                            <CardContent>
                                <ul className="divide-y text-sm">
                                    {entries.data.map((entry) => (
                                        <li
                                            key={entry.id}
                                            className="flex justify-between gap-4 py-3 first:pt-0 last:pb-0"
                                        >
                                            <div className="min-w-0">
                                                <p className="font-medium break-words">{describe(entry)}</p>
                                                <p className="text-muted-foreground">
                                                    {[
                                                        formatDate(entry.happened_at),
                                                        entry.user && `by ${entry.user.name}`,
                                                        entry.kind === 'sale' &&
                                                            new Date(entry.payable_at) > new Date() &&
                                                            `to pay from ${formatDate(entry.payable_at)}`,
                                                    ]
                                                        .filter(Boolean)
                                                        .join(', ')}
                                                    {entry.order_id && (
                                                        <>
                                                            {', '}
                                                            <Link
                                                                href={`/admin/orders/${entry.order_id}`}
                                                                className="underline"
                                                            >
                                                                order
                                                            </Link>
                                                        </>
                                                    )}
                                                </p>
                                            </div>
                                            <p className="tabular-nums">
                                                {entry.amount > 0 && '+'}
                                                {money(entry.amount)}
                                            </p>
                                        </li>
                                    ))}
                                </ul>
                            </CardContent>
                        </Card>
                    )}
                    <Pager page={entries} />
                </div>
                <div className="grid gap-6">
                    <Card>
                        <CardContent className="grid gap-4 text-sm">
                            <dl className="grid grid-cols-[1fr_auto] gap-2 tabular-nums">
                                <dt>To pay now</dt>
                                <dd className="text-right text-lg font-semibold">{money(balance.payable)}</dd>
                                <dt className="text-muted-foreground">In all</dt>
                                <dd className="text-right">{money(balance.owed)}</dd>
                            </dl>
                            <div className="flex flex-wrap gap-2">
                                {balance.owed > 0 && (
                                    <EditDialog title="Pay the owner" trigger={<Button>Pay</Button>}>
                                        {(close) => (
                                            <PayoutForm id={customer.id} amount={balance.payable} close={close} />
                                        )}
                                    </EditDialog>
                                )}
                                <EditDialog
                                    title="Correct what you owe"
                                    trigger={<Button variant="outline">Correct</Button>}
                                >
                                    {(close) => <CorrectionForm id={customer.id} close={close} />}
                                </EditDialog>
                            </div>
                        </CardContent>
                    </Card>
                    <Card>
                        <CardContent>
                            <CustomerField person={person} />
                        </CardContent>
                    </Card>
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>Agreements</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent>
                            <ul className="grid gap-2 text-sm">
                                {consignments.map((agreement) => (
                                    <li key={agreement.id} className="flex items-center justify-between gap-3">
                                        <Link href={`/admin/consignments/${agreement.id}`} className="underline">
                                            {agreement.number}
                                        </Link>
                                        <Status value={stateOf(agreement)} />
                                    </li>
                                ))}
                            </ul>
                        </CardContent>
                    </Card>
                </div>
            </div>
        </>
    );
}

function PayoutForm({ id, amount, close }: { id: number; amount: number; close: () => void }) {
    const { currency } = useMoney();
    const [key] = useState(newKey);
    const form = useForm({ key, method: 'check', amount, note: '' });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`/admin/consignors/${id}/payouts`, { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <SelectField
                label="How"
                value={form.data.method}
                error={form.errors.method}
                options={[
                    ['check', 'Check'],
                    ['cash', 'Cash'],
                    ['credit', 'Store credit'],
                ]}
                onChange={(method) => form.setData('method', method)}
            />
            <MoneyField
                label="Amount"
                currency={currency}
                value={form.data.amount}
                error={form.errors.amount}
                onChange={(value) => form.setData('amount', value)}
            />
            <TextField
                label="Note (optional)"
                help="Such as the number of the check."
                maxLength={255}
                value={form.data.note}
                error={form.errors.note}
                onChange={(note) => form.setData('note', note)}
            />
            <p className="text-sm text-muted-foreground">
                {form.data.method === 'credit'
                    ? 'Slate adds this to their store credit.'
                    : 'Slate only writes this down. You hand over the money yourself.'}
            </p>
            <Button disabled={form.processing} className="w-fit">
                Save payout
            </Button>
        </form>
    );
}

function CorrectionForm({ id, close }: { id: number; close: () => void }) {
    const { currency } = useMoney();
    const [key] = useState(newKey);
    const form = useForm({ direction: 'more', amount: 0, note: '' });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform(({ direction, amount, note }) => ({
            key,
            amount: direction === 'more' ? amount : -amount,
            note,
        }));
        form.post(`/admin/consignors/${id}/corrections`, { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <SelectField
                label="You owe them"
                value={form.data.direction}
                options={[
                    ['more', 'More'],
                    ['less', 'Less, such as for a fee'],
                ]}
                onChange={(direction) => form.setData('direction', direction)}
            />
            <MoneyField
                label="Amount"
                currency={currency}
                value={form.data.amount}
                error={form.errors.amount}
                onChange={(amount) => form.setData('amount', amount)}
            />
            <TextField
                label="Why"
                required
                maxLength={255}
                value={form.data.note}
                error={form.errors.note}
                onChange={(note) => form.setData('note', note)}
            />
            <Button disabled={form.processing} className="w-fit">
                Save
            </Button>
        </form>
    );
}
