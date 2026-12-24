import { Link, usePage, usePoll } from '@inertiajs/react';

import { Notice, PageHeader } from '@/components/admin';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { UsageChart } from '@/components/usage-chart';
import { ago, count } from '@/lib/sync';
import { formatBytes } from '@/lib/units';
import { cn } from '@/lib/utils';

interface Process {
    id: number;
    host: string;
    kind: 'server' | 'worker';
    started_at: string;
    cpu: number | null;
    cpu_limit: number | null;
    own_cpu: number | null;
    memory: number | null;
    memory_limit: number | null;
    own_memory: number | null;
    disk: number | null;
    disk_limit: number | null;
    busy: number | null;
}

interface Work {
    name: string;
    path: string;
    waiting: number;
    running: number;
    failed: number;
    oldest: string | null;
}

interface Point {
    at: string;
    cpu: number | null;
    memory: number | null;
    disk: number | null;
}

interface Props {
    processes: Process[];
    history: Point[];
    database: { size: number; connections: number; connection_limit: number };
    work: Work[];
    filters: { range: string };
    now: string;
    span: { reach: number; step: number };
}

const ranges = [
    ['hour', 'Last hour'],
    ['day', 'Last 24 hours'],
    ['week', 'Last 7 days'],
] as const;

const charts = [
    ['cpu', 'CPU'],
    ['memory', 'Memory'],
    ['disk', 'Disk'],
] as const;

/** From here on something is about to run out. */
const full = 0.9;
/** Work that is this late, in milliseconds, isn't being picked up. */
const late = 10 * 60 * 1000;

export default function Monitor({ processes, history, database, work, filters, now, span }: Props) {
    usePoll(5000);

    return (
        <>
            <PageHeader
                title="System monitor"
                description="What Slate and its server use, and what is going on in the background."
            />
            <Problems processes={processes} database={database} work={work} now={now} />
            <div className="grid gap-4 lg:grid-cols-2">
                {processes.map((process) => (
                    <ProcessCard key={process.id} process={process} />
                ))}
                <Card>
                    <CardHeader>
                        <CardTitle>
                            <h2>Database</h2>
                        </CardTitle>
                        <p className="text-sm text-muted-foreground">{formatBytes(database.size)} of store data</p>
                    </CardHeader>
                    <CardContent>
                        <Meter
                            label="Connections"
                            used={database.connections}
                            limit={database.connection_limit}
                            format={(value) => value.toLocaleString()}
                        />
                    </CardContent>
                </Card>
            </div>
            <WorkCard work={work} />
            <section className="space-y-4">
                <div className="flex flex-wrap items-center justify-between gap-3">
                    <h2 className="text-lg font-semibold tracking-tight">Over time</h2>
                    <nav aria-label="Period" className="flex flex-wrap gap-1">
                        {ranges.map(([range, label]) => (
                            <Button
                                key={range}
                                asChild
                                size="sm"
                                variant={filters.range === range ? 'secondary' : 'ghost'}
                            >
                                <Link
                                    href={`/admin/monitor?range=${range}`}
                                    preserveScroll
                                    preserveState
                                    aria-current={filters.range === range ? 'true' : undefined}
                                >
                                    {label}
                                </Link>
                            </Button>
                        ))}
                    </nav>
                </div>
                <div className="grid gap-4 lg:grid-cols-3">
                    {charts.map(([key, label]) => (
                        <Card key={key}>
                            <CardHeader>
                                <CardTitle>
                                    <h3>{label}</h3>
                                </CardTitle>
                            </CardHeader>
                            <CardContent>
                                <UsageChart
                                    label={label}
                                    points={history.map((point) => ({ at: point.at, value: point[key] }))}
                                    until={now}
                                    reach={span.reach}
                                    step={span.step}
                                />
                            </CardContent>
                        </Card>
                    ))}
                </div>
                {processes.length > 1 && (
                    <p className="text-sm text-muted-foreground">
                        With several servers, the charts show the busiest one at each moment.
                    </p>
                )}
            </section>
        </>
    );
}

function Problems({ processes, database, work, now }: Pick<Props, 'processes' | 'database' | 'work' | 'now'>) {
    const { paused } = usePage().props;
    const over = (used: number | null, limit: number | null) => used !== null && !!limit && used / limit >= full;
    const where = (process: Process) => (processes.length > 1 ? ` on ${process.host}` : '');
    const problems: string[] = [];

    if (processes.length === 0) {
        problems.push('No server has reported what it uses in the last minute. The first numbers can take a moment.');
    }

    for (const process of processes) {
        if (over(process.disk, process.disk_limit)) {
            problems.push(
                `The disk${where(process)} is almost full. Make room or get a bigger one: the store stops working when it is full.`,
            );
        }
        if (over(process.memory, process.memory_limit)) {
            problems.push(
                `Memory${where(process)} is almost used up. If it runs out, Slate is stopped and has to start again.`,
            );
        }
        if (process.busy !== null && process.busy >= full) {
            problems.push(`The CPU${where(process)} has been busy for the last five minutes, so pages may be slow.`);
        }
    }

    if (over(database.connections, database.connection_limit)) {
        problems.push('The database is almost out of connections. When none are left, pages fail to load.');
    }

    for (const { name, oldest } of work) {
        if (!paused && oldest && new Date(now).getTime() - new Date(oldest).getTime() > late) {
            problems.push(`${name}: the first in line should have started ${ago(oldest)}.`);
        }
    }

    return problems.map((problem) => <Notice key={problem}>{problem}</Notice>);
}

function ProcessCard({ process }: { process: Process }) {
    const cores = (value: number) =>
        value > 0 && value < 0.1
            ? `less than ${(0.1).toLocaleString()}`
            : value.toLocaleString(undefined, { maximumFractionDigits: 1 });
    const measured = process.cpu_limit !== null && process.memory_limit !== null;

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>{process.kind === 'server' ? 'Web server' : 'Worker'}</h2>
                </CardTitle>
                <p className="text-sm text-muted-foreground">
                    <span className="break-all">{process.host}</span>, started {ago(process.started_at)}
                </p>
            </CardHeader>
            <CardContent className="space-y-5">
                {!measured && (
                    <p className="text-sm text-muted-foreground">
                        CPU and memory can only be measured when Slate runs on Linux.
                    </p>
                )}
                {process.cpu_limit !== null && (
                    <Meter
                        label="CPU"
                        used={process.cpu}
                        limit={process.cpu_limit}
                        format={cores}
                        unit={process.cpu_limit === 1 ? 'core' : 'cores'}
                        own={process.own_cpu}
                    />
                )}
                {process.memory_limit !== null && (
                    <Meter
                        label="Memory"
                        used={process.memory}
                        limit={process.memory_limit}
                        format={formatBytes}
                        own={process.own_memory}
                    />
                )}
                {process.disk_limit !== null && (
                    <Meter label="Disk" used={process.disk} limit={process.disk_limit} format={formatBytes} />
                )}
            </CardContent>
        </Card>
    );
}

interface MeterProps {
    label: string;
    used: number | null;
    limit: number;
    format: (value: number) => string;
    unit?: string;
    /** Slate's part of what is used. Left out when Slate is all of it. */
    own?: number | null;
}

function Meter({ label, used, limit, format, unit = '', own = null }: MeterProps) {
    const share = used === null || limit === 0 ? null : Math.min(used / limit, 1);

    return (
        <div className="space-y-1.5 text-sm">
            <div className="flex flex-wrap items-baseline justify-between gap-x-3">
                <span className="font-medium">{label}</span>
                <span className="text-muted-foreground tabular-nums">
                    {share === null || used === null ? (
                        'Measuring…'
                    ) : (
                        <>
                            <strong className="font-semibold text-foreground">{Math.round(share * 100)}%</strong>{' '}
                            {format(used)} of {format(limit)} {unit}
                        </>
                    )}
                </span>
            </div>
            <div
                role="meter"
                aria-label={label}
                aria-valuemin={0}
                aria-valuemax={100}
                aria-valuenow={Math.round((share ?? 0) * 100)}
                className="h-2 overflow-hidden rounded-full bg-muted"
            >
                <div
                    className={cn(
                        'h-full rounded-full transition-[width] motion-reduce:transition-none',
                        share !== null && share >= full ? 'bg-destructive' : 'bg-chart',
                    )}
                    style={{ width: `${(share ?? 0) * 100}%` }}
                />
            </div>
            {own !== null && used !== null && own !== used && (
                <p className="text-xs text-muted-foreground tabular-nums">
                    Slate uses {format(own)} {unit} of this
                </p>
            )}
        </div>
    );
}

function WorkCard({ work }: { work: Work[] }) {
    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Background work</h2>
                </CardTitle>
            </CardHeader>
            <CardContent>
                <Table>
                    <TableHeader>
                        <TableRow>
                            <TableHead>Work</TableHead>
                            <TableHead className="text-right">Waiting</TableHead>
                            <TableHead className="text-right">Running</TableHead>
                            <TableHead className="text-right">Failed</TableHead>
                            <TableHead>State</TableHead>
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {work.map((row) => (
                            <TableRow key={row.name}>
                                <TableCell className="font-medium whitespace-normal">
                                    <Link href={row.path} className="underline-offset-4 hover:underline">
                                        {row.name}
                                    </Link>
                                </TableCell>
                                <TableCell className="text-right tabular-nums">{row.waiting}</TableCell>
                                <TableCell className="text-right tabular-nums">{row.running}</TableCell>
                                <TableCell className="text-right tabular-nums">{row.failed}</TableCell>
                                <TableCell>
                                    <WorkState row={row} />
                                </TableCell>
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
            </CardContent>
        </Card>
    );
}

function WorkState({ row }: { row: Work }) {
    if (row.failed > 0) {
        return (
            <Badge variant="secondary" className="bg-danger-soft text-destructive">
                {count(row.failed, 'needs', 'need')} a person
            </Badge>
        );
    }

    if (row.running > 0) {
        return (
            <Badge variant="outline">
                <span className="size-1.5 animate-pulse rounded-full bg-current" aria-hidden />
                Working
            </Badge>
        );
    }

    return <Badge variant="secondary">{row.waiting > 0 ? 'Waiting' : 'Nothing to do'}</Badge>;
}
