import { Head, router, useForm } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { CheckoutPage, Totals } from '@/components/checkout';
import { Button } from '@/components/ui/button';
import { formatDate, formatMoney } from '@/lib/money';
import type { Repair as FullRepair } from '@/lib/repairs';

interface Props {
    token: string;
    repair: Pick<
        FullRepair,
        | 'number'
        | 'status'
        | 'device'
        | 'problem'
        | 'belongings'
        | 'due_at'
        | 'currency'
        | 'deposit'
        | 'items'
        | 'tax_pending'
    > & { subtotal: number; tax_total: number; total: number; paid: number };
    /** What the customer can pay now. */
    due: number;
    due_is_deposit: boolean;
    payments: { id: string; label: string }[];
    terms: string;
    store: { name: string; url: string };
}

const news: Record<FullRepair['status'], [title: string, text: string]> = {
    received: ['We have your device', "We'll let you know what we find, and what it costs."],
    estimated: ['Can we start?', 'This is what the repair costs. We start once you approve it.'],
    working: ["We're working on it", "We'll let you know when it's ready."],
    waiting_for_parts: ["We're waiting for parts", "We go on as soon as they're here."],
    ready: ["It's ready", 'You can come and pick it up.'],
    picked_up: ['All done', 'Thank you for bringing it to us.'],
    canceled: ['This repair was canceled', 'Get in touch with us if you have any questions.'],
};

export default function Show({ token, repair, due, due_is_deposit: isDeposit, payments, terms, store }: Props) {
    const money = (amount: number) => formatMoney(amount, repair.currency);
    const [title, text] = news[repair.status];
    const facts = [
        ['Device', repair.device],
        ['Problem', repair.problem],
        ['Came with', repair.belongings],
        ['Promised for', repair.due_at ? formatDate(repair.due_at) : ''],
    ].filter(([, value]) => value);

    return (
        <CheckoutPage store={store}>
            <Head title={`Repair ${repair.number}`} />
            <main className="mx-auto grid max-w-xl gap-6 px-4 py-10 text-sm">
                <div className="grid gap-2">
                    <p className="text-muted-foreground">Repair {repair.number}</p>
                    <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
                    <p>{text}</p>
                </div>
                <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
                    {facts.map(([name, value]) => (
                        <div key={name} className="contents">
                            <dt className="text-muted-foreground">{name}</dt>
                            <dd className="break-words whitespace-pre-line">{value}</dd>
                        </div>
                    ))}
                </dl>
                {repair.items.length > 0 && (
                    <div className="grid gap-5 rounded-xl border bg-canvas p-5">
                        <ul className="grid gap-3">
                            {repair.items.map((item) => (
                                <li key={item.id} className="flex justify-between gap-4">
                                    <span>
                                        {item.title}
                                        {item.quantity > 1 && ` × ${item.quantity}`}
                                    </span>
                                    <span className="tabular-nums">{money(item.price * item.quantity)}</span>
                                </li>
                            ))}
                        </ul>
                        <Totals
                            rows={[['Tax', repair.tax_pending ? 'To be added' : money(repair.tax_total)]]}
                            total={money(repair.total)}
                        />
                        {repair.paid > 0 && (
                            <p className="flex justify-between tabular-nums">
                                <span>Paid</span> <span>{money(repair.paid)}</span>
                            </p>
                        )}
                    </div>
                )}
                {repair.status === 'estimated' && <Answer token={token} repair={repair} terms={terms} />}
                {due > 0 && payments.length > 0 && (
                    <Payment
                        key={due}
                        token={token}
                        amount={due}
                        label={`Pay ${isDeposit ? 'the deposit of ' : ''}${money(due)}`}
                        payments={payments}
                    />
                )}
                {due > 0 && payments.length === 0 && (
                    <p>
                        {isDeposit ? 'We ask for a deposit of' : 'You can pay'} {money(due)}{' '}
                        {isDeposit ? 'before we start. You can pay it in the store.' : 'when you pick it up.'}
                    </p>
                )}
            </main>
        </CheckoutPage>
    );
}

function Answer({ token, repair, terms }: Pick<Props, 'token' | 'repair' | 'terms'>) {
    const [refused, setRefused] = useState('');
    const [busy, setBusy] = useState(false);

    const answer = (approved: boolean) =>
        router.post(
            `/repairs/${token}/answer`,
            { approved, total: repair.total },
            {
                onStart: () => setBusy(true),
                onFinish: () => setBusy(false),
                onError: (errors) => setRefused(Object.values(errors).join(' ')),
            },
        );

    return (
        <section className="grid gap-4" aria-label="Your answer">
            {repair.deposit > repair.paid && (
                <p>We ask for a deposit of {formatMoney(repair.deposit, repair.currency)}. You can pay it next.</p>
            )}
            {terms && <p className="whitespace-pre-line text-muted-foreground">{terms}</p>}
            {refused && (
                <p role="alert" className="text-destructive">
                    {refused}
                </p>
            )}
            <div className="flex flex-wrap gap-2">
                <Button disabled={busy} onClick={() => answer(true)}>
                    Approve {formatMoney(repair.total, repair.currency)}
                </Button>
                <Button disabled={busy} variant="outline" onClick={() => answer(false)}>
                    Don't repair it
                </Button>
            </div>
        </section>
    );
}

interface PaymentProps {
    token: string;
    amount: number;
    label: string;
    payments: Props['payments'];
}

function Payment({ token, amount, label, payments }: PaymentProps) {
    const form = useForm({ provider: payments[0].id, amount });
    const errors = Object.values(form.errors).join(' ');

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`/repairs/${token}/payments`);
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            {payments.length > 1 && (
                <fieldset className="grid gap-2">
                    <legend className="mb-3 text-base font-semibold">Payment</legend>
                    {payments.map((payment) => (
                        <label
                            key={payment.id}
                            className="flex cursor-pointer items-center gap-3 rounded-md border p-3 hover:bg-muted/50 has-checked:border-brand-strong has-checked:bg-accent/50 has-focus-visible:ring-[3px] has-focus-visible:ring-ring/50"
                        >
                            <input
                                type="radio"
                                name="provider"
                                checked={payment.id === form.data.provider}
                                onChange={() => form.setData('provider', payment.id)}
                                className="accent-brand-strong outline-none"
                            />
                            {payment.label}
                        </label>
                    ))}
                </fieldset>
            )}
            {errors && (
                <p role="alert" className="text-destructive">
                    {errors}
                </p>
            )}
            <Button disabled={form.processing} className="w-fit">
                {label}
            </Button>
        </form>
    );
}
