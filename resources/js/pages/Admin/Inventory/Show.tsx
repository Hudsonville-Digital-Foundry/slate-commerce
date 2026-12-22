import { PageHeader, Pager } from '@/components/admin';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { formatDate } from '@/lib/money';
import type { Location, Paginated, Variant } from '@/types';

interface Movement {
    id: number;
    on_hand_delta: number;
    committed_delta: number;
    reason: string;
    source: string;
    created_at: string;
    location: Location;
}

const signed = (n: number) => (n > 0 ? `+${n}` : n === 0 ? '' : String(n));

export default function Show({ variant, movements }: { variant: Variant; movements: Paginated<Movement> }) {
    const name = [variant.product?.title, variant.title !== 'Default' && variant.title].filter(Boolean).join(', ');

    return (
        <>
            <PageHeader title={name} back={{ href: '/admin/inventory', label: 'Inventory' }} />
            <dl className="flex flex-wrap gap-4">
                {variant.levels?.map((level) => (
                    <div key={level.id} className="rounded-xl border bg-card p-4 shadow-sm">
                        <dt className="text-sm text-muted-foreground">{level.location?.name}</dt>
                        <dd className="text-lg font-semibold tabular-nums">
                            {level.on_hand - level.committed} for sale
                            <span className="ml-2 text-sm font-normal text-muted-foreground">
                                {level.on_hand} on hand, {level.committed} promised
                            </span>
                        </dd>
                    </div>
                ))}
            </dl>
            <Card>
                <CardContent>
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>When</TableHead>
                                <TableHead>What happened</TableHead>
                                <TableHead>Location</TableHead>
                                <TableHead>Source</TableHead>
                                <TableHead className="text-right">On hand</TableHead>
                                <TableHead className="text-right">Promised</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {movements.data.map((movement) => (
                                <TableRow key={movement.id}>
                                    <TableCell>{formatDate(movement.created_at)}</TableCell>
                                    <TableCell>{movement.reason}</TableCell>
                                    <TableCell>{movement.location.name}</TableCell>
                                    <TableCell>{movement.source}</TableCell>
                                    <TableCell className="text-right tabular-nums">
                                        {signed(movement.on_hand_delta)}
                                    </TableCell>
                                    <TableCell className="text-right tabular-nums">
                                        {signed(movement.committed_delta)}
                                    </TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                </CardContent>
            </Card>
            <Pager page={movements} />
        </>
    );
}
