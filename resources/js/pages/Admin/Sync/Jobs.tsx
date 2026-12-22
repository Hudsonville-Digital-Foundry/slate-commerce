import { router, usePoll } from '@inertiajs/react';

import { Empty, Pager } from '@/components/admin';
import { Select } from '@/components/field';
import { JobTable, SyncHeader } from '@/components/sync';
import { Card, CardContent } from '@/components/ui/card';
import type { SyncConnection, SyncJob } from '@/lib/sync';
import type { Paginated } from '@/types';

interface Props {
    jobs: Paginated<SyncJob>;
    connections: SyncConnection[];
    filters: { connection: number; status: string };
}

export default function Jobs({ jobs, connections, filters }: Props) {
    usePoll(3000, { only: ['jobs'] });

    const filter = (values: Partial<Props['filters']>) => {
        const all = { ...filters, ...values };
        router.get(
            '/admin/sync/jobs',
            {
                ...(all.connection ? { connection: all.connection } : {}),
                ...(all.status ? { status: all.status } : {}),
            },
            { preserveState: true },
        );
    };

    return (
        <>
            <SyncHeader title="Sync jobs" />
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
                    aria-label="Result"
                    value={filters.status}
                    options={[
                        ['', 'Any result'],
                        ['running', 'Running'],
                        ['succeeded', 'Done'],
                        ['failed', 'Failed'],
                    ]}
                    onChange={(e) => filter({ status: e.target.value })}
                />
                <p className="text-sm text-muted-foreground">Checks that found nothing new aren&apos;t listed.</p>
            </div>
            {jobs.data.length === 0 ? (
                <Empty>No jobs yet.</Empty>
            ) : (
                <Card>
                    <CardContent>
                        <JobTable jobs={jobs.data} connections={connections} />
                    </CardContent>
                </Card>
            )}
            <Pager page={jobs} />
        </>
    );
}
