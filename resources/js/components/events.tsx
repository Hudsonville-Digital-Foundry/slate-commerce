import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { EditDialog } from '@/components/admin';
import { CheckField, MoneyField, SelectField, TextAreaField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import type { EventDetails } from '@/lib/articles';
import { toMoment, when } from '@/lib/events';
import { useMoney } from '@/lib/money';
import { toField } from '@/lib/social';

interface EventFieldsProps {
    event: EventDetails;
    errors: Record<string, string | undefined>;
    onChange: (changes: Partial<EventDetails>) => void;
}

/** When and where an event is, and who gets in. */
export function EventFields({ event, errors, onChange }: EventFieldsProps) {
    const { currency } = useMoney();
    const here = Intl.DateTimeFormat().resolvedOptions().timeZone;

    // The end moves along, so that an evening stays as long as it was.
    const start = (typed: string) => {
        const starts_at = toMoment(typed);
        const moved =
            starts_at && event.starts_at && event.ends_at
                ? {
                      ends_at: new Date(
                          +new Date(event.ends_at) + +new Date(starts_at) - +new Date(event.starts_at),
                      ).toISOString(),
                  }
                : {};
        onChange({ starts_at, ...moved });
    };

    return (
        <>
            <Card>
                <CardHeader>
                    <CardTitle>When and where</CardTitle>
                </CardHeader>
                <CardContent className="grid gap-5 sm:grid-cols-2">
                    <TextField
                        label="Starts"
                        type="datetime-local"
                        help={
                            event.time_zone === here
                                ? undefined
                                : `In your own time zone. The event is in ${event.time_zone}.`
                        }
                        value={toField(event.starts_at)}
                        error={errors.starts_at}
                        onChange={start}
                    />
                    <TextField
                        label="Ends"
                        type="datetime-local"
                        help="Leave it empty if you don't know."
                        value={toField(event.ends_at)}
                        error={errors.ends_at}
                        onChange={(typed) => onChange({ ends_at: toMoment(typed) })}
                    />
                    <SelectField
                        label="Repeats"
                        value={event.repeats}
                        error={errors.repeats}
                        options={[
                            ['', "Doesn't repeat"],
                            ['weekly', 'Every week'],
                            ['fortnightly', 'Every two weeks'],
                            ['monthly', 'Every month, on the same weekday'],
                        ]}
                        onChange={(repeats) => onChange({ repeats: repeats as EventDetails['repeats'] })}
                    />
                    {event.repeats && (
                        <TextField
                            label="Last day"
                            type="date"
                            help="Leave it empty to keep going."
                            value={toField(event.repeats_until).slice(0, 10)}
                            error={errors.repeats_until}
                            onChange={(day) => onChange({ repeats_until: day ? toMoment(`${day}T23:59`) : null })}
                        />
                    )}
                    <TextField
                        label="Place"
                        className="sm:col-start-1"
                        help="Such as the back room, or the name of a hall."
                        value={event.place}
                        error={errors.place}
                        onChange={(place) => onChange({ place })}
                    />
                    <TextAreaField
                        label="Address"
                        rows={2}
                        value={event.address}
                        error={errors.address}
                        onChange={(address) => onChange({ address })}
                    />
                    <p className="text-xs text-muted-foreground sm:col-span-2">
                        Once people can see the event, they see changes to the date, the place, and the tickets as soon
                        as you save.
                    </p>
                </CardContent>
            </Card>
            <Card>
                <CardHeader>
                    <CardTitle>Who can come</CardTitle>
                </CardHeader>
                <CardContent className="grid gap-5 sm:grid-cols-2">
                    <SelectField
                        label="Getting in"
                        className="sm:col-span-2"
                        value={event.admission}
                        error={errors.admission}
                        options={[
                            ['open', 'Anyone, just show up'],
                            ['tickets', 'People with a ticket, free or paid'],
                        ]}
                        onChange={(admission) => onChange({ admission: admission as EventDetails['admission'] })}
                    />
                    {event.admission === 'tickets' && (
                        <>
                            <MoneyField
                                label="Price of a ticket"
                                help="Zero makes it free."
                                currency={currency}
                                value={event.price}
                                error={errors.price}
                                onChange={(price) => onChange({ price })}
                            />
                            <TextField
                                label="Seats"
                                type="number"
                                min={0}
                                help="For each date. Leave it empty for no limit."
                                value={event.seats === null ? '' : String(event.seats)}
                                error={errors.seats}
                                onChange={(seats) => onChange({ seats: seats === '' ? null : Number(seats) })}
                            />
                            <TextField
                                label="Most tickets at once"
                                type="number"
                                min={1}
                                max={100}
                                value={event.per_booking ? String(event.per_booking) : ''}
                                error={errors.per_booking}
                                onChange={(most) => onChange({ per_booking: Number(most) })}
                            />
                            {event.price > 0 && (
                                <div className="self-center">
                                    <CheckField
                                        label="Charge sales tax"
                                        help="Whether tickets are taxed depends on your state. Ask your accountant if you aren't sure."
                                        checked={event.taxable}
                                        onChange={(taxable) => onChange({ taxable })}
                                    />
                                </div>
                            )}
                        </>
                    )}
                </CardContent>
            </Card>
        </>
    );
}

interface NextDatesProps {
    articleId: number;
    dates: { id: number; starts_at: string; canceled_at: string | null }[];
}

export function NextDates({ articleId, dates }: NextDatesProps) {
    return (
        <Card className="lg:max-w-[calc(66.67%-0.5rem)]">
            <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
                <CardTitle>Next dates</CardTitle>
                <EditDialog
                    title="Add a date"
                    trigger={
                        <Button variant="outline" size="sm">
                            Add a date
                        </Button>
                    }
                >
                    {(close) => (
                        <DateForm
                            path={`/admin/website/articles/${articleId}/dates`}
                            method="post"
                            startsAt={null}
                            endsAt={null}
                            onSaved={close}
                        />
                    )}
                </EditDialog>
            </CardHeader>
            <CardContent>
                {dates.length === 0 ? (
                    <p className="text-sm text-muted-foreground">It has no dates ahead.</p>
                ) : (
                    <ul className="grid gap-2 text-sm">
                        {dates.map((date) => (
                            <li key={date.id}>
                                <Link
                                    href={`/admin/events/dates/${date.id}`}
                                    className="font-medium underline-offset-4 hover:underline"
                                >
                                    {when(date.starts_at)}
                                </Link>
                                {date.canceled_at && <span className="text-muted-foreground"> (canceled)</span>}
                            </li>
                        ))}
                    </ul>
                )}
            </CardContent>
        </Card>
    );
}

interface DateFormProps {
    path: string;
    method: 'post' | 'put';
    startsAt: string | null;
    endsAt: string | null;
    /** Left out when the date can't have a limit of its own. */
    seats?: { own: number | null; usual: number | null };
    onSaved: () => void;
}

/** Changes one date, or adds one. */
export function DateForm({ path, method, startsAt, endsAt, seats, onSaved }: DateFormProps) {
    const form = useForm({ starts_at: startsAt, ends_at: endsAt, seats: seats?.own ?? null });
    const { data, errors } = form;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.submit(method, path, { preserveScroll: true, onSuccess: onSaved });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Starts"
                type="datetime-local"
                required
                value={toField(data.starts_at)}
                error={errors.starts_at}
                onChange={(typed) => form.setData('starts_at', toMoment(typed))}
            />
            <TextField
                label="Ends"
                type="datetime-local"
                value={toField(data.ends_at)}
                error={errors.ends_at}
                onChange={(typed) => form.setData('ends_at', toMoment(typed))}
            />
            {seats && (
                <TextField
                    label="Seats on this date"
                    type="number"
                    min={0}
                    help={
                        seats.usual === null
                            ? 'Leave it empty for no limit.'
                            : `Leave it empty for the usual ${seats.usual}.`
                    }
                    value={data.seats === null ? '' : String(data.seats)}
                    error={errors.seats}
                    onChange={(typed) => form.setData('seats', typed === '' ? null : Number(typed))}
                />
            )}
            <Button disabled={form.processing} className="w-fit">
                Save
            </Button>
        </form>
    );
}
