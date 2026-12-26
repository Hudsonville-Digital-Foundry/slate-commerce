import { router, usePage, usePoll } from '@inertiajs/react';
import { type FormEvent, type ReactNode, useState } from 'react';

import { EditDialog } from '@/components/admin';
import { ChangeTable, StandingBadge, SyncHeader } from '@/components/sync';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useCan } from '@/lib/access';
import { useMoney } from '@/lib/money';
import {
    type Choice,
    fieldLabels,
    type Place,
    productFields,
    type Rule,
    show,
    type Standing,
    type SyncChange,
    type SyncConnection,
    type SyncProduct,
    type SyncRecord,
    type SyncVariant,
    variantFields,
} from '@/lib/sync';

interface Candidate {
    id: number;
    title: string;
    sku: string;
    barcode: string;
    connections: string;
}

interface Props {
    product: SyncProduct;
    connections: SyncConnection[];
    stocks: { variant_id: number; place_id: number; quantity: number }[];
    levels: { record_id: number; location_id: number; quantity: number | null; waiting: boolean; error: string }[];
    locations: { id: number; connection_id: number; place_id: number }[];
    places: Place[];
    changes: SyncChange[];
    rules: Rule[];
    candidates: Candidate[];
    selling: Sale[];
}

interface Sale {
    connection_id: number;
    standing: Standing;
    choice: Choice;
    /** Whether Slate can take products offline there. */
    goes_offline: boolean;
}

export default function Product(props: Props) {
    const { product, connections, changes, places } = props;
    const variants = product.variants ?? [];
    const records = product.records ?? [];
    const name = (variant: SyncVariant) => variant.option_values.join(' / ') || variant.fields.sku || 'Variant';
    const failed = records.some((r) => r.error) || props.levels.some((l) => l.error);
    const path = `/admin/sync/products/${product.id}`;

    usePoll(5000, { only: ['product', 'selling', 'stocks', 'levels', 'changes'] });

    return (
        <>
            <SyncHeader title={product.fields.title || 'Untitled'}>
                {failed && (
                    <Button onClick={() => router.post(`${path}/retries`, {}, { preserveScroll: true })}>
                        Try again now
                    </Button>
                )}
                <Button
                    variant="outline"
                    onClick={() => router.put(path, { paused: !product.paused }, { preserveScroll: true })}
                >
                    {product.paused ? 'Sync this product again' : 'Leave this product alone'}
                </Button>
                <Separate product={product} records={records} connections={connections} />
            </SyncHeader>
            <Problems records={records} levels={props.levels} connections={connections} />
            {props.selling.length > 0 && <Selling {...props} />}
            <Fields
                {...props}
                title="Product"
                fields={productFields}
                values={product.fields}
                records={records.filter((r) => r.variant_id === null)}
            />
            {variants.map((variant) => (
                <Fields
                    key={variant.id}
                    {...props}
                    title={name(variant)}
                    fields={variantFields}
                    values={variant.fields}
                    records={records.filter((r) => r.variant_id === variant.id)}
                    variant={variant}
                    action={<Match variant={variant} product={product} candidates={props.candidates} />}
                />
            ))}
            {changes.length > 0 && (
                <Card>
                    <CardHeader>
                        <CardTitle>
                            <h2>History</h2>
                        </CardTitle>
                    </CardHeader>
                    <CardContent>
                        <ChangeTable
                            changes={changes}
                            connections={connections}
                            places={places}
                            subject={(change) => {
                                const variant = variants.find((v) => v.id === change.variant_id);

                                return variant ? name(variant) : 'Product';
                            }}
                        />
                    </CardContent>
                </Card>
            )}
        </>
    );
}

const hints: Partial<Record<Standing, string>> = {
    alike: 'Another product there has the same title. If it is this one, match them. If not, add this one anyway.',
    no_sku: 'Every version needs a SKU that no other product has before Slate can add it.',
    waiting: "Slate adds it as soon as it's sending there.",
    deleted: "Someone deleted it there, so Slate doesn't add it again.",
};

/** Says where the product is for sale, and lets staff change that. */
function Selling({ product, connections, selling }: Props) {
    const [busy, setBusy] = useState(false);
    const chooses = useCan()('sync.follow');
    const choose = (sale: Sale, choice: Choice, anyway = false) =>
        router.post(
            '/admin/sync/selling',
            { product_ids: [product.id], choices: [{ connection_id: sale.connection_id, choice }], anyway },
            { preserveScroll: true, onStart: () => setBusy(true), onFinish: () => setBusy(false) },
        );

    const actions = (sale: Sale): [string, Choice, boolean?][] => {
        const back: [string, Choice][] = sale.choice === 'rules' ? [] : [['Leave it to the rules', 'rules']];

        switch (sale.standing) {
            case 'there':
                return sale.goes_offline ? [['Take it offline', 'off'], ...back] : back;
            case 'offline':
                return [['Put it back up for sale', 'on'], ...back];
            case 'waiting':
                return [["Don't add it", 'off'], ...back];
            case 'alike':
                return [
                    ['Add it anyway', 'on', true],
                    ['Keep it out', 'off'],
                ];
            case 'unwanted':
                return [['Sell it there', 'on'], ...back];
            case 'deleted':
                return [];
            default:
                return [
                    ...(sale.choice === 'on' ? [] : ([['Sell it there', 'on']] satisfies [string, Choice][])),
                    ['Keep it out', 'off'],
                    ...back,
                ];
        }
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Where it&apos;s sold</h2>
                </CardTitle>
            </CardHeader>
            <CardContent>
                <ul className="divide-y">
                    {selling.map((sale) => (
                        <li
                            key={sale.connection_id}
                            className="flex flex-wrap items-center justify-between gap-3 py-3 first:pt-0 last:pb-0"
                        >
                            <div className="grid gap-1">
                                <span className="flex items-center gap-2 text-sm font-medium">
                                    {connections.find((c) => c.id === sale.connection_id)?.name}
                                    <StandingBadge standing={sale.standing} />
                                </span>
                                {hints[sale.standing] && (
                                    <p className="max-w-prose text-xs text-muted-foreground">{hints[sale.standing]}</p>
                                )}
                            </div>
                            <span className="flex flex-wrap gap-2">
                                {(chooses ? actions(sale) : []).map(([label, choice, anyway]) => (
                                    <Button
                                        key={label}
                                        variant="outline"
                                        size="sm"
                                        disabled={busy}
                                        onClick={() => choose(sale, choice, anyway)}
                                    >
                                        {label}
                                    </Button>
                                ))}
                            </span>
                        </li>
                    ))}
                </ul>
            </CardContent>
        </Card>
    );
}

function Problems({
    records,
    levels,
    connections,
}: {
    records: SyncRecord[];
    levels: Props['levels'];
    connections: SyncConnection[];
}) {
    const messages = new Set<string>();

    for (const record of records) {
        const system = connections.find((c) => c.id === record.connection_id)?.name;

        for (const text of [
            record.error,
            record.missing ? '' : record.note,
            ...levels.filter((l) => l.record_id === record.id).map((l) => l.error),
        ]) {
            if (text) {
                messages.add(`${system}: ${text}`);
            }
        }
    }

    if (messages.size === 0) {
        return null;
    }

    return (
        <ul role="alert" className="space-y-1 rounded-md border border-destructive bg-card px-4 py-3 text-sm">
            {[...messages].map((message) => (
                <li key={message}>{message}</li>
            ))}
        </ul>
    );
}

interface FieldsProps extends Props {
    title: string;
    fields: string[];
    values: Record<string, string>;
    records: SyncRecord[];
    variant?: SyncVariant;
    action?: ReactNode;
}

/** Compares what every connection has with what they should have. */
function Fields({
    title,
    fields,
    values,
    records,
    variant,
    action,
    connections,
    rules,
    stocks,
    levels,
    locations,
    places,
}: FieldsProps) {
    const { currency } = useMoney();
    const recordsOf = (connection: SyncConnection) =>
        records.filter((r) => r.connection_id === connection.id && r.external_id !== null && !r.missing);
    const rule = (field: string) => rules.find((r) => r.field === field && r.mode !== 'off');
    const source = (field: string) => connections.find((c) => c.id === rule(field)?.connection_id)?.name;

    const describeRule = (field: string) =>
        rule(field)
            ? `${rule(field)?.mode === 'one_way' ? 'From' : 'Both ways, led by'} ${source(field)}`
            : 'Not synced';

    const counted = places.filter((place) =>
        stocks.some((s) => s.variant_id === variant?.id && s.place_id === place.id),
    );

    return (
        <Card>
            <CardHeader>
                <CardTitle className="flex items-center justify-between gap-3">
                    <h2>{title}</h2>
                    {action}
                </CardTitle>
            </CardHeader>
            <CardContent>
                <Table>
                    <TableHeader>
                        <TableRow>
                            <TableHead>Field</TableHead>
                            <TableHead>Should be</TableHead>
                            {connections.map((c) => (
                                <TableHead key={c.id}>{c.name}</TableHead>
                            ))}
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {fields.map((field) => (
                            <TableRow key={field}>
                                <TableCell>
                                    <span className="font-medium">{fieldLabels[field]}</span>
                                    <p className="text-xs text-muted-foreground">{describeRule(field)}</p>
                                </TableCell>
                                <TableCell className="max-w-56 truncate">
                                    {rule(field) && show(field, values[field], currency)}
                                </TableCell>
                                {connections.map((connection) => {
                                    const [record, ...others] = recordsOf(connection);

                                    return (
                                        <TableCell key={connection.id} className="max-w-56 truncate">
                                            {record && !(field in record.seen) ? (
                                                <span className="text-muted-foreground">Not kept there</span>
                                            ) : record ? (
                                                <Value waiting={record.waiting.includes(field)}>
                                                    {others.length > 0
                                                        ? 'Several'
                                                        : show(field, record.seen[field], currency)}
                                                </Value>
                                            ) : (
                                                <span className="text-muted-foreground">Doesn&apos;t have it</span>
                                            )}
                                        </TableCell>
                                    );
                                })}
                            </TableRow>
                        ))}
                        {counted.map((place) => (
                            <TableRow key={place.id}>
                                <TableCell>
                                    <span className="font-medium">Stock at {place.name}</span>
                                    <p className="text-xs text-muted-foreground">{describeRule('stock')}</p>
                                </TableCell>
                                <TableCell className="tabular-nums">
                                    {
                                        stocks.find((s) => s.variant_id === variant?.id && s.place_id === place.id)
                                            ?.quantity
                                    }
                                </TableCell>
                                {connections.map((connection) => {
                                    const [record] = recordsOf(connection);
                                    const location = locations.find(
                                        (l) => l.connection_id === connection.id && l.place_id === place.id,
                                    );
                                    const level = levels.find(
                                        (l) => l.record_id === record?.id && l.location_id === location?.id,
                                    );

                                    return (
                                        <TableCell key={connection.id} className="tabular-nums">
                                            {level ? (
                                                <Value waiting={level.waiting}>{level.quantity ?? 'None yet'}</Value>
                                            ) : (
                                                <span className="text-muted-foreground">Not counted</span>
                                            )}
                                        </TableCell>
                                    );
                                })}
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
            </CardContent>
        </Card>
    );
}

function Value({ waiting, children }: { waiting: boolean; children: ReactNode }) {
    return (
        <>
            {children} {waiting && <Badge variant="outline">Will change</Badge>}
        </>
    );
}

/** Undoes a match, for a product that turned out to be another one. */
function Separate({
    product,
    records,
    connections,
}: {
    product: SyncProduct;
    records: SyncRecord[];
    connections: SyncConnection[];
}) {
    const { errors } = usePage().props;
    const matched = records.filter((r) => r.variant_id === null && r.external_id !== null && !r.missing);
    // Slate's own product is the copy of whatever stays.
    const others = matched.filter((r) => connections.find((c) => c.id === r.connection_id)?.connector !== 'slate');

    if (matched.length < 2 || others.length === 0) {
        return null;
    }

    return (
        <EditDialog title="Undo a match" trigger={<Button variant="outline">Undo a match</Button>}>
            {(close) => (
                <div className="space-y-4 text-sm">
                    <p>
                        Choose the one that&apos;s a different product. It gets its own place in Sync, and Slate
                        won&apos;t match the two again. What Slate already changed there stays as it is now, so check
                        its title, price, and stock afterwards.
                    </p>
                    {errors.connection_id && (
                        <p role="alert" className="text-destructive">
                            {errors.connection_id}
                        </p>
                    )}
                    <ul className="divide-y">
                        {others.map((record) => (
                            <li key={record.id} className="flex items-center justify-between gap-3 py-2">
                                <span>
                                    {record.seen.title || 'Untitled'}
                                    <span className="block text-xs text-muted-foreground">
                                        In {connections.find((c) => c.id === record.connection_id)?.name}
                                    </span>
                                </span>
                                <Button
                                    size="sm"
                                    variant="outline"
                                    onClick={() =>
                                        router.post(
                                            '/admin/sync/matches/separate',
                                            {
                                                product_id: product.id,
                                                connection_id: record.connection_id,
                                                external_id: record.external_id,
                                            },
                                            { onSuccess: close },
                                        )
                                    }
                                >
                                    It&apos;s different
                                </Button>
                            </li>
                        ))}
                    </ul>
                </div>
            )}
        </EditDialog>
    );
}

function Match({
    variant,
    product,
    candidates,
}: {
    variant: SyncVariant;
    product: SyncProduct;
    candidates: Candidate[];
}) {
    const { errors } = usePage().props;
    const [match, setMatch] = useState('');
    const [searched, setSearched] = useState(false);

    const search = (event: FormEvent) => {
        event.preventDefault();
        router.get(
            `/admin/sync/products/${product.id}`,
            { match },
            { only: ['candidates'], preserveState: true, preserveScroll: true, onSuccess: () => setSearched(true) },
        );
    };

    return (
        <EditDialog
            title="Match with another product"
            trigger={
                <Button variant="outline" size="sm">
                    Match by hand
                </Button>
            }
        >
            {(close) => (
                <div className="space-y-4 text-sm">
                    <p>
                        Slate matches by SKU, then by barcode. When it couldn&apos;t, find the same product in the other
                        system here.
                    </p>
                    <form onSubmit={search} className="flex gap-2">
                        <Input
                            type="search"
                            required
                            value={match}
                            onChange={(event) => setMatch(event.target.value)}
                            aria-label="Title, SKU or barcode"
                            placeholder="Title, SKU or barcode"
                        />
                        <Button variant="outline">Search</Button>
                    </form>
                    {errors.variant_id && (
                        <p role="alert" className="text-destructive">
                            {errors.variant_id}
                        </p>
                    )}
                    {searched && candidates.length === 0 && <p>Nothing else matches.</p>}
                    <ul className="divide-y">
                        {candidates.map((candidate) => (
                            <li key={candidate.id} className="flex items-center justify-between gap-3 py-2">
                                <span>
                                    {candidate.title || 'Untitled'}
                                    <span className="block text-xs text-muted-foreground">
                                        {candidate.sku || 'No SKU'}, in {candidate.connections}
                                    </span>
                                </span>
                                <Button
                                    size="sm"
                                    onClick={() =>
                                        router.post(
                                            '/admin/sync/matches',
                                            { variant_id: variant.id, other_id: candidate.id },
                                            { onSuccess: close },
                                        )
                                    }
                                >
                                    It&apos;s the same
                                </Button>
                            </li>
                        ))}
                    </ul>
                </div>
            )}
        </EditDialog>
    );
}
