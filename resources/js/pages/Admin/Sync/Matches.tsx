import { Link, router } from '@inertiajs/react';
import { useState } from 'react';

import { Empty, Notice, Pager } from '@/components/admin';
import { SideCell, SyncHeader } from '@/components/sync';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { count, type Suggestion } from '@/lib/sync';
import type { Paginated } from '@/types';

const keyOf = ({ one, other }: Suggestion) => `${one.variant_id}-${other.variant_id}`;

/** Without another price, only a person can tell a used game from a new one. */
const samePrice = ({ one, other }: Suggestion) => one.fields.price === other.fields.price;

interface Props {
    suggestions: Paginated<Suggestion>;
    /** How many products share a code with several others. */
    unclear: number;
}

export default function Matches({ suggestions, unclear }: Props) {
    // Another page, or what is left of this one, starts over with its own ticks.
    return <Pairs key={suggestions.data.map(keyOf).join()} suggestions={suggestions} unclear={unclear} />;
}

function Pairs({ suggestions, unclear }: Props) {
    const pairs = suggestions.data;
    const [ticked, setTicked] = useState(() => new Set(pairs.filter(samePrice).map(keyOf)));
    const [busy, setBusy] = useState(false);
    const all = ticked.size === pairs.length;

    const tick = (key: string, on: boolean) => {
        const next = new Set(ticked);

        if (on) {
            next.add(key);
        } else {
            next.delete(key);
        }

        setTicked(next);
    };

    const send = (path: string) =>
        router.post(
            path,
            {
                pairs: pairs
                    .filter((pair) => ticked.has(keyOf(pair)))
                    .map(({ one, other }) => ({ variant_id: one.variant_id, other_id: other.variant_id })),
            },
            { onStart: () => setBusy(true), onFinish: () => setBusy(false) },
        );

    return (
        <>
            <SyncHeader title="Products that look the same" />
            {unclear > 0 && (
                <Notice>
                    {count(unclear, 'product')} couldn&apos;t be matched, because several others have the same SKU or
                    barcode.{' '}
                    <Link href="/admin/sync/matches/shared" className="underline underline-offset-4">
                        Choose which is which
                    </Link>
                </Notice>
            )}
            <p className="max-w-3xl text-sm text-muted-foreground">
                Slate matches products by SKU, then by barcode. These have neither in common, but their titles are the
                same. Tick the ones that really are the same product. Pairs with the same price are ticked for you.
            </p>
            {pairs.length === 0 ? (
                <Empty>
                    Nothing to look at. Products with the same title in two systems show up here, unless their barcodes
                    differ or a third product has that title too.
                </Empty>
            ) : (
                <>
                    <div className="flex flex-wrap items-center gap-2">
                        <Button
                            disabled={busy || ticked.size === 0}
                            onClick={() => send('/admin/sync/matches/suggested')}
                        >
                            Match {count(ticked.size, 'pair')}
                        </Button>
                        <Button
                            variant="outline"
                            disabled={busy || ticked.size === 0}
                            onClick={() => send('/admin/sync/matches/distinct')}
                        >
                            They&apos;re different products
                        </Button>
                        <p className="text-sm text-muted-foreground">{count(suggestions.total, 'pair')} to look at.</p>
                    </div>
                    <Card>
                        <CardContent>
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead className="w-8">
                                            <Checkbox
                                                aria-label="Tick every pair"
                                                checked={all || (ticked.size > 0 && 'indeterminate')}
                                                onCheckedChange={() => setTicked(new Set(all ? [] : pairs.map(keyOf)))}
                                            />
                                        </TableHead>
                                        <TableHead>One product</TableHead>
                                        <TableHead>The other</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {pairs.map((pair) => (
                                        <TableRow key={keyOf(pair)}>
                                            <TableCell className="align-top">
                                                <Checkbox
                                                    aria-label={`${pair.one.title} is the same product`}
                                                    checked={ticked.has(keyOf(pair))}
                                                    onCheckedChange={(on) => tick(keyOf(pair), on === true)}
                                                />
                                            </TableCell>
                                            <SideCell side={pair.one} />
                                            <SideCell side={pair.other} />
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        </CardContent>
                    </Card>
                </>
            )}
            <Pager page={suggestions} />
        </>
    );
}
