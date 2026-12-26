import { Link, router } from '@inertiajs/react';

import { Empty, Pager } from '@/components/admin';
import { Select } from '@/components/field';
import { SyncHeader } from '@/components/sync';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useMoney } from '@/lib/money';
import {
    ago,
    type ComparedHour,
    type Difference,
    duration,
    fieldLabels,
    productFields,
    show,
    type SyncConnection,
    variantFields,
} from '@/lib/sync';
import type { Paginated } from '@/types';

interface Props {
    hours: ComparedHour[];
    differences: Paginated<Difference>;
    connections: SyncConnection[];
    filters: { connection: number; field: string; show: string };
    /** How long a difference may last before it is late. */
    minutes: number;
    days: number;
}

type Day = Omit<ComparedHour, 'started_at'> & { name: string };

/** Adds the hours up to days in the time zone of whoever is looking. */
function daysOf(hours: ComparedHour[]): Day[] {
    const days = new Map<string, Day>();

    for (const hour of hours) {
        const name = new Date(hour.started_at).toLocaleDateString(undefined, {
            weekday: 'short',
            month: 'short',
            day: 'numeric',
        });
        const day = days.get(name) ?? { name, prompt: 0, late: 0, open: 0, lasting: 0, longest: 0 };

        days.set(name, {
            name,
            prompt: day.prompt + hour.prompt,
            late: day.late + hour.late,
            open: day.open + hour.open,
            lasting: day.lasting + hour.lasting,
            longest: Math.max(day.longest, hour.longest),
        });
    }

    return [...days.values()];
}

export default function Comparison({ hours, differences, connections, filters, minutes, days }: Props) {
    const { currency } = useMoney();

    const filter = (values: Partial<Props['filters']>) => {
        const all = Object.entries({ ...filters, ...values }).filter(([, value]) => value);
        router.get('/admin/sync/comparison', Object.fromEntries(all), { preserveState: true, preserveScroll: true });
    };

    return (
        <>
            <SyncHeader title="Comparison" />
            <p className="max-w-3xl text-sm text-muted-foreground">
                Once a minute, Slate compares what each system has with what your rules say it should have. That works
                while Slate only reads too, so you can see whether it agrees with the service that does your syncing
                now. A difference that&apos;s gone within {minutes} minutes is usually a sale or an edit on its way.
            </p>
            <div className="flex flex-wrap items-center gap-2">
                <Select
                    aria-label="Connection"
                    value={filters.connection || ''}
                    options={[
                        ['', 'Every connection'],
                        ...connections.map((c): [string, string] => [String(c.id), c.name]),
                    ]}
                    onChange={(e) => filter({ connection: Number(e.target.value) })}
                />
                <Select
                    aria-label="What"
                    value={filters.field}
                    options={[
                        ['', 'Stock and products'],
                        ...['stock', ...productFields, ...variantFields].map((field): [string, string] => [
                            field,
                            fieldLabels[field] ?? field,
                        ]),
                    ]}
                    onChange={(e) => filter({ field: e.target.value })}
                />
            </div>
            <Card>
                <CardHeader>
                    <CardTitle>Day by day</CardTitle>
                </CardHeader>
                <CardContent>
                    {hours.length === 0 ? (
                        <p className="text-sm text-muted-foreground">No differences in the last {days} days.</p>
                    ) : (
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Started on</TableHead>
                                    <TableHead className="text-right">Differences</TableHead>
                                    <TableHead className="text-right">Gone within {minutes} minutes</TableHead>
                                    <TableHead className="text-right">Took longer</TableHead>
                                    <TableHead className="text-right">Still different</TableHead>
                                    <TableHead className="text-right">Longest</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {daysOf(hours).map((day) => (
                                    <TableRow key={day.name}>
                                        <TableCell className="font-medium">{day.name}</TableCell>
                                        <Amount value={day.prompt + day.late + day.open} />
                                        <Amount value={day.prompt} />
                                        <Amount value={day.late} />
                                        <Amount value={day.open} />
                                        <TableCell className="text-right">{duration(day.longest)}</TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    )}
                </CardContent>
            </Card>
            <Card>
                <CardHeader className="flex flex-wrap items-center justify-between gap-2">
                    <CardTitle>Differences to look at</CardTitle>
                    <Select
                        aria-label="Show"
                        value={filters.show}
                        options={[
                            ['', `Different for over ${minutes} minutes`],
                            ['late', `Gone, but took over ${minutes} minutes`],
                        ]}
                        onChange={(e) => filter({ show: e.target.value })}
                    />
                </CardHeader>
                <CardContent>
                    {differences.data.length === 0 ? (
                        <Empty>Nothing here. That&apos;s how it should be.</Empty>
                    ) : (
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Product</TableHead>
                                    <TableHead>What</TableHead>
                                    <TableHead>Where</TableHead>
                                    <TableHead>It has</TableHead>
                                    <TableHead>Slate expects</TableHead>
                                    <TableHead>Started</TableHead>
                                    <TableHead>Lasted</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {differences.data.map((d) => (
                                    <TableRow key={d.id}>
                                        <TableCell className="font-medium whitespace-normal">
                                            <Link
                                                href={`/admin/sync/products/${d.product_id}`}
                                                className="underline-offset-4 hover:underline"
                                            >
                                                {d.title || 'Untitled'}
                                            </Link>
                                        </TableCell>
                                        <TableCell>{fieldLabels[d.field] ?? d.field}</TableCell>
                                        <TableCell className="whitespace-normal">
                                            {connections.find((c) => c.id === d.connection_id)?.name}
                                            {d.place && `, ${d.place}`}
                                        </TableCell>
                                        <TableCell className="max-w-48 truncate">
                                            {valueOf(d, d.found, currency)}
                                        </TableCell>
                                        <TableCell className="max-w-48 truncate">
                                            {valueOf(d, d.wanted, currency)}
                                        </TableCell>
                                        <TableCell>{ago(d.started_at)}</TableCell>
                                        <TableCell>
                                            {d.ended_at ? duration(lasted(d.started_at, d.ended_at)) : 'Until now'}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    )}
                </CardContent>
            </Card>
            <Pager page={differences} />
        </>
    );
}

function Amount({ value }: { value: number }) {
    return <TableCell className="text-right tabular-nums">{value.toLocaleString()}</TableCell>;
}

function lasted(from: string, to: string): number {
    return (new Date(to).getTime() - new Date(from).getTime()) / 1000;
}

/** Long values are cut off, so a list of addresses says too little here. */
function valueOf(difference: Difference, value: string, currency: string): string {
    return ['images', 'videos'].includes(difference.field) && value !== ''
        ? 'Other ones'
        : show(difference.field, value, currency);
}
