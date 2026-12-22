import { Link, usePoll } from '@inertiajs/react';

import { Empty, Pager } from '@/components/admin';
import { ChangeTable, JobStatus, SyncHeader } from '@/components/sync';
import { Card, CardContent } from '@/components/ui/card';
import { formatDate } from '@/lib/money';
import { jobKinds, type SyncChange, type SyncConnection, type SyncJob } from '@/lib/sync';
import type { Paginated } from '@/types';

interface Props {
    job: SyncJob;
    connection: SyncConnection;
    changes: Paginated<SyncChange>;
}

export default function Job({ job, connection, changes }: Props) {
    usePoll(3000, { only: ['job', 'changes'] });

    const facts: [string, string | number][] = [
        ['Started', formatDate(job.started_at)],
        ['Finished', job.finished_at ? formatDate(job.finished_at) : 'Not yet'],
        ['Products checked', job.checked],
        ['Changes received', job.received],
        ['Changes sent', job.sent],
        ['Orders copied', job.orders],
        ['Refused', job.failed],
    ];

    return (
        <>
            <SyncHeader title={`${jobKinds[job.kind]}: ${connection.name}`}>
                <JobStatus job={job} />
            </SyncHeader>
            {job.error && (
                <p
                    role="alert"
                    className="rounded-md border border-destructive bg-card px-4 py-3 text-sm text-destructive"
                >
                    {job.error}
                </p>
            )}
            <dl className="grid grid-cols-2 gap-4 text-sm md:grid-cols-7">
                {facts.map(([label, value]) => (
                    <div key={label}>
                        <dt className="text-xs text-muted-foreground">{label}</dt>
                        <dd className="font-medium tabular-nums">{value}</dd>
                    </div>
                ))}
            </dl>
            {changes.data.length === 0 ? (
                <Empty>{job.orders > 0 ? 'This job changed no products or stock.' : 'This job changed nothing.'}</Empty>
            ) : (
                <Card>
                    <CardContent>
                        <ChangeTable
                            changes={changes.data}
                            connections={[connection]}
                            subject={(change) => (
                                <Link
                                    href={`/admin/sync/products/${change.product_id}`}
                                    className="underline-offset-4 hover:underline"
                                >
                                    {change.product?.fields.title || 'Untitled'}
                                </Link>
                            )}
                        />
                    </CardContent>
                </Card>
            )}
            <Pager page={changes} />
        </>
    );
}
