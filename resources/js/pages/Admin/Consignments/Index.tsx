import { Link } from '@inertiajs/react';
import { Handshake, SearchX } from 'lucide-react';

import { Empty, Notice, PageHeader, Pager, Search, Status } from '@/components/admin';
import { Select } from '@/components/field';
import { personOf } from '@/components/lookups';
import { StoreFilter } from '@/components/stores';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useCan } from '@/lib/access';
import { type Consignment, endDay, left, stateOf } from '@/lib/consignment';
import type { Paginated } from '@/types';

interface Props {
    consignments: Paginated<Consignment>;
    filters: { search: string; state: string; store_id: number };
    /** How many agreements are over while the store still has their items. */
    ended: number;
}

export default function Index({ consignments, filters, ended }: Props) {
    const can = useCan();
    const manages = can('consignment.manage');
    const filtered = Object.values(filters).some(Boolean);

    return (
        <>
            <PageHeader title="Consignment" description="What you sell for customers, who get a part of every sale.">
                {manages && (
                    <Button asChild variant="outline">
                        <Link href="/admin/consignors">Pay owners</Link>
                    </Button>
                )}
                {can('consignment.take') && (
                    <Button asChild>
                        <Link href="/admin/consignments/create">New agreement</Link>
                    </Button>
                )}
            </PageHeader>
            {ended > 0 && filters.state !== 'ended' && (
                <Notice>
                    {ended === 1 ? 'One agreement is' : `${ended} agreements are`} past the end date with items left.
                    Extend it, or give the items back. <Link href="/admin/consignments?state=ended">Show</Link>
                </Notice>
            )}
            <Search path="/admin/consignments" placeholder="Number, customer or item" filters={filters}>
                <StoreFilter value={filters.store_id} />
                <Select
                    name="state"
                    aria-label="State"
                    defaultValue={filters.state}
                    options={[
                        ['', 'All agreements'],
                        ['selling', 'With items left'],
                        ['ended', 'Past their end date'],
                        ['finished', 'Finished'],
                    ]}
                />
            </Search>
            {consignments.data.length === 0 ? (
                <Empty
                    icon={filtered ? SearchX : Handshake}
                    title={filtered ? 'No agreements match' : 'No agreements yet'}
                >
                    {filtered
                        ? 'Try another search, or clear the filters.'
                        : 'Write down what a customer wants you to sell. Slate keeps track of what you owe them.'}
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Agreement</TableHead>
                                    <TableHead>Owner</TableHead>
                                    <TableHead>Items</TableHead>
                                    <TableHead>State</TableHead>
                                    <TableHead>Until</TableHead>
                                    <TableHead className="text-right">Left</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {consignments.data.map((agreement) => (
                                    <TableRow key={agreement.id}>
                                        <TableCell>
                                            <Link
                                                href={`/admin/consignments/${agreement.id}`}
                                                className="font-medium underline-offset-4 hover:underline"
                                            >
                                                {agreement.number}
                                            </Link>
                                        </TableCell>
                                        <TableCell>
                                            {agreement.customer &&
                                                (personOf(agreement.customer).name || agreement.customer.email)}
                                        </TableCell>
                                        <TableCell className="max-w-72 truncate">
                                            {agreement.items.map((item) => item.title).join(', ')}
                                        </TableCell>
                                        <TableCell>
                                            <Status value={stateOf(agreement)} />
                                        </TableCell>
                                        <TableCell>{endDay(agreement.ends_at)}</TableCell>
                                        <TableCell className="text-right tabular-nums">
                                            {agreement.items.reduce((sum, item) => sum + left(item), 0)} of{' '}
                                            {agreement.items.reduce((sum, item) => sum + item.quantity, 0)}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={consignments} />
        </>
    );
}
