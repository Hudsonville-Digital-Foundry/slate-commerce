import { Link, router } from '@inertiajs/react';
import { useState } from 'react';

import { EditDialog, Empty, Pager, Search } from '@/components/admin';
import { Select, SelectField } from '@/components/field';
import { StandingBadge, SyncHeader } from '@/components/sync';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Checkbox } from '@/components/ui/checkbox';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useCan } from '@/lib/access';
import { useMoney } from '@/lib/money';
import { type Choice, type ConnectionRow, count, type Kinds, show, type Standing } from '@/lib/sync';
import type { Paginated } from '@/types';

interface Sold {
    id: number;
    title: string;
    type: string;
    vendor: string;
    price: number;
    stock: number | null;
    standings: Record<string, Standing>;
}

interface Filters {
    search: string;
    type: string;
    vendor: string;
    tag: string;
    in_stock: boolean;
    connection: number;
    show: string;
}

interface Props {
    products: Paginated<Sold>;
    connections: ConnectionRow[];
    filters: Filters;
    kinds: Kinds;
}

const named = (all: string, names: string[]): [string, string][] => [
    ['', all],
    ...names.map((n): [string, string] => [n, n]),
];

export default function Selling({ products, connections, filters, kinds }: Props) {
    const chooses = useCan()('sync.follow');

    return (
        <>
            <SyncHeader title="Where it's sold" />
            <p className="max-w-3xl text-sm text-muted-foreground">
                {chooses
                    ? "Find the products you want, tick them, and say where to sell them. That can be a whole vendor at once. What you choose here wins over the rules on a system's own page."
                    : 'See which of your systems has each product.'}
            </p>
            {connections.length === 0 ? (
                <Empty title="No other systems yet">
                    Connect Shopify, WooCommerce, or your register under Sync first. Then you can choose what each of
                    them sells.
                </Empty>
            ) : (
                <>
                    <Search path="/admin/sync/selling" placeholder="Title, SKU, or barcode" filters={filters}>
                        <Select
                            name="show"
                            aria-label="Show"
                            defaultValue={filters.show}
                            options={[
                                ['', 'All products'],
                                ['absent', 'Not there yet'],
                                ['fits', 'Not there, but fits its rules'],
                                ['there', 'There already'],
                                ['wanted', 'Chosen by us'],
                                ['unwanted', 'Kept out by us'],
                            ]}
                        />
                        <Select
                            name="connection"
                            aria-label="In which system"
                            defaultValue={String(filters.connection || connections[0]?.id)}
                            options={connections.map((c) => [String(c.id), `in ${c.name}`])}
                        />
                        <Select
                            name="in_stock"
                            aria-label="Stock"
                            defaultValue={filters.in_stock ? 'true' : ''}
                            options={[
                                ['', 'Any stock'],
                                ['true', 'In stock'],
                            ]}
                        />
                        {kinds.types.length > 0 && (
                            <Select
                                name="type"
                                aria-label="Type"
                                defaultValue={filters.type}
                                options={named('Any type', kinds.types)}
                            />
                        )}
                        {kinds.vendors.length > 0 && (
                            <Select
                                name="vendor"
                                aria-label="Vendor"
                                defaultValue={filters.vendor}
                                options={named('Any vendor', kinds.vendors)}
                            />
                        )}
                        {kinds.tags.length > 0 && (
                            <Select
                                name="tag"
                                aria-label="Tag"
                                defaultValue={filters.tag}
                                options={named('Any tag', kinds.tags)}
                            />
                        )}
                    </Search>
                    {products.data.length === 0 ? (
                        <Empty>No products match.</Empty>
                    ) : (
                        // Another page or search starts over with its own ticks.
                        <Picker
                            key={products.data.map((p) => p.id).join()}
                            products={products}
                            connections={connections}
                            filters={filters}
                        />
                    )}
                    <Pager page={products} />
                </>
            )}
        </>
    );
}

function Picker({ products, connections, filters }: Omit<Props, 'kinds'>) {
    const rows = products.data;
    const { currency } = useMoney();
    const chooses = useCan()('sync.follow');
    const [ticked, setTicked] = useState<Set<number>>(new Set());
    const [everything, setEverything] = useState(false);
    const [choices, setChoices] = useState<Record<number, Choice | ''>>({});
    const [busy, setBusy] = useState(false);
    const all = ticked.size === rows.length;
    const chosen = everything ? products.total : ticked.size;
    const made = connections.filter((c) => choices[c.id]);

    const tick = (ids: number[], on: boolean) => {
        const next = new Set(ticked);
        for (const id of ids) {
            if (on) {
                next.add(id);
            } else {
                next.delete(id);
            }
        }
        setTicked(next);
        setEverything(false);
    };

    const save = () =>
        router.post(
            '/admin/sync/selling',
            {
                product_ids: everything ? [] : [...ticked],
                everything,
                selection: { ...filters },
                choices: made.map((c) => ({ connection_id: c.id, choice: choices[c.id] as Choice })),
            },
            {
                preserveScroll: true,
                onStart: () => setBusy(true),
                onFinish: () => setBusy(false),
                onSuccess: () => {
                    setTicked(new Set());
                    setEverything(false);
                    setChoices({});
                },
            },
        );

    const ready = !busy && chosen > 0 && made.length > 0;
    const label = chosen === 0 ? 'Save' : `Save for ${count(chosen, 'product')}`;

    return (
        <>
            {chooses && (
                <Card>
                    <CardContent className="flex flex-wrap items-end gap-3">
                        {connections.map((c) => (
                            <SelectField
                                key={c.id}
                                className="w-full sm:w-56"
                                label={c.name}
                                value={choices[c.id] ?? ''}
                                options={[
                                    ['', 'Leave it as it is'],
                                    ['on', 'Sell it there'],
                                    [
                                        'off',
                                        c.traits.writes?.includes('status')
                                            ? "Don't sell it there"
                                            : "Don't add it there",
                                    ],
                                    ['rules', 'Forget our choice'],
                                ]}
                                onChange={(value) => setChoices({ ...choices, [c.id]: value as Choice | '' })}
                            />
                        ))}
                        {everything ? (
                            <EditDialog
                                title={`Change ${count(chosen, 'product')}?`}
                                trigger={<Button disabled={!ready}>{label}</Button>}
                            >
                                {(close) => (
                                    <>
                                        <p className="text-sm">
                                            This is about every product that your search finds, not only the ones on
                                            this page.
                                        </p>
                                        <ul className="list-disc space-y-1 pl-5 text-sm">
                                            {made.map((c) => (
                                                <li key={c.id}>{promise(c, choices[c.id] as Choice)}</li>
                                            ))}
                                        </ul>
                                        <div className="flex gap-2">
                                            <Button
                                                onClick={() => {
                                                    close();
                                                    save();
                                                }}
                                            >
                                                {label}
                                            </Button>
                                            <Button variant="outline" onClick={close}>
                                                Cancel
                                            </Button>
                                        </div>
                                    </>
                                )}
                            </EditDialog>
                        ) : (
                            <Button disabled={!ready} onClick={save}>
                                {label}
                            </Button>
                        )}
                    </CardContent>
                </Card>
            )}
            {all && products.total > rows.length && (
                <p role="status" className="text-sm">
                    {everything
                        ? `All ${count(products.total, 'product')} that match are chosen. `
                        : `The ${count(rows.length, 'product')} on this page are chosen. `}
                    <Button variant="link" className="h-auto p-0" onClick={() => setEverything(!everything)}>
                        {everything ? 'Only this page' : `Choose all ${products.total.toLocaleString()} that match`}
                    </Button>
                </p>
            )}
            <Card>
                <CardContent>
                    <Table>
                        <TableHeader>
                            <TableRow>
                                {chooses && (
                                    <TableHead className="w-8">
                                        <Checkbox
                                            aria-label="Tick every product on this page"
                                            checked={all || (ticked.size > 0 && 'indeterminate')}
                                            onCheckedChange={() =>
                                                tick(
                                                    rows.map((p) => p.id),
                                                    !all,
                                                )
                                            }
                                        />
                                    </TableHead>
                                )}
                                <TableHead>Product</TableHead>
                                <TableHead className="text-right">Price</TableHead>
                                <TableHead className="text-right">Stock</TableHead>
                                {connections.map((c) => (
                                    <TableHead key={c.id}>{c.name}</TableHead>
                                ))}
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {rows.map((product) => (
                                <TableRow key={product.id}>
                                    {chooses && (
                                        <TableCell className="align-top">
                                            <Checkbox
                                                aria-label={product.title}
                                                checked={ticked.has(product.id)}
                                                onCheckedChange={(on) => tick([product.id], on === true)}
                                            />
                                        </TableCell>
                                    )}
                                    <TableCell className="whitespace-normal">
                                        <Link
                                            href={`/admin/sync/products/${product.id}`}
                                            className="font-medium underline-offset-4 hover:underline"
                                        >
                                            {product.title}
                                        </Link>
                                        <p className="text-xs text-muted-foreground">
                                            {[product.type, product.vendor].filter(Boolean).join(', ')}
                                        </p>
                                    </TableCell>
                                    <TableCell className="text-right tabular-nums">
                                        {show('price', String(product.price), currency)}
                                    </TableCell>
                                    <TableCell className="text-right tabular-nums">
                                        {product.stock ?? 'Not counted'}
                                    </TableCell>
                                    {connections.map((c) => (
                                        <TableCell key={c.id}>
                                            <StandingBadge standing={product.standings[c.id] ?? 'absent'} />
                                        </TableCell>
                                    ))}
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                </CardContent>
            </Card>
        </>
    );
}

function promise({ name, traits }: ConnectionRow, choice: Choice) {
    switch (choice) {
        case 'on':
            return `${name} gets the ones it doesn't have, and puts up what was taken offline.`;
        case 'off':
            return traits.writes?.includes('status')
                ? `${name} takes them offline. They stay there as drafts.`
                : `${name} doesn't get them. What it has already stays.`;
        default:
            return `${name} goes back to its own rules for these.`;
    }
}
