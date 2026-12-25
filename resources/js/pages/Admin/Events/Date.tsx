import { Link, router, useForm, usePage } from '@inertiajs/react';
import { ScanLine, Ticket as TicketIcon } from 'lucide-react';
import type { FormEvent } from 'react';

import { Confirm, EditDialog, Empty, Notice, PageHeader, Status } from '@/components/admin';
import { DateForm } from '@/components/events';
import { TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { type CalendarDate, span, when } from '@/lib/events';
import { useMoney } from '@/lib/money';

interface Booking {
    id: number;
    name: string;
    email: string;
    status: 'pending' | 'confirmed' | 'canceled';
    /** Where they have their tickets. */
    url: string;
    tickets: { id: number; code: string; canceled_at: string | null; checked_in_at: string | null }[];
    order_id: number | null;
    order_number: string;
    /** What they paid, without what they got back. */
    paid: number;
}

interface Props {
    date: CalendarDate;
    seats: number | null;
    event_seats: number | null;
    bookings: Booking[];
}

export default function EventDate({ date, seats, event_seats: usual, bookings }: Props) {
    const role = usePage().props.auth?.role;
    const manages = role === 'owner' || role === 'manager';
    const path = `/admin/events/dates/${date.id}`;
    const ticketed = date.admission === 'tickets';
    const owed = bookings.filter(({ paid }) => paid > 0).length;

    return (
        <>
            <PageHeader
                title={date.title}
                description={[span(date.starts_at, date.ends_at, date.time_zone), date.place]
                    .filter(Boolean)
                    .join(', ')}
                back={{ href: '/admin/events', label: 'Events' }}
            >
                {manages && (
                    <>
                        {date.canceled ? (
                            <Button
                                variant="outline"
                                onClick={() => router.delete(`${path}/cancellation`, { preserveScroll: true })}
                            >
                                Hold it after all
                            </Button>
                        ) : (
                            !date.over && (
                                <>
                                    <Confirm
                                        label="Cancel this date"
                                        question={
                                            date.taken > 0
                                                ? 'Cancel this date? Everyone with a ticket gets an email.'
                                                : 'Cancel this date?'
                                        }
                                        method="post"
                                        href={`${path}/cancellation`}
                                    />
                                    <EditDialog
                                        title="Change this date"
                                        trigger={<Button variant="outline">Change this date</Button>}
                                    >
                                        {(close) => (
                                            <DateForm
                                                path={path}
                                                method="put"
                                                startsAt={date.starts_at}
                                                endsAt={date.ends_at}
                                                seats={ticketed ? { own: seats, usual } : undefined}
                                                onSaved={close}
                                            />
                                        )}
                                    </EditDialog>
                                </>
                            )
                        )}
                        <Button asChild variant="outline">
                            <Link href={`/admin/website/articles/${date.article_id}`}>Edit the event</Link>
                        </Button>
                    </>
                )}
                {ticketed && !date.canceled && !date.over && (
                    <Button asChild>
                        <a href={`/admin/check-in/${date.id}`}>
                            <ScanLine aria-hidden /> Check in
                        </a>
                    </Button>
                )}
            </PageHeader>
            {!date.public && <Notice>Nobody sees this on your site yet, because the event isn't published.</Notice>}
            {date.canceled && (
                <Notice>
                    This date is canceled.{' '}
                    {owed > 0 &&
                        `${owed === 1 ? 'One person' : `${owed} people`} paid for it. Open each order below to give the money back.`}
                </Notice>
            )}
            {ticketed ? (
                <>
                    <div className="flex flex-wrap items-center justify-between gap-3">
                        <p className="text-sm">
                            {date.taken} {date.taken === 1 ? 'ticket' : 'tickets'}
                            {date.left !== null && `, ${date.left} left`}, {date.checked_in} checked in
                        </p>
                        {!date.canceled && !date.over && (
                            <EditDialog
                                title="Add someone"
                                trigger={
                                    <Button variant="outline" size="sm">
                                        Add someone
                                    </Button>
                                }
                            >
                                {(close) => <GuestForm path={`${path}/bookings`} onSaved={close} />}
                            </EditDialog>
                        )}
                    </div>
                    <Bookings bookings={bookings} manages={manages} />
                </>
            ) : (
                <Empty icon={TicketIcon} title="Open to anyone">
                    Nobody has to sign up for this, so there's no list. If you want one, choose tickets when you edit
                    the event. They can be free.
                </Empty>
            )}
        </>
    );
}

function Bookings({ bookings, manages }: { bookings: Booking[]; manages: boolean }) {
    const { money } = useMoney();

    if (bookings.length === 0) {
        return (
            <Empty icon={TicketIcon} title="Nobody yet">
                People who get a ticket show up here.
            </Empty>
        );
    }

    return (
        <div className="overflow-x-auto rounded-lg border bg-card">
            <Table>
                <TableHeader>
                    <TableRow>
                        <TableHead>Name</TableHead>
                        <TableHead>Tickets</TableHead>
                        <TableHead>Paid</TableHead>
                        <TableHead />
                    </TableRow>
                </TableHeader>
                <TableBody>
                    {bookings.map((booking) => {
                        const good = booking.tickets.filter((ticket) => !ticket.canceled_at);

                        return (
                            <TableRow key={booking.id} className="align-top">
                                <TableCell className="min-w-40 whitespace-normal">
                                    <a
                                        href={booking.url}
                                        target="_blank"
                                        rel="noreferrer"
                                        className="font-medium underline-offset-4 hover:underline"
                                    >
                                        {booking.name}
                                    </a>
                                    <span className="block text-xs break-all text-muted-foreground">
                                        {booking.email}
                                    </span>
                                    {booking.status !== 'confirmed' && <Status value={booking.status} />}
                                </TableCell>
                                <TableCell>
                                    {booking.status === 'canceled' ? (
                                        <span className="text-muted-foreground">{booking.tickets.length}</span>
                                    ) : (
                                        <ul className="grid gap-1">
                                            {good.map((ticket) => (
                                                <li key={ticket.id} className="flex flex-wrap items-center gap-x-2">
                                                    <span className="font-mono text-xs">{ticket.code}</span>
                                                    {ticket.checked_in_at ? (
                                                        <span className="text-xs text-success">
                                                            In, {when(ticket.checked_in_at)}
                                                        </span>
                                                    ) : (
                                                        manages &&
                                                        good.length > 1 &&
                                                        booking.status === 'confirmed' && (
                                                            <Confirm
                                                                label="Cancel"
                                                                question={`Cancel one ticket of ${booking.name}?`}
                                                                href={`/admin/events/bookings/${booking.id}/tickets/${ticket.id}`}
                                                            />
                                                        )
                                                    )}
                                                </li>
                                            ))}
                                        </ul>
                                    )}
                                </TableCell>
                                <TableCell className="tabular-nums">
                                    {booking.order_id ? (
                                        <Link
                                            href={`/admin/orders/${booking.order_id}`}
                                            className="underline-offset-4 hover:underline"
                                        >
                                            {money(booking.paid)}
                                            <span className="block text-xs text-muted-foreground">
                                                Order {booking.order_number}
                                            </span>
                                        </Link>
                                    ) : (
                                        <span className="text-muted-foreground">Nothing online</span>
                                    )}
                                </TableCell>
                                <TableCell className="text-right">
                                    {manages && booking.status === 'confirmed' && (
                                        <Confirm
                                            label={good.length > 1 ? 'Cancel all' : 'Cancel'}
                                            question={
                                                booking.paid > 0
                                                    ? `Cancel the tickets of ${booking.name}? This doesn't give the money back. You do that in the order.`
                                                    : `Cancel the tickets of ${booking.name}?`
                                            }
                                            href={`/admin/events/bookings/${booking.id}`}
                                        />
                                    )}
                                </TableCell>
                            </TableRow>
                        );
                    })}
                </TableBody>
            </Table>
        </div>
    );
}

function GuestForm({ path, onSaved }: { path: string; onSaved: () => void }) {
    const form = useForm({ name: '', email: '', quantity: 1 });
    const { data, errors } = form;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(path, { preserveScroll: true, onSuccess: onSaved });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <p className="text-sm text-muted-foreground">
                This is for people who asked you in person. It doesn't charge anything, so take the money at your
                register if there's a price.
            </p>
            <TextField
                label="Name"
                required
                value={data.name}
                error={errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <TextField
                label="Email address"
                type="email"
                help="They get their tickets here. You can leave it empty and find them by name at the door."
                value={data.email}
                error={errors.email}
                onChange={(email) => form.setData('email', email)}
            />
            <TextField
                label="Tickets"
                type="number"
                min={1}
                required
                value={data.quantity ? String(data.quantity) : ''}
                error={errors.quantity}
                onChange={(quantity) => form.setData('quantity', Number(quantity))}
            />
            <Button disabled={form.processing} className="w-fit">
                Add
            </Button>
        </form>
    );
}
