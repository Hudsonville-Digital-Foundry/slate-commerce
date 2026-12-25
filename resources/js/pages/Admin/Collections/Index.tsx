import { Link } from '@inertiajs/react';
import { Layers } from 'lucide-react';

import { Confirm, Empty, PageHeader } from '@/components/admin';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { type Collection, describe } from '@/lib/collections';
import { useMoney } from '@/lib/money';
import { usePreferredWeightUnit } from '@/lib/units';

interface Row extends Collection {
    product_count: number;
    thumbnail_url: string;
}

export default function Collections({ collections }: { collections: Row[] }) {
    const { money } = useMoney();
    const [unit] = usePreferredWeightUnit();
    const add = (
        <Button asChild>
            <Link href="/admin/collections/create">Add collection</Link>
        </Button>
    );

    return (
        <>
            <PageHeader ofStore title="Collections">
                {collections.length > 0 && add}
            </PageHeader>
            {collections.length === 0 ? (
                <Empty icon={Layers} title="No collections yet" action={add}>
                    Collections group products, such as Puzzles or Under $20. Give one a rule and it fills itself, or
                    pick the products yourself.
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Collection</TableHead>
                                    <TableHead>What&apos;s in it</TableHead>
                                    <TableHead className="text-right">Products</TableHead>
                                    <TableHead>
                                        <span className="sr-only">Actions</span>
                                    </TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {collections.map((collection) => (
                                    <TableRow key={collection.id}>
                                        <TableCell>
                                            <Link
                                                href={`/admin/collections/${collection.id}`}
                                                className="flex items-center gap-3 font-medium underline-offset-4 hover:underline"
                                            >
                                                {collection.thumbnail_url ? (
                                                    <img
                                                        src={collection.thumbnail_url}
                                                        alt=""
                                                        className="size-10 shrink-0 rounded object-cover"
                                                    />
                                                ) : (
                                                    <span className="grid size-10 shrink-0 place-items-center rounded bg-muted">
                                                        <Layers aria-hidden className="size-4 text-muted-foreground" />
                                                    </span>
                                                )}
                                                {collection.title}
                                            </Link>
                                        </TableCell>
                                        <TableCell className="max-w-md whitespace-normal text-muted-foreground">
                                            {collection.rules.length === 0
                                                ? 'Picked by hand'
                                                : collection.rules
                                                      .map((rule) => describe(rule, money, unit))
                                                      .join(collection.any_rule ? ', or ' : ', and ')}
                                        </TableCell>
                                        <TableCell className="text-right tabular-nums">
                                            {collection.product_count.toLocaleString()}
                                        </TableCell>
                                        <TableCell className="text-right">
                                            <Confirm
                                                label="Delete"
                                                question={`Delete ${collection.title}? Its products stay.`}
                                                href={`/admin/collections/${collection.id}`}
                                            />
                                        </TableCell>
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
