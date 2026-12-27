import { router, useForm, usePage } from '@inertiajs/react';
import { Mail } from 'lucide-react';
import type { FormEvent } from 'react';

import { Confirm, EditDialog } from '@/components/admin';
import { CheckField, SelectField, TextAreaField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { here, type Option } from '@/lib/reports';

interface ReportEmail {
    id: number;
    user_id: number;
    store_id: number | null;
    staff_ids: number[];
    addresses: string[];
    period: string;
    every: string;
    day: number;
    hour: number;
    time_zone: string;
    last_sent_at: string | null;
    stopped: string;
    /** Who set it up, or empty when that is the viewer. */
    by: string;
}

export interface Mailing {
    emails: ReportEmail[];
    staff: { id: number; name: string }[];
    me: number;
    /** Whether the viewer may send it to others. */
    can_send: boolean;
}

const weekdays = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'];

const hourName = (hour: number) =>
    new Date(2026, 0, 1, hour).toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' });

const dayOfMonth = (day: number) => (day === 31 ? 'The last day' : `Day ${day}`);

/** The period that makes sense for how often an email goes out. */
const usual: Record<string, string> = { day: 'yesterday', week: 'last_week', month: 'last_month' };

function when({ every, day, hour, time_zone }: ReportEmail): string {
    const days = {
        week: `Every ${weekdays[day - 1]}`,
        month: day === 31 ? 'On the last day of the month' : `On day ${day} of the month`,
    }[every];

    return `${days ?? 'Every day'} at ${hourName(hour)}${time_zone === here() ? '' : ` (${time_zone})`}`;
}

interface Props {
    /** The page of the report or the dashboard. */
    path: string;
    mailing: Mailing;
    periods: Option[];
    /** The report is about all time, so an email of it starts out that way too. */
    allTime?: boolean;
}

export function ReportEmails({ path, mailing, periods, allTime }: Props) {
    const { emails, staff, me } = mailing;

    const people = ({ staff_ids, addresses, by }: ReportEmail) =>
        [
            ...staff_ids.map((id) =>
                id === me ? 'you' : (staff.find((person) => person.id === id)?.name ?? (by || 'someone who left')),
            ),
            ...addresses,
        ].join(', ');

    return (
        <Card>
            <CardHeader>
                <CardTitle>By email</CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4">
                {emails.length === 0 && (
                    <p className="text-sm text-muted-foreground">
                        Get this in your inbox every day, week, or month. The numbers are in the email, and there&apos;s
                        a spreadsheet with it.
                    </p>
                )}
                {emails.length > 0 && (
                    <ul className="divide-y">
                        {emails.map((email) => (
                            <li key={email.id} className="flex flex-wrap items-center gap-2 py-3 first:pt-0 last:pb-0">
                                <div className="mr-auto min-w-0 text-sm">
                                    <p className="font-medium">{when(email)}</p>
                                    <p className="break-words text-muted-foreground">
                                        To {people(email)}
                                        {email.by && `. Set up by ${email.by}`}
                                    </p>
                                    {email.stopped && (
                                        <p className="text-destructive">Slate stopped sending it. {email.stopped}</p>
                                    )}
                                    {!email.stopped && email.last_sent_at && (
                                        <p className="text-muted-foreground">
                                            Last sent{' '}
                                            {new Date(email.last_sent_at).toLocaleString(undefined, {
                                                dateStyle: 'medium',
                                                timeStyle: 'short',
                                            })}
                                        </p>
                                    )}
                                </div>
                                {email.user_id === me && (
                                    <>
                                        {!email.stopped && (
                                            <Button
                                                variant="ghost"
                                                size="sm"
                                                onClick={() =>
                                                    router.post(
                                                        `/admin/report-emails/${email.id}/tests`,
                                                        {},
                                                        { preserveScroll: true },
                                                    )
                                                }
                                            >
                                                Send me one now
                                            </Button>
                                        )}
                                        <EditDialog
                                            title="Change this email"
                                            trigger={
                                                <Button variant="outline" size="sm">
                                                    Edit
                                                </Button>
                                            }
                                        >
                                            {(close) => (
                                                <EmailForm {...{ email, mailing, periods, close }} path={path} />
                                            )}
                                        </EditDialog>
                                    </>
                                )}
                                <Confirm
                                    label="Stop"
                                    question="Stop sending this email? Nobody on it gets it anymore."
                                    href={`/admin/report-emails/${email.id}`}
                                />
                            </li>
                        ))}
                    </ul>
                )}
                <div>
                    <EditDialog
                        title="Send it by email"
                        trigger={
                            <Button variant="outline">
                                <Mail className="size-4" aria-hidden />
                                {emails.length > 0 ? 'Add another email' : 'Send it by email'}
                            </Button>
                        }
                    >
                        {(close) => <EmailForm {...{ mailing, periods, allTime, close, path }} />}
                    </EditDialog>
                </div>
            </CardContent>
        </Card>
    );
}

function EmailForm({
    email,
    path,
    mailing,
    periods,
    allTime,
    close,
}: Props & { email?: ReportEmail; close: () => void }) {
    const { stores = [] } = usePage().props;
    const { staff, me, can_send } = mailing;
    const form = useForm({
        staff_ids: email?.staff_ids ?? [me],
        addresses: (email?.addresses ?? []).join('\n'),
        store_id: email?.store_id ?? null,
        period: email?.period ?? (allTime ? '' : 'last_week'),
        every: email?.every ?? 'week',
        day: email?.day ?? 1,
        hour: email?.hour ?? 7,
        time_zone: email?.time_zone ?? here(),
    });
    const { data, errors } = form;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform((filled) => ({ ...filled, addresses: filled.addresses.split(/[\n,;]+/) }));
        const options = { preserveScroll: true, onSuccess: close };

        if (email) {
            form.put(`/admin/report-emails/${email.id}`, options);
        } else {
            form.post(`${path}/emails`, options);
        }
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <div className="grid gap-4 sm:grid-cols-2">
                <SelectField
                    label="How often"
                    value={data.every}
                    error={errors.every}
                    options={[
                        ['day', 'Every day'],
                        ['week', 'Every week'],
                        ['month', 'Every month'],
                    ]}
                    onChange={(every) =>
                        form.setData({
                            ...data,
                            every,
                            day: 1,
                            period: data.period === usual[data.every] ? usual[every]! : data.period,
                        })
                    }
                />
                {data.every !== 'day' && (
                    <SelectField
                        label="On"
                        value={String(data.day)}
                        error={errors.day}
                        options={
                            data.every === 'week'
                                ? weekdays.map((name, i): [string, string] => [String(i + 1), name])
                                : [...Array.from({ length: 28 }, (_, i) => i + 1), 31].map((day): [string, string] => [
                                      String(day),
                                      dayOfMonth(day),
                                  ])
                        }
                        onChange={(day) => form.setData('day', Number(day))}
                    />
                )}
                <SelectField
                    label="At"
                    help={`In the time zone ${data.time_zone.replaceAll('_', ' ')}`}
                    value={String(data.hour)}
                    error={errors.hour ?? errors.time_zone}
                    options={Array.from({ length: 24 }, (_, hour): [string, string] => [String(hour), hourName(hour)])}
                    onChange={(hour) => form.setData('hour', Number(hour))}
                />
                <SelectField
                    label="Period"
                    value={data.period}
                    error={errors.period}
                    options={[
                        ['', 'As it’s saved'],
                        ...periods.map(({ value, name }): [string, string] => [value, name]),
                    ]}
                    onChange={(period) => form.setData('period', period)}
                />
                {stores.length > 1 && (
                    <SelectField
                        label="Store"
                        value={String(data.store_id ?? '')}
                        error={errors.store_id}
                        options={[
                            ['', 'All stores'],
                            ...stores.map(({ id, name }): [string, string] => [String(id), name]),
                        ]}
                        onChange={(id) => form.setData('store_id', id ? Number(id) : null)}
                    />
                )}
            </div>
            {can_send ? (
                <>
                    <fieldset className="grid gap-2">
                        <legend className="mb-2 text-sm font-medium">Who gets it</legend>
                        <div className="grid max-h-48 gap-2 overflow-y-auto">
                            {staff.map(({ id, name }) => (
                                <CheckField
                                    key={id}
                                    label={id === me ? `${name} (you)` : name}
                                    checked={data.staff_ids.includes(id)}
                                    onChange={(checked) =>
                                        form.setData(
                                            'staff_ids',
                                            checked
                                                ? [...data.staff_ids, id]
                                                : data.staff_ids.filter((other) => other !== id),
                                        )
                                    }
                                />
                            ))}
                        </div>
                        <p className="text-sm text-muted-foreground">
                            People on your staff only get the numbers that their role lets them see.
                        </p>
                    </fieldset>
                    <TextAreaField
                        label="Other email addresses"
                        help="For someone who isn't on your staff, such as your accountant. One on each line. They get the same numbers you see."
                        rows={2}
                        value={data.addresses}
                        error={errors.addresses}
                        onChange={(addresses) => form.setData('addresses', addresses)}
                    />
                </>
            ) : (
                <p className="text-sm text-muted-foreground">Slate sends it to you.</p>
            )}
            {errors.staff_ids && (
                <p role="alert" className="text-sm text-destructive">
                    {errors.staff_ids}
                </p>
            )}
            <div>
                <Button type="submit" disabled={form.processing}>
                    Save
                </Button>
            </div>
        </form>
    );
}
