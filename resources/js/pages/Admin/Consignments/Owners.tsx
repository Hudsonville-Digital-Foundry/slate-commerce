import { Link } from '@inertiajs/react';
import { HandCoins } from 'lucide-react';

import { Empty, PageHeader } from '@/components/admin';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { customerLabel } from '@/lib/customers';
import { useMoney } from '@/lib/money';

interface Props {
    owners: { id: number; name: string; email: string; owed: number; payable: number }[];
}

export default function Owners({ owners }: Props) {
    const { money } = useMoney();

    return (
        <>
            <PageHeader
                title="Pay owners"
                description="What you owe customers for consigned items that were sold."
                back={{ href: '/admin/consignments', label: 'Consignment' }}
            />
            {owners.length === 0 ? (
                <Empty icon={HandCoins} title="You owe nobody anything">
                    Owners show up here once something of theirs is sold.
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Owner</TableHead>
                                    <TableHead className="text-right">To pay now</TableHead>
                                    <TableHead className="text-right">In all</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {owners.map((owner) => (
                                    <TableRow key={owner.id}>
                                        <TableCell>
                                            <Link
                                                href={`/admin/consignors/${owner.id}`}
                                                className="font-medium underline-offset-4 hover:underline"
                                            >
                                                {customerLabel(owner)}
                                            </Link>
                                        </TableCell>
                                        <TableCell className="text-right font-medium tabular-nums">
                                            {money(owner.payable)}
                                        </TableCell>
                                        <TableCell className="text-right tabular-nums">{money(owner.owed)}</TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
        </>
    );
}
