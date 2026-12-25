import { Link, usePage } from '@inertiajs/react';
import { CalendarDays, ScanLine } from 'lucide-react';

import { Empty, PageHeader, Pager, Status } from '@/components/admin';
import { Button } from '@/components/ui/button';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { type CalendarDate, span } from '@/lib/events';
import { cn } from '@/lib/utils';
import type { Paginated } from '@/types';

const root = '/admin/events';

export default function Events({ dates, past }: { dates: Paginated<CalendarDate>; past: boolean }) {
    const role = usePage().props.auth?.role;
    const manages = role === 'owner' || role === 'manager';
    const add = manages && (
        <Button asChild>
            <Link href="/admin/website/articles/create?kind=event">Add an event</Link>
        </Button>
    );

    return (
        <>
            <PageHeader ofStore title="Events" description="What you host, and who's coming.">
                {role === 'owner' && (
                    <Button asChild variant="outline">
                        <Link href={`${root}/wallets`}>Apple and Google Wallet</Link>
                    </Button>
                )}
                {manages && (
                    <Button asChild variant="outline">
                        <Link href="/admin/website?kind=event">All events</Link>
                    </Button>
                )}
                {add}
            </PageHeader>
            <nav aria-label="Dates" className="flex gap-1 border-b">
                {[
                    { label: 'Coming up', href: root, here: !past },
                    { label: 'Past', href: `${root}?past=true`, here: past },
                ].map(({ label, href, here }) => (
                    <Link
                        key={label}
                        href={href}
                        aria-current={here ? 'page' : undefined}
                        className={cn(
                            '-mb-px border-b-2 border-transparent px-3 py-2 text-sm font-medium text-muted-foreground hover:text-foreground',
                            here && 'border-primary text-foreground',
                        )}
                    >
                        {label}
                    </Link>
                ))}
            </nav>
            {dates.data.length === 0 ? (
                <Empty
                    icon={CalendarDays}
                    title={past ? 'Nothing here yet' : 'Nothing coming up'}
                    action={!past && add}
                >
                    {past
                        ? 'Events move here when they are over.'
                        : 'Add a game night, a tournament, or a day when people can just come and hang out.'}
                </Empty>
            ) : (
                <div className="overflow-x-auto rounded-lg border bg-card">
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>When</TableHead>
                                <TableHead>Event</TableHead>
                                <TableHead>Coming</TableHead>
                                <TableHead>
                                    <span className="sr-only">Check-in</span>
                                </TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {dates.data.map((date) => (
                                <TableRow key={date.id}>
                                    <TableCell className="min-w-40 whitespace-normal">
                                        {span(date.starts_at, date.ends_at, date.time_zone)}
                                    </TableCell>
                                    <TableCell className="min-w-40 whitespace-normal">
                                        <Link
                                            href={`${root}/dates/${date.id}`}
                                            className="font-medium underline-offset-4 hover:underline"
                                        >
                                            {date.title}
                                        </Link>
                                        <span className="block text-xs text-muted-foreground">{date.place}</span>
                                        {date.canceled ? (
                                            <Status value="canceled" />
                                        ) : (
                                            !date.public && <Status value="not_public" />
                                        )}
                                    </TableCell>
                                    <TableCell>
                                        <Coming date={date} />
                                    </TableCell>
                                    <TableCell className="text-right">
                                        {date.admission === 'tickets' && !date.canceled && !date.over && (
                                            <Button asChild variant="outline" size="sm">
                                                <a href={`/admin/check-in/${date.id}`}>
                                                    <ScanLine aria-hidden /> Check in
                                                </a>
                                            </Button>
                                        )}
                                    </TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                </div>
            )}
            <Pager page={dates} />
        </>
    );
}

function Coming({ date }: { date: CalendarDate }) {
    if (date.admission === 'open') {
        return <span className="text-muted-foreground">Open to anyone</span>;
    }

    return (
        <span className="tabular-nums">
            {date.taken}
            {date.left !== null && ` of ${date.taken + date.left}`}
            {date.checked_in > 0 && (
                <span className="block text-xs text-muted-foreground">{date.checked_in} came in</span>
            )}
        </span>
    );
}
