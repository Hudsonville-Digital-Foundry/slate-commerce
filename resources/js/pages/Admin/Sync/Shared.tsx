import { Link, router } from '@inertiajs/react';
import { useState } from 'react';

import { Empty, PageHeader, Pager } from '@/components/admin';
import { Select } from '@/components/field';
import { SideCell } from '@/components/sync';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useMoney } from '@/lib/money';
import { count, show, type SharedCode, type Side } from '@/lib/sync';
import type { Paginated } from '@/types';

const none = 'none';

export default function Shared({ codes }: { codes: Paginated<SharedCode> }) {
    // What is left after saving starts over with its own choices.
    const key = codes.data.flatMap((c) => c.items.map((i) => `${i.variant_id}:${i.candidates.length}`)).join();

    return <Codes key={key} codes={codes} />;
}

function Codes({ codes }: { codes: Paginated<SharedCode> }) {
    const { currency } = useMoney();
    const items = codes.data.flatMap((code) => code.items);
    const [chosen, setChosen] = useState<Record<number, string>>(() =>
        Object.fromEntries(items.filter((i) => i.likely).map((i) => [i.variant_id, String(i.likely)])),
    );
    const [busy, setBusy] = useState(false);
    const made = items.filter((item) => chosen[item.variant_id]);

    const describe = (side: Side) =>
        [
            side.title || 'Untitled',
            side.fields.price && show('price', side.fields.price, currency),
            side.stock !== null && `${side.stock} in stock`,
        ]
            .filter(Boolean)
            .join(', ');

    const save = () =>
        router.post(
            '/admin/sync/matches/shared',
            {
                same: made
                    .filter((item) => chosen[item.variant_id] !== none)
                    .map((item) => ({ variant_id: Number(chosen[item.variant_id]), other_id: item.variant_id })),
                different: made
                    .filter((item) => chosen[item.variant_id] === none)
                    .flatMap((item) =>
                        item.candidates.map((c) => ({ variant_id: c.variant_id, other_id: item.variant_id })),
                    ),
            },
            { onStart: () => setBusy(true), onFinish: () => setBusy(false) },
        );

    return (
        <>
            <PageHeader title="Products that share a code" />
            <p className="max-w-3xl text-sm text-muted-foreground">
                It&apos;s fine when several products have the same barcode, like a new and a used copy of one game.
                Slate tells them apart by title, then by price. For these it couldn&apos;t. Where one title is clearly
                the closest, it&apos;s chosen for you, so check it before you save. What you have in stock comes first,
                and the rest can wait.
            </p>
            {codes.data.length === 0 ? (
                <Empty>
                    Nothing to look at.{' '}
                    <Link href="/admin/sync/matches" className="underline underline-offset-4">
                        See products with the same title
                    </Link>
                </Empty>
            ) : (
                <>
                    <div className="flex flex-wrap items-center gap-3">
                        <Button disabled={busy || made.length === 0} onClick={save}>
                            Save {count(made.length, 'choice')}
                        </Button>
                        <p className="text-sm text-muted-foreground">
                            {count(codes.total, 'code')} to look at. Whatever you leave open stays on this list.
                        </p>
                    </div>
                    <Card>
                        <CardContent>
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead className="w-1/2">This product</TableHead>
                                        <TableHead>Is the same as</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {items.map((item) => (
                                        <TableRow key={item.variant_id}>
                                            <SideCell side={item} />
                                            <TableCell className="align-top">
                                                <Select
                                                    aria-label={`${item.title} is the same as`}
                                                    className="max-w-sm"
                                                    value={chosen[item.variant_id] ?? ''}
                                                    options={[
                                                        ['', 'Decide later'],
                                                        ...item.candidates.map((c): [string, string] => [
                                                            String(c.variant_id),
                                                            describe(c),
                                                        ]),
                                                        [none, 'None of these'],
                                                    ]}
                                                    onChange={(e) =>
                                                        setChosen({ ...chosen, [item.variant_id]: e.target.value })
                                                    }
                                                />
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        </CardContent>
                    </Card>
                </>
            )}
            <Pager page={codes} />
        </>
    );
}
