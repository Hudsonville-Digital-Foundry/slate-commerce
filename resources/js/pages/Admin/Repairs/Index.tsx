import { Link } from '@inertiajs/react';
import { SearchX, Wrench } from 'lucide-react';

import { Empty, PageHeader, Pager, Search, Status } from '@/components/admin';
import { Select } from '@/components/field';
import { personOf } from '@/components/lookups';
import { StoreFilter } from '@/components/stores';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { formatDate, useMoney } from '@/lib/money';
import { isOver, paidOf, type Repair, totalOf } from '@/lib/repairs';
import type { Paginated } from '@/types';

interface Props {
    repairs: Paginated<Repair>;
    /** The ids of repairs that wait for parts which have all arrived. */
    supplied: number[];
    filters: { search: string; status: string; store_id: number };
}

export default function Index({ repairs, supplied, filters }: Props) {
    const { money } = useMoney();
    const filtered = Object.values(filters).some(Boolean);
    const late = (repair: Repair) =>
        repair.due_at !== null && !isOver(repair) && repair.status !== 'ready' && new Date(repair.due_at) < new Date();

    return (
        <>
            <PageHeader title="Repairs" description="Devices that customers left with you.">
                <Button asChild>
                    <Link href="/admin/repairs/create">New repair</Link>
                </Button>
            </PageHeader>
            <Search path="/admin/repairs" placeholder="Number, device, serial or customer" filters={filters}>
                <StoreFilter value={filters.store_id} />
                <Select
                    name="status"
                    aria-label="Status"
                    defaultValue={filters.status}
                    options={[
                        ['', 'In the store'],
                        ['received', 'Received'],
                        ['estimated', 'Waiting for approval'],
                        ['working', 'Being repaired'],
                        ['waiting_for_parts', 'Waiting for parts'],
                        ['ready', 'Ready to pick up'],
                        ['picked_up', 'Picked up'],
                        ['canceled', 'Canceled'],
                        ['all', 'All repairs'],
                    ]}
                />
            </Search>
            {repairs.data.length === 0 ? (
                <Empty icon={filtered ? SearchX : Wrench} title={filtered ? 'No repairs match' : 'Nothing to repair'}>
                    {filtered
                        ? 'Try another search, or clear the filters.'
                        : 'Write down what a customer brings in. They get a page where they can approve the estimate and pay.'}
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Repair</TableHead>
                                    <TableHead>Device</TableHead>
                                    <TableHead>Customer</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead>Promised for</TableHead>
                                    <TableHead className="text-right">Left to pay</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {repairs.data.map((repair) => (
                                    <TableRow key={repair.id}>
                                        <TableCell>
                                            <Link
                                                href={`/admin/repairs/${repair.id}`}
                                                className="font-medium underline-offset-4 hover:underline"
                                            >
                                                {repair.number}
                                            </Link>
                                            <p className="text-xs text-muted-foreground">
                                                {formatDate(repair.created_at)}
                                            </p>
                                        </TableCell>
                                        <TableCell className="max-w-60 truncate">{repair.device}</TableCell>
                                        <TableCell>
                                            {repair.customer &&
                                                (personOf(repair.customer).name || repair.customer.email)}
                                        </TableCell>
                                        <TableCell>
                                            <Status value={repair.status} />
                                            {supplied.includes(repair.id) && (
                                                <p className="mt-1 text-xs font-medium text-success">
                                                    The parts are here
                                                </p>
                                            )}
                                            {repair.technician && (
                                                <p className="mt-1 text-xs text-muted-foreground">
                                                    {repair.technician.name}
                                                </p>
                                            )}
                                        </TableCell>
                                        <TableCell className={late(repair) ? 'text-destructive' : undefined}>
                                            {repair.due_at && formatDate(repair.due_at)}
                                            {late(repair) && ', late'}
                                        </TableCell>
                                        <TableCell className="text-right tabular-nums">
                                            {repair.status !== 'canceled' &&
                                                money(totalOf(repair) - paidOf(repair), repair.currency)}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={repairs} />
        </>
    );
}
