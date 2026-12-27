import { router, usePage } from '@inertiajs/react';

import { Confirm, Status } from '@/components/admin';
import { Properties } from '@/components/properties';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useCan } from '@/lib/access';
import type { PrintJob, PrintsDesk } from '@/types';

/** What the shared status label shows for a print job. */
const stateOf = ({ status, printing }: PrintJob) =>
    ({
        held: 'needs_a_look',
        waiting: 'joining_the_queue',
        queued: printing > 0 ? 'printing' : 'in_the_queue',
        printed: 'printed',
        failed: 'failed',
        canceling: 'leaving_the_queue',
        canceled: 'not_printed',
    })[status];

const fileOf = ({ service, file_name, plate, plate_name, printer }: PrintJob) =>
    [
        service === 'printago' ? `${file_name} in Printago` : file_name,
        plate > 0 && (plate_name || `Plate ${plate}`),
        printer,
    ]
        .filter(Boolean)
        .join(', ');

export function PrintJobs({ jobs }: { jobs: PrintJob[] }) {
    const works = useCan()('prints.work');

    return (
        <ul className="divide-y">
            {jobs.map((job) => {
                const name = [job.title, job.variant_title].filter(Boolean).join(', ');
                const stopped = ['held', 'failed', 'canceled'].includes(job.status);

                return (
                    <li
                        key={job.id}
                        className="flex flex-wrap items-start justify-between gap-3 py-3 first:pt-0 last:pb-0"
                    >
                        <div className="grid min-w-0 gap-1">
                            <p className="flex flex-wrap items-center gap-2 font-medium">
                                {name}
                                <Status value={stateOf(job)} />
                            </p>
                            <p className="break-words text-muted-foreground">{fileOf(job)}</p>
                            <p className="text-muted-foreground tabular-nums">
                                {job.printed} of {job.prints} {job.prints === 1 ? 'print' : 'prints'} done
                                {job.printing > 0 && `, ${job.printing} on a printer`}
                            </p>
                            {job.status === 'held' && (
                                <>
                                    <Properties of={job.properties} />
                                    <p>The customer asked for something special. Print it when the file is right.</p>
                                </>
                            )}
                            {job.problem && (
                                <p className={job.status === 'failed' ? 'text-destructive' : 'text-warning'}>
                                    {job.problem}
                                </p>
                            )}
                        </div>
                        <div className={works ? 'flex items-center gap-1' : 'hidden'}>
                            {stopped && (
                                <Button
                                    variant="outline"
                                    size="sm"
                                    aria-label={`${job.status === 'failed' ? 'Try again' : 'Print it'}: ${name}`}
                                    onClick={() =>
                                        router.post(`/admin/prints/${job.id}/retries`, {}, { preserveScroll: true })
                                    }
                                >
                                    {job.status === 'failed' ? 'Try again' : 'Print it'}
                                </Button>
                            )}
                            {['held', 'waiting', 'queued', 'failed'].includes(job.status) && (
                                <Confirm
                                    label="Don't print"
                                    question={`Take ${name} out of the print queue? A print that already started keeps going.`}
                                    href={`/admin/prints/${job.id}`}
                                />
                            )}
                        </div>
                    </li>
                );
            })}
        </ul>
    );
}

/** The prints of an order, or a way to start them. */
export function OrderPrints({ orderId, desk }: { orderId: number; desk: PrintsDesk }) {
    const works = useCan()('prints.work');
    const problem = usePage().props.errors?.job;

    if (!desk.on || (desk.jobs.length === 0 && !desk.printable)) {
        return null;
    }

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Prints</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4 text-sm">
                {problem && (
                    <p role="alert" className="text-destructive">
                        {problem}
                    </p>
                )}
                {desk.jobs.length > 0 && <PrintJobs jobs={desk.jobs} />}
                {desk.printable && works && (
                    <div className="flex flex-wrap items-center justify-between gap-3">
                        <p className="text-muted-foreground">
                            {desk.jobs.length > 0
                                ? 'There is more on this order that you have a print file for.'
                                : 'You have print files for this order, but nothing is in the queue.'}
                        </p>
                        <Button
                            variant="outline"
                            size="sm"
                            onClick={() => router.post(`/admin/orders/${orderId}/prints`, {}, { preserveScroll: true })}
                        >
                            {desk.jobs.length > 0 ? 'Print the rest' : 'Print this order'}
                        </Button>
                    </div>
                )}
            </CardContent>
        </Card>
    );
}
