import { Link, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

import { PageHeader } from '@/components/admin';
import { Badge } from '@/components/ui/badge';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useCan } from '@/lib/access';
import { useMoney } from '@/lib/money';
import {
    ago,
    type ConnectionRow,
    fieldLabels,
    jobKinds,
    type Listing,
    listingStates,
    type Place,
    show,
    type Side,
    type Standing,
    standings,
    type State,
    type SyncChange,
    type SyncConnection,
    type SyncJob,
} from '@/lib/sync';
import { cn } from '@/lib/utils';

export function SyncHeader({ title, children }: { title: string; children?: ReactNode }) {
    const { url } = usePage();
    const can = useCan();
    const path = url.split('?')[0] ?? '';
    const tabs: [string, string][] = [
        ['/admin/sync', 'Overview'],
        ['/admin/sync/products', 'Products'],
        ['/admin/sync/selling', "Where it's sold"],
        ['/admin/sync/matches', 'Matches'],
        ['/admin/sync/comparison', 'Comparison'],
        ['/admin/sync/jobs', 'Jobs'],
    ];

    if (can('sync.setup')) {
        tabs.push(['/admin/sync/rules', 'Rules']);
    }

    return (
        <header className="space-y-4">
            <PageHeader title={title}>{children}</PageHeader>
            <nav aria-label="Sync" className="flex gap-4 overflow-x-auto border-b text-sm">
                {tabs.map(([to, label]) => {
                    const active = to === '/admin/sync' ? path === to : path.startsWith(to);

                    return (
                        <Link
                            key={to}
                            href={to}
                            aria-current={active ? 'page' : undefined}
                            className={cn(
                                '-mb-px shrink-0 border-b-2 border-transparent pb-2 text-muted-foreground hover:text-foreground',
                                active && 'border-foreground font-medium text-foreground',
                            )}
                        >
                            {label}
                        </Link>
                    );
                })}
            </nav>
        </header>
    );
}

const listingTones: Record<Listing['status'], string> = {
    waiting: 'bg-warning-soft text-warning',
    live: 'bg-success-soft text-success',
    refused: 'bg-danger-soft text-destructive',
    ending: 'bg-warning-soft text-warning',
    ended: 'bg-secondary text-muted-foreground',
};

export function ListingBadge({ status }: { status: Listing['status'] }) {
    return (
        <Badge variant="secondary" className={listingTones[status]}>
            {listingStates[status]}
        </Badge>
    );
}

const states: Record<State, string> = {
    setup: 'Not set up yet',
    failing: 'Not working',
    paused: 'Paused',
    reading: 'Reading for the first time',
    held: 'Changes held back',
    watching: 'Only reading',
    live: 'In sync',
};

export function StateBadge({ connection }: { connection: ConnectionRow }) {
    const { state, running, waiting, refused } = connection;
    const busy = running !== null && state !== 'reading';
    const stuck = state === 'live' && refused > 0;
    const behind = state === 'live' && !stuck && waiting.products + waiting.levels + waiting.additions > 0;
    const text = busy ? 'Syncing now' : behind ? 'Sending changes' : stuck ? 'Needs a person' : states[state];

    return (
        <Badge
            variant="secondary"
            className={
                ['failing', 'held'].includes(state) || stuck
                    ? 'bg-danger-soft text-destructive'
                    : state === 'live' && !behind
                      ? 'bg-success-soft text-success'
                      : undefined
            }
        >
            {(running || behind) && <span className="size-1.5 animate-pulse rounded-full bg-current" aria-hidden />}
            {text}
        </Badge>
    );
}

const troubled: Standing[] = ['alike', 'no_sku', 'refused'];

export function StandingBadge({ standing }: { standing: Standing }) {
    return (
        <Badge
            variant="secondary"
            className={cn(
                standing === 'there' && 'bg-success-soft text-success',
                troubled.includes(standing) && 'bg-warning-soft text-warning',
            )}
        >
            {standings[standing]}
        </Badge>
    );
}

export function JobTable({ jobs, connections }: { jobs: SyncJob[]; connections: SyncConnection[] }) {
    return (
        <Table>
            <TableHeader>
                <TableRow>
                    <TableHead>Job</TableHead>
                    <TableHead>Connection</TableHead>
                    <TableHead>Started</TableHead>
                    <TableHead className="text-right">Checked</TableHead>
                    <TableHead className="text-right">Received</TableHead>
                    <TableHead className="text-right">Sent</TableHead>
                    <TableHead className="text-right">Orders</TableHead>
                    <TableHead className="text-right">Refused</TableHead>
                    <TableHead>Result</TableHead>
                </TableRow>
            </TableHeader>
            <TableBody>
                {jobs.map((job) => (
                    <TableRow key={job.id}>
                        <TableCell className="font-medium">
                            <Link href={`/admin/sync/jobs/${job.id}`} className="underline-offset-4 hover:underline">
                                {jobKinds[job.kind]}
                            </Link>
                        </TableCell>
                        <TableCell>{connections.find((c) => c.id === job.connection_id)?.name}</TableCell>
                        <TableCell>{ago(job.started_at)}</TableCell>
                        <TableCell className="text-right tabular-nums">{job.checked}</TableCell>
                        <TableCell className="text-right tabular-nums">{job.received}</TableCell>
                        <TableCell className="text-right tabular-nums">{job.sent}</TableCell>
                        <TableCell className="text-right tabular-nums">{job.orders}</TableCell>
                        <TableCell className="text-right tabular-nums">{job.failed}</TableCell>
                        <TableCell>
                            <JobStatus job={job} />
                        </TableCell>
                    </TableRow>
                ))}
            </TableBody>
        </Table>
    );
}

export function JobStatus({ job }: { job: SyncJob }) {
    if (job.status === 'failed') {
        return <Badge variant="destructive">Failed</Badge>;
    }

    return (
        <Badge variant={job.status === 'running' ? 'outline' : 'secondary'}>
            {job.status === 'running' && (
                <span className="size-1.5 animate-pulse rounded-full bg-current" aria-hidden />
            )}
            {job.status === 'running' ? 'Running' : 'Done'}
        </Badge>
    );
}

interface ChangesProps {
    changes: SyncChange[];
    connections: SyncConnection[];
    places?: Place[];
    /** Names what a change is about: a product, or a variant of one. */
    subject: (change: SyncChange) => ReactNode;
}

export function ChangeTable({ changes, connections, places = [], subject }: ChangesProps) {
    const { currency } = useMoney();

    const what = (change: SyncChange) => {
        const system = connections.find((c) => c.id === change.connection_id)?.name ?? 'A connection';
        const field = fieldLabels[change.field] ?? '';
        const place = places.find((p) => p.id === change.place_id);
        const about = place ? `${field} at ${place.name}` : field;

        switch (change.kind) {
            case 'received':
                return `${about} changed in ${system}`;
            case 'sent':
                return `${about} sent to ${system}`;
            case 'conflict':
                return `${about} changed in ${system} and elsewhere`;
            default:
                return `${system} refused ${about ? about.toLowerCase() : 'the change'}`;
        }
    };

    return (
        <Table>
            <TableHeader>
                <TableRow>
                    <TableHead>When</TableHead>
                    <TableHead>What</TableHead>
                    <TableHead>About</TableHead>
                    <TableHead>Before</TableHead>
                    <TableHead>After</TableHead>
                </TableRow>
            </TableHeader>
            <TableBody>
                {changes.map((change) => (
                    <TableRow key={change.id}>
                        <TableCell>{ago(change.created_at)}</TableCell>
                        <TableCell className="whitespace-normal">
                            {what(change)}
                            {change.message && <p className="text-xs text-muted-foreground">{change.message}</p>}
                        </TableCell>
                        <TableCell className="whitespace-normal">{subject(change)}</TableCell>
                        <TableCell className="max-w-48 truncate">
                            {change.field && change.kind !== 'refused'
                                ? show(change.field, change.before, currency)
                                : ''}
                        </TableCell>
                        <TableCell className="max-w-48 truncate">
                            {change.field && change.kind !== 'refused'
                                ? show(change.field, change.after, currency)
                                : ''}
                        </TableCell>
                    </TableRow>
                ))}
            </TableBody>
        </Table>
    );
}

/** One product in a list of matches, with what tells it apart. */
export function SideCell({ side }: { side: Side }) {
    const { currency } = useMoney();
    const { sku, barcode, price } = side.fields;

    return (
        <TableCell className="align-top whitespace-normal">
            <Link
                href={`/admin/sync/products/${side.product_id}`}
                className="font-medium underline-offset-4 hover:underline"
            >
                {side.title}
            </Link>
            <p className="text-xs text-muted-foreground">
                {side.connections}, {price ? show('price', price, currency) : 'no price'},{' '}
                {side.stock === null ? 'stock not counted' : `${side.stock} in stock`}
            </p>
            <p className="text-xs text-muted-foreground">
                {sku ? `SKU ${sku}` : 'No SKU'}, {barcode ? `barcode ${barcode}` : 'no barcode'}
            </p>
        </TableCell>
    );
}
