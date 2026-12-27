import { router, useForm } from '@inertiajs/react';
import type { FormEvent, ReactNode } from 'react';

import { Notice, PageHeader, Pager } from '@/components/admin';
import { MoneyField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { formatDate, useMoney } from '@/lib/money';
import type { Paginated, Product, Variant } from '@/types';

interface Settings {
    keep: number;
    most: number;
    percent: number;
    minimum_price: number;
}

interface File {
    id: number;
    status: 'review' | 'ready' | 'live' | 'dropped';
    /** How many cards on sale there Slate has no match for. */
    unknown: number;
    /** Sold on TCGplayer, but not in stock anymore. */
    oversold: { title: string; quantity: number }[];
    downloaded_at: string | null;
    updated_at: string;
}

interface Listing {
    id: number;
    quantity: number;
    price: number | null;
    /** How many fewer there are on TCGplayer than there should be. */
    missing: number;
    change: number;
    new_price: number | null;
    variant: Variant & { product: Product };
}

interface Props {
    settings: Settings;
    /** What staff are working on. */
    file: File | null;
    /** The newest file that is on TCGplayer. */
    last: File | null;
    missing: Listing[];
    changes: Paginated<Listing>;
    summary: { cards: number; added: number; removed: number; ended: number; prices: number };
    /** Sets with cards that TCGplayer's files had no row for. */
    unlisted: { game: string; set: string; cards: number }[];
}

const path = '/admin/singles/tcgplayer';
const count = (n: number, one: string, many = `${one}s`) => `${n.toLocaleString()} ${n === 1 ? one : many}`;

export default function TCGplayer({ settings, file, last, missing, changes, summary, unlisted }: Props) {
    const reviewing = file?.status === 'review';
    const oversold = (file ?? last)?.oversold ?? [];

    return (
        <>
            <PageHeader
                ofStore
                title="TCGplayer"
                description={
                    last
                        ? `Your last file went live ${formatDate(last.updated_at)}. The more often you do this, the less you'll sell twice.`
                        : 'Sell your singles there too, with a file each way.'
                }
                back={{ href: '/admin/singles', label: 'Singles' }}
            />
            {oversold.length > 0 && (
                <Notice>
                    These sold on TCGplayer, but you didn't have them for sale anymore. Look for a copy, or cancel the
                    order there:{' '}
                    {oversold.map(({ title, quantity }) => `${title} (${quantity.toLocaleString()})`).join('; ')}
                </Notice>
            )}
            {file === null && <Upload again={false} />}
            {reviewing && <Sales key={file.id} file={file} missing={missing} />}
            {file?.status === 'ready' && <Ready file={file} changes={changes} summary={summary} />}
            {file?.status === 'ready' && !file.downloaded_at && <Upload again />}
            <SettingsForm settings={settings} />
            {unlisted.length > 0 && <UnlistedSets sets={unlisted} />}
        </>
    );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>{title}</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4">{children}</CardContent>
        </Card>
    );
}

function Upload({ again }: { again: boolean }) {
    const form = useForm<{ file: globalThis.File | null }>({ file: null });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`${path}/files`, { preserveScroll: true });
    };

    return (
        <Section title={again ? 'Add another file from TCGplayer' : "Give Slate TCGplayer's file"}>
            <p className="text-sm text-muted-foreground">
                In TCGplayer's seller portal, open the Pricing tab and choose Export From Live. Slate compares it with
                last time to see what sold, then makes a file with your new stock and prices.
            </p>
            <form onSubmit={submit} className="grid max-w-md gap-4">
                <Input
                    type="file"
                    accept=".csv,text/csv"
                    required
                    aria-label="CSV file from TCGplayer"
                    onChange={(event) => form.setData('file', event.target.files?.[0] ?? null)}
                />
                {form.errors.file && (
                    <p role="alert" className="text-sm text-destructive">
                        {form.errors.file}
                    </p>
                )}
                <Button disabled={form.processing} className="w-fit">
                    {form.processing ? 'Reading' : 'Read this file'}
                </Button>
            </form>
        </Section>
    );
}

const nameOf = ({ variant }: Listing) => (
    <>
        {variant.product.title}
        <span className="block text-xs text-muted-foreground">{variant.title}</span>
    </>
);

function Sales({ file, missing }: { file: File; missing: Listing[] }) {
    const form = useForm({ sold: Object.fromEntries(missing.map(({ id, missing: n }) => [id, n])) });
    const errors = form.errors as Record<string, string | undefined>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(`${path}/files/${file.id}/sales`, { preserveScroll: true });
    };

    return (
        <Section title="Did these sell?">
            <p className="text-sm text-muted-foreground">
                TCGplayer has fewer of these than last time. Lower the number if you took some down yourself. Slate
                takes what sold off your stock.
            </p>
            {errors.file && <Notice>{errors.file}</Notice>}
            <form onSubmit={submit} className="grid gap-4">
                <Table>
                    <TableHeader>
                        <TableRow>
                            <TableHead>Card</TableHead>
                            <TableHead className="text-right">Listed</TableHead>
                            <TableHead className="text-right">Gone</TableHead>
                            <TableHead className="w-32">Sold</TableHead>
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {missing.map((listing) => (
                            <TableRow key={listing.id}>
                                <TableCell className="whitespace-normal">{nameOf(listing)}</TableCell>
                                <TableCell className="text-right tabular-nums">
                                    {listing.quantity.toLocaleString()}
                                </TableCell>
                                <TableCell className="text-right tabular-nums">
                                    {listing.missing.toLocaleString()}
                                </TableCell>
                                <TableCell>
                                    <Input
                                        type="number"
                                        min={0}
                                        max={listing.missing}
                                        required
                                        aria-label={`Sold copies of ${listing.variant.product.title}, ${listing.variant.title}`}
                                        value={form.data.sold[listing.id]}
                                        onChange={(event) =>
                                            form.setData('sold', {
                                                ...form.data.sold,
                                                [listing.id]: Number(event.target.value),
                                            })
                                        }
                                    />
                                    {errors[`sold.${listing.id}`] && (
                                        <p role="alert" className="text-sm text-destructive">
                                            {errors[`sold.${listing.id}`]}
                                        </p>
                                    )}
                                </TableCell>
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
                <div className="flex flex-wrap gap-2">
                    <Button disabled={form.processing}>Take what sold off my stock</Button>
                    <Finish file={file} live={false} label="Start over" />
                </div>
            </form>
        </Section>
    );
}

function Finish({ file, live, label }: { file: File; live: boolean; label: string }) {
    return (
        <Button
            type="button"
            variant={live ? 'default' : 'outline'}
            onClick={() => router.put(`${path}/files/${file.id}`, { live }, { preserveScroll: true })}
        >
            {label}
        </Button>
    );
}

function Ready({ file, changes, summary }: { file: File; changes: Paginated<Listing>; summary: Props['summary'] }) {
    const { money } = useMoney();
    const parts = [
        summary.added > 0 && `${count(summary.added, 'copy', 'copies')} to add`,
        summary.removed > 0 && `${count(summary.removed, 'copy', 'copies')} to take down`,
        summary.prices > 0 && `${count(summary.prices, 'card')} with only a new price`,
    ].filter((part) => part !== false);

    if (summary.cards === 0) {
        return (
            <Section title="Nothing to change">
                <p className="text-sm text-muted-foreground">
                    TCGplayer already has what you want to list. Below you can change what you list, or see which cards
                    TCGplayer's file didn't have.
                </p>
                <Unknown count={file.unknown} />
            </Section>
        );
    }

    return (
        <Section title={file.downloaded_at ? 'Is it live yet?' : 'Your file for TCGplayer is ready'}>
            <p className="text-sm text-muted-foreground">
                {count(summary.cards, 'card')} in all: {new Intl.ListFormat('en').format(parts)}.
            </p>
            {summary.ended > 0 && (
                <Notice>
                    {count(summary.ended, 'card')} won't be for sale on TCGplayer anymore, because you don't have enough
                    copies, or because of what you chose below.
                </Notice>
            )}
            <Unknown count={file.unknown} />
            <ol className="grid list-decimal gap-1 pl-5 text-sm">
                <li>Download the file.</li>
                <li>On TCGplayer's Pricing tab, choose Import To Staged and pick it.</li>
                <li>Look it over in Staged Inventory, then choose Move to Live.</li>
                <li>Come back here and say it's live, so Slate knows what to compare with next time.</li>
            </ol>
            <div className="flex flex-wrap gap-2">
                <Button asChild variant={file.downloaded_at ? 'outline' : 'default'}>
                    <a
                        href={`${path}/files/${file.id}/upload.csv`}
                        download
                        // The page has another question once the file is on its way...
                        onClick={() => setTimeout(() => router.reload(), 1500)}
                    >
                        {file.downloaded_at ? 'Download it again' : 'Download the file'}
                    </a>
                </Button>
                {file.downloaded_at && <Finish file={file} live label="It's live on TCGplayer" />}
                <Finish file={file} live={false} label="I didn't use it" />
            </div>
            <Table>
                <TableHeader>
                    <TableRow>
                        <TableHead>Card</TableHead>
                        <TableHead className="text-right">Listed now</TableHead>
                        <TableHead className="text-right">After this</TableHead>
                        <TableHead className="text-right">Price</TableHead>
                    </TableRow>
                </TableHeader>
                <TableBody>
                    {changes.data.map((listing) => (
                        <TableRow key={listing.id}>
                            <TableCell className="whitespace-normal">{nameOf(listing)}</TableCell>
                            <TableCell className="text-right tabular-nums">
                                {listing.quantity.toLocaleString()}
                            </TableCell>
                            <TableCell className="text-right tabular-nums">
                                {(listing.quantity + listing.change).toLocaleString()}
                            </TableCell>
                            <TableCell className="text-right tabular-nums">
                                {money(listing.new_price ?? 0)}
                                {listing.price !== null && listing.price !== listing.new_price && (
                                    <span className="block text-xs text-muted-foreground">
                                        was {money(listing.price)}
                                    </span>
                                )}
                            </TableCell>
                        </TableRow>
                    ))}
                </TableBody>
            </Table>
            <Pager page={changes} />
        </Section>
    );
}

const Unknown = ({ count: cards }: { count: number }) =>
    cards > 0 && (
        <p className="text-sm text-muted-foreground">
            {count(cards, 'card')} on sale there {cards === 1 ? "isn't" : "aren't"} in Slate, so Slate leaves{' '}
            {cards === 1 ? 'it' : 'them'} alone.
        </p>
    );

function SettingsForm({ settings }: { settings: Settings }) {
    const { currency } = useMoney();
    const form = useForm(settings);

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(`${path}/settings`, { preserveScroll: true });
    };

    const number = (field: 'keep' | 'most' | 'percent', label: string, help: string, min = 0) => (
        <TextField
            label={label}
            help={help}
            type="number"
            min={min}
            required
            value={String(form.data[field])}
            error={form.errors[field]}
            onChange={(value) => form.setData(field, Number(value))}
        />
    );

    return (
        <Section title="What you list">
            <form onSubmit={submit} className="grid gap-4">
                <div className="grid gap-4 sm:grid-cols-2">
                    {number(
                        'keep',
                        'Copies to keep back',
                        'With 1, a card is listed once you have two. That leaves you a spare if one sells in both places.',
                    )}
                    {number('most', 'Most copies to list', 'Of each card, in each condition. 0 means no limit.')}
                    {number('percent', 'Percent of your price', "Above 100 helps cover TCGplayer's fees.", 1)}
                    <MoneyField
                        label="Lowest price to list"
                        help="Cards that would cost less there stay in your shop."
                        currency={currency}
                        value={form.data.minimum_price}
                        error={form.errors.minimum_price}
                        onChange={(amount) => form.setData('minimum_price', amount)}
                    />
                </div>
                <Button disabled={form.processing} className="w-fit">
                    Save
                </Button>
            </form>
        </Section>
    );
}

const shown = 30;

function UnlistedSets({ sets }: { sets: Props['unlisted'] }) {
    return (
        <Section title="Not on TCGplayer yet">
            <p className="text-sm text-muted-foreground">
                TCGplayer's files didn't have these cards, so Slate can't list them. On the Pricing tab, choose Export
                Filtered CSV for these sets, and give Slate that file too. Slate finds a card by its game, set, number,
                and condition, so if one stays here, check how TCGplayer writes those.
            </p>
            <ul className="grid gap-1 text-sm sm:grid-cols-2">
                {sets.slice(0, shown).map(({ game, set, cards }) => (
                    <li key={`${game} ${set}`}>
                        {set || 'No set'} <span className="text-muted-foreground">({game})</span>:{' '}
                        {count(cards, 'card')}
                    </li>
                ))}
            </ul>
            {sets.length > shown && (
                <p className="text-sm text-muted-foreground">And {count(sets.length - shown, 'more set')}.</p>
            )}
        </Section>
    );
}
