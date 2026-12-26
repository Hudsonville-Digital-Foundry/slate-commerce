import { Link } from '@inertiajs/react';
import { Repeat, SearchX } from 'lucide-react';

import { Empty, PageHeader, Pager, Search, Status } from '@/components/admin';
import { Select } from '@/components/field';
import { StoreFilter } from '@/components/stores';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { formatDay, useMoney } from '@/lib/money';
import { nameOf, type Subscription } from '@/lib/subscriptions';
import type { Paginated } from '@/types';

interface Props {
    rows: Subscription[];
    page: Paginated<unknown>;
    filters: { search: string; status: string; store_id: number };
}

export default function Index({ rows, page, filters }: Props) {
    const { money } = useMoney();
    const filtered = Object.values(filters).some(Boolean);

    return (
        <>
            <PageHeader title="Subscriptions" description="Orders that customers get again and again.">
                <Button asChild variant="outline">
                    <Link href="/admin/subscription-plans">Plans</Link>
                </Button>
            </PageHeader>
            <Search path="/admin/subscriptions" placeholder="Name or email" filters={filters}>
                <StoreFilter value={filters.store_id} />
                <Select
                    name="status"
                    aria-label="Status"
                    defaultValue={filters.status}
                    options={[
                        ['', 'Any status'],
                        ['troubled', 'Has a problem'],
                        ['active', 'Active'],
                        ['paused', 'Paused'],
                        ['canceled', 'Canceled'],
                    ]}
                />
            </Search>
            {rows.length === 0 ? (
                <Empty
                    icon={filtered ? SearchX : Repeat}
                    title={filtered ? 'No subscriptions match' : 'No subscriptions yet'}
                    action={
                        !filtered && (
                            <Button asChild>
                                <Link href="/admin/subscription-plans">Set up your plans</Link>
                            </Button>
                        )
                    }
                >
                    {filtered
                        ? 'Try another search, or clear the filters.'
                        : 'Make a plan, such as every month, and choose it on the products that you sell that way.'}
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Customer</TableHead>
                                    <TableHead>What they get</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead>Next order</TableHead>
                                    <TableHead className="text-right">Each time</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {rows.map((s) => (
                                    <TableRow key={s.id}>
                                        <TableCell>
                                            <Link
                                                href={`/admin/subscriptions/${s.id}`}
                                                className="font-medium underline-offset-4 hover:underline"
                                            >
                                                {nameOf(s)}
                                            </Link>
                                        </TableCell>
                                        <TableCell className="whitespace-normal">
                                            {s.lines.map((l) => `${l.title} × ${l.quantity}`).join(', ')}
                                            <p className="text-xs text-muted-foreground">{s.every}</p>
                                        </TableCell>
                                        <TableCell>
                                            <Status value={s.status} />
                                            {s.trouble && s.status !== 'canceled' && (
                                                <p className="mt-1 text-xs font-medium text-destructive">
                                                    Has a problem
                                                </p>
                                            )}
                                        </TableCell>
                                        <TableCell>{s.status === 'active' && formatDay(s.next_at)}</TableCell>
                                        <TableCell className="text-right tabular-nums">
                                            {money(s.subtotal, s.currency)}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={page} />
        </>
    );
}
