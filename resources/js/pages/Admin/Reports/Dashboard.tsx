import { Link, router, useForm, usePage } from '@inertiajs/react';
import { ArrowLeft, ArrowRight, GripVertical, LayoutDashboard, X } from 'lucide-react';
import { type DragEvent, type FormEvent, type ReactNode, useState } from 'react';

import { Confirm, Empty, PageHeader } from '@/components/admin';
import { CheckField, Select, TextField } from '@/components/field';
import { Picker } from '@/components/report-builder';
import { AskedChart } from '@/components/report-chart';
import { type Mailing, ReportEmails } from '@/components/report-emails';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { answerPath, type Chart, type Option, type Question, useAnswer, useMarks } from '@/lib/reports';
import { cn } from '@/lib/utils';

interface Tile {
    report_id: number;
    width: number;
    name: string;
    chart: Chart;
    question: Partial<Question>;
}

interface Props {
    dashboard: { id: number; name: string; shared: boolean };
    tiles: Tile[];
    choices: { id: number; name: string; chart: Chart; question: Partial<Question> }[];
    mine: boolean;
    can_share: boolean;
    periods: Option[];
    mailing: Mailing;
    filters: { period: string; store_id: number };
}

const spans = ['', 'lg:col-span-1', 'sm:col-span-2', 'sm:col-span-2 lg:col-span-3', 'sm:col-span-2 lg:col-span-4'];

export default function Dashboard(props: Props) {
    const { dashboard, tiles, mine, periods, filters } = props;
    const { stores = [] } = usePage().props;
    const [editing, setEditing] = useState(false);
    const marks = useMarks();

    const look = (chosen: Partial<Props['filters']>) => {
        const { period, store_id } = { ...filters, ...chosen };
        router.get(
            `/admin/dashboards/${dashboard.id}`,
            { ...(period && { period }), ...(store_id && { store_id }) },
            { preserveState: true, preserveScroll: true, replace: true },
        );
    };

    if (editing) {
        return <Arrange {...props} close={() => setEditing(false)} />;
    }

    return (
        <>
            <PageHeader title={dashboard.name} back={{ href: '/admin/reports', label: 'Reports' }}>
                <Select
                    aria-label="Period"
                    value={filters.period}
                    options={[
                        ['', 'Each report’s own period'],
                        ...periods.map(({ value, name }): [string, string] => [value, name]),
                    ]}
                    onChange={({ target }) => look({ period: target.value })}
                />
                {stores.length > 1 && (
                    <Select
                        aria-label="Store"
                        value={String(filters.store_id)}
                        options={[
                            ['0', 'All stores'],
                            ...stores.map(({ id, name }): [string, string] => [String(id), name]),
                        ]}
                        onChange={({ target }) => look({ store_id: Number(target.value) })}
                    />
                )}
                {mine && (
                    <Button variant="outline" onClick={() => setEditing(true)}>
                        Edit
                    </Button>
                )}
            </PageHeader>
            {tiles.length === 0 ? (
                <Empty
                    icon={LayoutDashboard}
                    title="Nothing on it yet"
                    action={
                        mine && (
                            <>
                                <Button asChild>
                                    <Link href={`/admin/reports/create?dashboard=${dashboard.id}`}>Build a report</Link>
                                </Button>
                                {props.choices.length > 0 && (
                                    <Button variant="outline" onClick={() => setEditing(true)}>
                                        Add one you have
                                    </Button>
                                )}
                            </>
                        )
                    }
                >
                    Add the reports you want to see side by side.
                </Empty>
            ) : (
                <Grid>
                    {tiles.map((tile) => (
                        <LiveTile key={tile.report_id} {...{ tile, marks, filters, periods }} />
                    ))}
                </Grid>
            )}
            {tiles.length > 0 && (
                <ReportEmails path={`/admin/dashboards/${dashboard.id}`} mailing={props.mailing} periods={periods} />
            )}
        </>
    );
}

function Grid({ children }: { children: ReactNode }) {
    return <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">{children}</div>;
}

interface LiveTileProps extends Pick<Props, 'filters' | 'periods'> {
    tile: Tile;
    marks: Record<string, string>;
}

function LiveTile({ tile, marks, filters, periods }: LiveTileProps) {
    const saved = tile.question.period;
    // What is about all time, such as the orders to send, stays that way...
    const chosen = !saved || saved.id === 'all' ? '' : filters.period;
    const days =
        !chosen && saved?.id === 'custom'
            ? `${saved.from} to ${saved.to}`
            : periods.find(({ value }) => value !== 'all' && value === (chosen || saved?.id))?.name;

    const asked = useAnswer(
        answerPath(tile.report_id, 'answer', {
            period: { id: chosen, from: '', to: '' },
            store: filters.store_id ? String(filters.store_id) : '',
        }),
        marks,
    );

    return (
        <Card className={cn('min-w-0 gap-3', spans[tile.width])}>
            <CardHeader>
                <CardTitle className="text-sm">
                    <Link
                        href={`/admin/reports/${tile.report_id}`}
                        className="rounded outline-none hover:underline focus-visible:ring-[3px] focus-visible:ring-ring/50"
                    >
                        {tile.name}
                    </Link>
                </CardTitle>
                {days && <CardDescription className="text-xs">{days}</CardDescription>}
            </CardHeader>
            <CardContent>
                <AskedChart asked={asked} chart={tile.chart} />
            </CardContent>
        </Card>
    );
}

const widths: [string, string][] = [
    ['1', 'Small'],
    ['2', 'Half'],
    ['3', 'Wide'],
    ['4', 'Full width'],
];

function Arrange({ dashboard, tiles, choices, can_share, close }: Props & { close: () => void }) {
    const form = useForm({
        name: dashboard.name,
        shared: dashboard.shared,
        tiles: tiles.map(({ report_id, width }) => ({ report_id, width })),
    });
    const { data, errors } = form;
    const [dragged, setDragged] = useState<number | null>(null);
    const names = new Map([
        ...choices.map(({ id, name }) => [id, name] as const),
        ...tiles.map(({ report_id, name }) => [report_id, name] as const),
    ]);
    const unused = choices.filter(({ id }) => !data.tiles.some(({ report_id }) => report_id === id));

    const move = (from: number, to: number) => {
        const next = [...data.tiles];
        next.splice(to, 0, ...next.splice(from, 1));
        form.setData('tiles', next);
    };
    const over = (event: DragEvent, i: number) => {
        if (dragged === null) {
            return;
        }

        event.preventDefault();
        if (dragged !== i) {
            move(dragged, i);
            setDragged(i);
        }
    };

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(`/admin/dashboards/${dashboard.id}`, { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-6">
            <PageHeader title="Edit dashboard" back={{ href: '/admin/reports', label: 'Reports' }}>
                <Button type="button" variant="outline" onClick={close}>
                    Cancel
                </Button>
                <Button type="submit" disabled={form.processing}>
                    Save
                </Button>
            </PageHeader>
            <Card>
                <CardContent className="grid gap-4">
                    <TextField
                        label="Name"
                        required
                        maxLength={120}
                        value={data.name}
                        error={errors.name}
                        onChange={(name) => form.setData('name', name)}
                    />
                    {(can_share || data.shared) && (
                        <CheckField
                            label="Share with everyone on staff"
                            help="That shares the reports on it too. People only see the numbers that their role lets them see."
                            checked={data.shared}
                            onChange={(shared) => form.setData('shared', shared)}
                        />
                    )}
                    {[errors.shared, errors.tiles].filter(Boolean).map((error) => (
                        <p key={error} role="alert" className="text-sm text-destructive">
                            {error}
                        </p>
                    ))}
                </CardContent>
            </Card>
            <Grid>
                {data.tiles.map(({ report_id, width }, i) => {
                    const name = names.get(report_id) ?? 'Report';

                    return (
                        <div
                            key={report_id}
                            draggable
                            onDragStart={() => setDragged(i)}
                            onDragEnd={() => setDragged(null)}
                            onDragOver={(event) => over(event, i)}
                            className={cn(
                                'grid min-w-0 cursor-grab content-between gap-3 rounded-lg border border-dashed bg-card p-3',
                                spans[width],
                                dragged === i && 'opacity-50',
                            )}
                        >
                            <span className="flex min-w-0 items-start gap-1.5 text-sm font-medium">
                                <GripVertical className="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden />
                                {name}
                            </span>
                            <span className="flex flex-wrap items-center gap-1">
                                <Select
                                    aria-label={`Width of ${name}`}
                                    className="min-w-0 flex-1"
                                    value={String(width)}
                                    options={widths}
                                    onChange={({ target }) =>
                                        form.setData(
                                            'tiles',
                                            data.tiles.map((tile, j) =>
                                                j === i ? { ...tile, width: Number(target.value) } : tile,
                                            ),
                                        )
                                    }
                                />
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="icon"
                                    aria-label={`Move ${name} forward`}
                                    disabled={i === 0}
                                    onClick={() => move(i, i - 1)}
                                >
                                    <ArrowLeft className="size-4" aria-hidden />
                                </Button>
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="icon"
                                    aria-label={`Move ${name} back`}
                                    disabled={i === data.tiles.length - 1}
                                    onClick={() => move(i, i + 1)}
                                >
                                    <ArrowRight className="size-4" aria-hidden />
                                </Button>
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="icon"
                                    aria-label={`Take ${name} off this dashboard`}
                                    onClick={() =>
                                        form.setData(
                                            'tiles',
                                            data.tiles.filter((_, j) => j !== i),
                                        )
                                    }
                                >
                                    <X className="size-4" aria-hidden />
                                </Button>
                            </span>
                        </div>
                    );
                })}
            </Grid>
            <div className="flex flex-wrap items-center gap-3">
                <div className="w-full sm:w-72">
                    <Picker
                        label="Add a report you have"
                        options={unused.map(({ id, name }) => ({ id: String(id), name }))}
                        onPick={(id) => {
                            const chart = choices.find((choice) => String(choice.id) === id)?.chart;
                            form.setData('tiles', [
                                ...data.tiles,
                                { report_id: Number(id), width: chart === 'number' ? 1 : 2 },
                            ]);
                        }}
                    />
                </div>
                {!form.isDirty && (
                    <Button asChild variant="outline">
                        <Link href={`/admin/reports/create?dashboard=${dashboard.id}`}>Build a new one</Link>
                    </Button>
                )}
                <span className="sm:ml-auto">
                    <Confirm
                        label="Delete dashboard"
                        question={`Delete "${dashboard.name}"? Its reports stay.`}
                        href={`/admin/dashboards/${dashboard.id}`}
                    />
                </span>
            </div>
        </form>
    );
}
