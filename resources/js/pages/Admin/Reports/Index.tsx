import { Link, useForm } from '@inertiajs/react';
import { ChartColumn, LayoutDashboard } from 'lucide-react';
import type { FormEvent } from 'react';

import { EditDialog, Empty, PageHeader } from '@/components/admin';
import { TextField } from '@/components/field';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { type Chart, here } from '@/lib/reports';

interface Entry {
    id: number;
    name: string;
    description: string;
    chart: Chart;
    shared: boolean;
    by: string;
    mine: boolean;
    count: number;
}

interface Ready {
    id: string;
    name: string;
    help: string;
}

const looks: Record<Chart, string> = { number: 'Number', line: 'Line', bars: 'Bars', table: 'Table' };

export default function Reports({
    dashboards,
    reports,
    ready,
}: {
    dashboards: Entry[];
    reports: Entry[];
    ready: Ready[];
}) {
    return (
        <>
            <PageHeader
                title="Reports"
                description="Build a report about anything in Slate, and put the ones you check often on a dashboard."
            >
                <EditDialog title="New dashboard" trigger={<Button variant="outline">New dashboard</Button>}>
                    {() => <NewDashboard />}
                </EditDialog>
                <Button asChild>
                    <Link href="/admin/reports/create">New report</Link>
                </Button>
            </PageHeader>

            {dashboards.length > 0 && (
                <List
                    title="Dashboards"
                    path="/admin/dashboards"
                    entries={dashboards}
                    about={({ count }) => plural(count, 'report')}
                />
            )}

            {ready.length > 0 && (
                <Card>
                    <CardHeader>
                        <CardTitle>
                            {dashboards.length ? 'More dashboards to start from' : 'Start with a dashboard'}
                        </CardTitle>
                    </CardHeader>
                    <CardContent>
                        <ul className="grid gap-3 md:grid-cols-3">
                            {ready.map((each) => (
                                <ReadyMade key={each.id} {...each} />
                            ))}
                        </ul>
                    </CardContent>
                </Card>
            )}

            {reports.length > 0 ? (
                <List
                    title="Reports"
                    path="/admin/reports"
                    entries={reports}
                    about={({ chart, count }) => looks[chart] + (count ? `, on ${plural(count, 'dashboard')}` : '')}
                />
            ) : (
                <Empty
                    icon={ChartColumn}
                    title="No reports yet"
                    action={
                        <Button asChild variant="outline">
                            <Link href="/admin/reports/create">Build a report</Link>
                        </Button>
                    }
                >
                    Pick what you want to know, and see the answer while you build. The dashboards above come with
                    reports of their own that you can change.
                </Empty>
            )}
        </>
    );
}

const plural = (count: number, word: string) => `${count.toLocaleString()} ${word}${count === 1 ? '' : 's'}`;

function List({
    title,
    path,
    entries,
    about,
}: {
    title: string;
    path: string;
    entries: Entry[];
    about: (entry: Entry) => string;
}) {
    return (
        <Card>
            <CardHeader>
                <CardTitle>{title}</CardTitle>
            </CardHeader>
            <CardContent>
                <ul className="divide-y">
                    {entries.map((entry) => (
                        <li
                            key={entry.id}
                            className="flex items-center justify-between gap-4 py-2.5 first:pt-0 last:pb-0"
                        >
                            <span className="min-w-0">
                                <Link
                                    href={`${path}/${entry.id}`}
                                    className="rounded font-medium outline-none hover:underline focus-visible:ring-[3px] focus-visible:ring-ring/50"
                                >
                                    {entry.name}
                                </Link>
                                <span className="block truncate text-sm text-muted-foreground">
                                    {[about(entry), entry.by && `by ${entry.by}`, entry.description]
                                        .filter(Boolean)
                                        .join(' · ')}
                                </span>
                            </span>
                            <Badge variant="secondary">{entry.shared ? 'Shared' : 'Only you'}</Badge>
                        </li>
                    ))}
                </ul>
            </CardContent>
        </Card>
    );
}

function ReadyMade({ id, name, help }: Ready) {
    const form = useForm(() => ({ ready: id, time_zone: here() }));

    return (
        <li className="flex flex-col gap-2 rounded-lg border p-4">
            <span className="flex items-center gap-2 font-medium">
                <LayoutDashboard className="size-4 text-brand-strong" aria-hidden />
                {name}
            </span>
            <span className="grow text-sm text-muted-foreground">{help}</span>
            <Button
                type="button"
                variant="outline"
                size="sm"
                className="w-fit"
                aria-label={`Use the dashboard ${name}`}
                disabled={form.processing}
                onClick={() => form.post('/admin/dashboards')}
            >
                Use this one
            </Button>
        </li>
    );
}

function NewDashboard() {
    const form = useForm({ name: '', shared: false, tiles: [] as { report_id: number; width: number }[] });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/dashboards');
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                required
                autoFocus
                maxLength={120}
                placeholder="Such as Monday morning"
                value={form.data.name}
                error={form.errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <Button type="submit" className="justify-self-end" disabled={form.processing}>
                Make dashboard
            </Button>
        </form>
    );
}
