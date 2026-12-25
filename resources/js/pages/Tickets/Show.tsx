import { Head, router } from '@inertiajs/react';
import { useState } from 'react';

import { EventFacts, TicketsPage } from '@/components/tickets';
import { Button } from '@/components/ui/button';
import type { PublicDate } from '@/lib/events';

interface Props {
    token: string;
    event: PublicDate;
    status: 'pending' | 'confirmed' | 'canceled';
    name: string;
    tickets: { id: number; code: string; checked_in_at: string | null }[];
    /** The wallets that the store linked. */
    wallets: { apple: boolean; google: boolean };
    /** Where they can still pay, or empty. */
    payment_url: string;
    free: boolean;
    store: { name: string; url: string };
}

export default function Show({ token, event, status, name, tickets, wallets, payment_url: pay, free, store }: Props) {
    const good = status === 'confirmed' && !event.canceled;

    return (
        <TicketsPage store={store}>
            <Head title={`Your tickets for ${event.title}`} />
            <EventFacts event={event} />
            {status === 'canceled' && <p>These tickets are canceled, so they don't let anyone in.</p>}
            {status !== 'canceled' && event.canceled && (
                <p role="alert" className="rounded-lg bg-danger-soft p-3 text-destructive">
                    We're sorry, but this date is canceled. Get in touch with us if you have any questions.
                </p>
            )}
            {status === 'pending' && (
                <div className="grid justify-items-start gap-3">
                    <p>
                        We're holding your seats, but we don't have your payment yet. If you just paid, reload this page
                        in a moment.
                    </p>
                    {pay && (
                        <Button asChild>
                            <a href={pay}>Go to the payment</a>
                        </Button>
                    )}
                </div>
            )}
            {good && (
                <>
                    {!event.over && (
                        <p>
                            Show the code at the door, on your phone or on paper. We emailed you a link to this page
                            too.
                        </p>
                    )}
                    <ul className="grid gap-4">
                        {tickets.map((ticket, index) => (
                            <li
                                key={ticket.id}
                                className="grid justify-items-center gap-3 rounded-xl border bg-card p-5"
                            >
                                <p className="font-medium">
                                    {name}
                                    {tickets.length > 1 && `, ticket ${index + 1} of ${tickets.length}`}
                                </p>
                                <img
                                    src={`/tickets/${token}/codes/${ticket.id}`}
                                    alt={`Code ${ticket.code}`}
                                    className="size-52 rounded-md bg-white"
                                />
                                <p className="font-mono text-xs text-muted-foreground">{ticket.code}</p>
                                {ticket.checked_in_at ? (
                                    <p>You're in. Have fun!</p>
                                ) : (
                                    !event.over && (
                                        <div className="flex flex-wrap justify-center gap-2">
                                            {wallets.apple && (
                                                <Button asChild variant="outline">
                                                    <a href={`/tickets/${token}/passes/${ticket.id}/apple`}>
                                                        Add to Apple Wallet
                                                    </a>
                                                </Button>
                                            )}
                                            {wallets.google && (
                                                <Button asChild variant="outline">
                                                    <a href={`/tickets/${token}/passes/${ticket.id}/google`}>
                                                        Add to Google Wallet
                                                    </a>
                                                </Button>
                                            )}
                                        </div>
                                    )
                                )}
                            </li>
                        ))}
                    </ul>
                    {free && !event.over && tickets.every((ticket) => !ticket.checked_in_at) && (
                        <GiveBack token={token} />
                    )}
                </>
            )}
        </TicketsPage>
    );
}

function GiveBack({ token }: { token: string }) {
    const [asking, setAsking] = useState(false);
    const [busy, setBusy] = useState(false);

    if (!asking) {
        return (
            <button
                type="button"
                className="w-fit text-muted-foreground underline underline-offset-4"
                onClick={() => setAsking(true)}
            >
                Can't make it?
            </button>
        );
    }

    return (
        <div className="grid justify-items-start gap-3">
            <p>No problem. Give your tickets back, and someone else can come instead.</p>
            <div className="flex flex-wrap gap-2">
                <Button
                    variant="outline"
                    disabled={busy}
                    onClick={() =>
                        router.post(`/tickets/${token}/cancellation`, undefined, {
                            onStart: () => setBusy(true),
                            onFinish: () => setBusy(false),
                        })
                    }
                >
                    Give them back
                </Button>
                <Button variant="ghost" onClick={() => setAsking(false)}>
                    I'm still coming
                </Button>
            </div>
        </div>
    );
}
