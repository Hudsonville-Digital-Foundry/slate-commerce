import { Link } from '@inertiajs/react';
import { Tags } from 'lucide-react';

import { EditDialog, Empty, PageHeader, Pager } from '@/components/admin';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { PriceListForm } from '@/components/wholesale';
import { useMoney } from '@/lib/money';
import { describeList, type PriceList } from '@/lib/wholesale';
import type { Paginated } from '@/types';

interface Props {
    price_lists: Paginated<PriceList>;
    /** How many accounts have each list. */
    accounts: Record<number, number>;
}

export default function PriceLists({ price_lists: lists, accounts }: Props) {
    const { money } = useMoney();

    return (
        <>
            <PageHeader
                title="Price lists"
                description="What business accounts pay instead of the usual prices."
                back={{ href: '/admin/wholesale', label: 'Wholesale' }}
            >
                <EditDialog title="Add price list" trigger={<Button>Add price list</Button>}>
                    {() => <PriceListForm bases={lists.data.filter((list) => list.based_on_id === null)} />}
                </EditDialog>
            </PageHeader>
            {lists.data.length === 0 ? (
                <Empty icon={Tags} title="No price lists yet">
                    Add one for most of your accounts. An account with a special deal can get its own list that changes
                    only what is different.
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Price list</TableHead>
                                    <TableHead>Prices</TableHead>
                                    <TableHead>Smallest order</TableHead>
                                    <TableHead>Accounts</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {lists.data.map((list) => (
                                    <TableRow key={list.id}>
                                        <TableCell className="font-medium">
                                            <Link
                                                href={`/admin/wholesale/price-lists/${list.id}`}
                                                className="underline-offset-4 hover:underline"
                                            >
                                                {list.name}
                                            </Link>
                                        </TableCell>
                                        <TableCell className="whitespace-normal">{describeList(list)}</TableCell>
                                        <TableCell>
                                            {list.minimum_order > 0 ? money(list.minimum_order) : 'None'}
                                        </TableCell>
                                        <TableCell>{accounts[list.id] ?? 0}</TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={lists} />
        </>
    );
}
