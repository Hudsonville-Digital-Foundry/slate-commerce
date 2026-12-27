import { Link, usePage } from '@inertiajs/react';
import { Printer } from 'lucide-react';

import { Empty, Notice, PageHeader, Pager, Status } from '@/components/admin';
import { PrintJobs } from '@/components/print-jobs';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useCan } from '@/lib/access';
import { formatDate } from '@/lib/money';
import type { Paginated, PrintJob, PrintService } from '@/types';

interface PrintedOrder {
    id: number;
    number: string;
    placed_at: string;
    jobs: PrintJob[];
}

interface Props {
    orders: PrintedOrder[];
    page: Paginated<unknown>;
    has_files: boolean;
    services: PrintService[];
}

const stateOf = ({ jobs }: PrintedOrder) => {
    if (jobs.some(({ status }) => status === 'held' || status === 'failed')) {
        return 'needs_you';
    }

    if (jobs.some(({ status }) => status === 'waiting' || status === 'queued')) {
        return 'not_done_yet';
    }

    return jobs.some(({ status }) => status === 'printed') ? 'ready_to_pack' : 'nothing_to_print';
};

export default function Index({ orders, page, has_files, services }: Props) {
    const { props } = usePage();
    const manages = useCan()('prints.manage');
    const problem = props.errors?.job;
    const names = services.map(({ name }) => name).join(' or ');

    return (
        <>
            <PageHeader title="Prints" description="What your 3D printers are making for open orders.">
                {manages && (
                    <Button asChild variant="outline">
                        <Link href="/admin/print-files">Print files</Link>
                    </Button>
                )}
            </PageHeader>
            {problem && <Notice tone="danger">{problem}</Notice>}
            {orders.length === 0 ? (
                <Empty
                    icon={Printer}
                    title={has_files ? 'Nothing to print' : 'No print files yet'}
                    action={
                        !has_files &&
                        manages && (
                            <Button asChild>
                                <Link href="/admin/print-files">Choose print files</Link>
                            </Button>
                        )
                    }
                >
                    {has_files
                        ? `When someone orders something you print, it goes to ${names} and shows up here until you've sent it.`
                        : `Tell Slate what makes which product in ${names}. After that, paid orders go there without you.`}
                </Empty>
            ) : (
                orders.map((order) => (
                    <Card key={order.id}>
                        <CardHeader>
                            <CardTitle className="flex flex-wrap items-center gap-2">
                                <h2>
                                    <Link
                                        href={`/admin/orders/${order.id}`}
                                        className="underline-offset-4 hover:underline"
                                    >
                                        Order {order.number}
                                    </Link>
                                </h2>
                                <Status value={stateOf(order)} />
                                <span className="text-sm font-normal text-muted-foreground">
                                    {formatDate(order.placed_at)}
                                </span>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="text-sm">
                            <PrintJobs jobs={order.jobs} />
                        </CardContent>
                    </Card>
                ))
            )}
            <Pager page={page} />
        </>
    );
}
