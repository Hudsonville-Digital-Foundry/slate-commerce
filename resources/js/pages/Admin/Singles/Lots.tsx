import { Link } from '@inertiajs/react';
import { Boxes } from 'lucide-react';

import { EditDialog, Empty, PageHeader, Pager } from '@/components/admin';
import { LotForm } from '@/components/lot-form';
import { useStoreName } from '@/components/stores';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { formatDate, useMoney } from '@/lib/money';
import type { Lot, LotTotals } from '@/lib/singles';
import type { Paginated } from '@/types';

interface Props {
    lots: Paginated<Lot>;
    /** By lot. */
    totals: Record<string, LotTotals>;
}

export default function Lots({ lots, totals }: Props) {
    const { money } = useMoney();
    const storeName = useStoreName();
    const create = (
        <EditDialog title="New lot" trigger={<Button>New lot</Button>}>
            {(close) => <LotForm close={close} />}
        </EditDialog>
    );

    return (
        <>
            <PageHeader
                title="Lots"
                description="Many singles that you buy or sell together."
                back={{ href: '/admin/singles', label: 'Singles' }}
            >
                {lots.data.length > 0 && create}
            </PageHeader>
            {lots.data.length === 0 ? (
                <Empty icon={Boxes} title="Put your first lot together" action={create}>
                    Pull cards from your stock, or enter a collection you bought. While a card is in a lot, nobody can
                    buy it in your shop.
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Lot</TableHead>
                                    <TableHead>Buyer</TableHead>
                                    <TableHead className="text-right">Cards</TableHead>
                                    <TableHead className="text-right">Value</TableHead>
                                    <TableHead className="text-right">Price</TableHead>
                                    <TableHead className="text-right">Margin</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {lots.data.map((lot) => {
                                    const total = totals[lot.id];

                                    return (
                                        <TableRow key={lot.id}>
                                            <TableCell>
                                                <Link
                                                    href={`/admin/singles/lots/${lot.id}`}
                                                    className="font-medium underline-offset-4 hover:underline"
                                                >
                                                    {lot.name}
                                                </Link>{' '}
                                                {lot.sold_at && (
                                                    <Badge variant="secondary">Sold {formatDate(lot.sold_at)}</Badge>
                                                )}
                                                {storeName(lot.store_id) && (
                                                    <p className="text-xs text-muted-foreground">
                                                        {storeName(lot.store_id)}
                                                    </p>
                                                )}
                                            </TableCell>
                                            <TableCell>{lot.buyer}</TableCell>
                                            <TableCell className="text-right tabular-nums">
                                                {(total?.cards ?? 0).toLocaleString()}
                                            </TableCell>
                                            {[total?.value, total?.price, total?.margin].map((amount, index) => (
                                                <TableCell key={index} className="text-right tabular-nums">
                                                    {money(amount ?? 0)}
                                                </TableCell>
                                            ))}
                                        </TableRow>
                                    );
                                })}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={lots} />
        </>
    );
}
