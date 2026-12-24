import { Link, useForm } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { EditDialog } from '@/components/admin';
import { MoneyField, SelectField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { formatDate, useMoney } from '@/lib/money';
import { newKey } from '@/lib/utils';
import type { CreditEntry, Customer } from '@/types';

export function StoreCredit({ customer, entries }: { customer: Customer; entries: CreditEntry[] }) {
    const { money } = useMoney();

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Store credit</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4 text-sm">
                <p className="text-2xl font-semibold tabular-nums">{money(customer.store_credit)}</p>
                {customer.store_credit < 0 && (
                    <p className="text-destructive">
                        This customer spent more than they had, probably in two places at once. Ask them for the
                        difference, or correct it.
                    </p>
                )}
                <EditDialog
                    title="Change store credit"
                    trigger={
                        <Button variant="outline" size="sm" className="w-fit">
                            Use or change credit
                        </Button>
                    }
                >
                    {(close) => <CreditForm customer={customer} close={close} />}
                </EditDialog>
                {entries.length > 0 && (
                    <ul className="grid max-h-80 gap-3 overflow-y-auto border-t pt-4">
                        {entries.map((entry) => (
                            <li key={entry.id} className="flex justify-between gap-3">
                                <div className="min-w-0">
                                    {entry.order_id ? (
                                        <Link href={`/admin/orders/${entry.order_id}`} className="underline">
                                            {entry.note}
                                        </Link>
                                    ) : (
                                        <p className="break-words">{entry.note}</p>
                                    )}
                                    <p className="text-muted-foreground">
                                        {[formatDate(entry.happened_at), entry.user && `by ${entry.user.name}`]
                                            .filter(Boolean)
                                            .join(', ')}
                                    </p>
                                </div>
                                <p className="tabular-nums">
                                    {entry.amount > 0 && '+'}
                                    {money(entry.amount)}
                                </p>
                            </li>
                        ))}
                    </ul>
                )}
            </CardContent>
        </Card>
    );
}

const changes = {
    used: { label: 'They spent it in the store', kind: 'used', sign: -1, help: 'Such as the number of the sale.' },
    add: { label: 'Add credit', kind: 'adjusted', sign: 1, help: 'Why they get it.' },
    remove: { label: 'Take credit away', kind: 'adjusted', sign: -1, help: 'Why you take it away.' },
};

function CreditForm({ customer, close }: { customer: Customer; close: () => void }) {
    const { currency } = useMoney();
    const [key] = useState(newKey);
    const form = useForm({ change: 'used' as keyof typeof changes, amount: 0, note: '' });
    const change = changes[form.data.change];

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform(({ amount, note }) => ({ key, kind: change.kind, amount: amount * change.sign, note }));
        form.post(`/admin/customers/${customer.id}/credit`, { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <SelectField
                label="What happened"
                value={form.data.change}
                options={Object.entries(changes).map(([value, { label }]) => [value, label])}
                onChange={(value) => form.setData('change', value as keyof typeof changes)}
            />
            <MoneyField
                label="Amount"
                currency={currency}
                value={form.data.amount}
                error={form.errors.amount}
                onChange={(amount) => form.setData('amount', amount)}
            />
            <TextField
                label="Note"
                help={change.help}
                maxLength={255}
                required
                value={form.data.note}
                error={form.errors.note}
                onChange={(note) => form.setData('note', note)}
            />
            <Button disabled={form.processing || form.data.amount === 0} className="w-fit">
                Save
            </Button>
        </form>
    );
}
