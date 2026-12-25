import { Head, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { SelectField, TextField } from '@/components/field';
import { PaymentChoice, type PaymentOption } from '@/components/payments';
import { EventFacts, TicketsPage } from '@/components/tickets';
import { Button } from '@/components/ui/button';
import type { PublicDate } from '@/lib/events';
import { formatMoney } from '@/lib/money';

interface Props {
    id: number;
    event: PublicDate;
    /** For one ticket. Zero is free. */
    price: number;
    taxed: boolean;
    currency: string;
    per_booking: number;
    /** Null without a limit. */
    seats_left: number | null;
    payments: PaymentOption[];
    store: { name: string; url: string };
}

export default function Create(props: Props) {
    const { event, price, seats_left: left, payments, store } = props;

    return (
        <TicketsPage store={store}>
            <Head title={`Tickets for ${event.title}`} />
            <EventFacts event={event} />
            {event.canceled ? (
                <p>This date is canceled.</p>
            ) : event.over ? (
                <p>This is over already.</p>
            ) : left === 0 ? (
                <p>There are no seats left. Somebody may still give theirs back, so check again closer to the day.</p>
            ) : price > 0 && payments.length === 0 ? (
                <p>You can't buy tickets online right now. Please get in touch with us.</p>
            ) : (
                <BookingForm {...props} />
            )}
        </TicketsPage>
    );
}

function BookingForm({ id, price, taxed, currency, per_booking: most, seats_left: left, payments }: Props) {
    const form = useForm({ name: '', email: '', quantity: 1, provider: payments[0]?.id ?? '', price });
    const { data, processing } = form;
    const errors = form.errors as Record<string, string | undefined>;
    const choices = Array.from({ length: Math.min(most, left ?? most) }, (_, index) => String(index + 1));
    const other = [errors.price, errors.provider, errors.customer, errors.cart].filter(Boolean).join(' ');

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`/book/${id}`);
    };

    return (
        <form onSubmit={submit} className="grid gap-5">
            <p className="text-base font-semibold">
                {price > 0 ? `${formatMoney(price, currency)} each` : 'Free'}
                {left !== null && left <= 20 && (
                    <span className="font-normal text-muted-foreground">, {left} left</span>
                )}
            </p>
            <SelectField
                label="Tickets"
                value={String(data.quantity)}
                error={errors.quantity}
                options={choices}
                onChange={(quantity) => form.setData('quantity', Number(quantity))}
            />
            <TextField
                label="Your name"
                autoComplete="name"
                required
                value={data.name}
                error={errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <TextField
                label="Email address"
                type="email"
                autoComplete="email"
                required
                help="We send your tickets here."
                value={data.email}
                error={errors.email}
                onChange={(email) => form.setData('email', email)}
            />
            <PaymentChoice
                payments={payments}
                value={data.provider}
                onChange={(provider) => form.setData('provider', provider)}
            />
            {taxed && price > 0 && (
                <p className="text-muted-foreground">Sales tax is added. You see the total before you pay.</p>
            )}
            {other && (
                <p role="alert" className="text-destructive">
                    {other}
                </p>
            )}
            <Button disabled={processing} className="w-fit">
                {price > 0
                    ? `Pay ${formatMoney(price * data.quantity, currency)}${taxed ? ' plus tax' : ''}`
                    : data.quantity > 1
                      ? 'Get your tickets'
                      : 'Get your ticket'}
            </Button>
        </form>
    );
}
