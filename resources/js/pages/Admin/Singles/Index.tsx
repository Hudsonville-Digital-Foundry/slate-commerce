import { Link, router, useForm, usePage } from '@inertiajs/react';
import { SearchX, SquareStack, TrendingUp } from 'lucide-react';
import type { FormEvent } from 'react';

import { EditDialog, Empty, Notice, PageHeader, Pager, Search } from '@/components/admin';
import { CheckField, MoneyField, Select } from '@/components/field';
import { StockCount } from '@/components/stock';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useCan } from '@/lib/access';
import { formatDate, useMoney } from '@/lib/money';
import { type Condition, type Game, type Offer, offerText, printing, type Single } from '@/lib/singles';
import type { Location, Paginated } from '@/types';

type Filters = { search: string; game: string; condition: string; show: string };

interface Props {
    singles: Paginated<Single>;
    filters: Filters;
    /** How many new prices wait for staff. */
    waiting: number;
    games: Game[];
    locations: Location[];
    conditions: Condition[];
    /** Why market prices can't be read now, or empty. */
    problem: string;
    has_prices: boolean;
    /** What the store pays, by variant. */
    offers: Record<string, Offer>;
    /** By product. */
    pictures: Record<string, string>;
}

export default function Index({
    singles,
    filters,
    waiting,
    games,
    locations,
    conditions,
    problem,
    has_prices,
    offers,
    pictures,
}: Props) {
    const { money } = useMoney();
    const can = useCan();
    const { desks } = usePage().props;
    const filtered = Object.values(filters).some(Boolean);
    const names = Object.fromEntries(conditions.map(({ code, name }) => [code, name]));
    const none = games.length === 0;

    return (
        <>
            <PageHeader title="Singles" description="Trading cards by printing, condition and finish.">
                {can('singles.manage') && has_prices && singles.total > 0 && filters.show !== 'waiting' && (
                    <FollowAll filters={filters} total={singles.total} />
                )}
                {can('costs.view') && (
                    <Button asChild variant="outline">
                        <Link href="/admin/singles/lots">Lots</Link>
                    </Button>
                )}
                {can('singles.manage') && desks?.includes('tcgplayer') && (
                    <Button asChild variant="outline">
                        <Link href="/admin/singles/tcgplayer">TCGplayer</Link>
                    </Button>
                )}
                {can('singles.manage') && (
                    <Button asChild variant="outline">
                        <Link href="/admin/singles/pricing">Prices and offers</Link>
                    </Button>
                )}
                {can('singles.manage') && (
                    <Button asChild variant="outline">
                        <Link href="/admin/singles/scans">Scan cards</Link>
                    </Button>
                )}
                <Button asChild>
                    <Link href="/admin/singles/create">Add cards</Link>
                </Button>
            </PageHeader>
            {problem && <Notice>Market prices couldn't be updated: {problem}</Notice>}
            {waiting > 0 && filters.show !== 'waiting' && (
                <Notice>
                    {waiting === 1 ? 'One market price' : `${waiting} market prices`} moved so far that Slate didn't
                    follow by itself. <Link href="/admin/singles?show=waiting">Look at the new prices</Link>
                </Notice>
            )}
            {!none && (
                <Search
                    key={JSON.stringify(filters)}
                    path="/admin/singles"
                    placeholder="Name, set, number, or cert"
                    filters={{ ...filters }}
                >
                    <Select
                        name="game"
                        aria-label="Game"
                        defaultValue={filters.game}
                        options={[['', 'Any game'], ...games.map(({ id, name }): [string, string] => [id, name])]}
                    />
                    <Select
                        name="condition"
                        aria-label="Condition"
                        defaultValue={filters.condition}
                        options={[
                            ['', 'Any condition'],
                            ...conditions.map(({ code, name }): [string, string] => [code, name]),
                            ['graded', 'Graded'],
                        ]}
                    />
                    <Select
                        name="show"
                        aria-label="Show"
                        defaultValue={filters.show}
                        options={[
                            ['', 'In stock'],
                            ['all', 'Also sold out'],
                            ['waiting', 'New prices to check'],
                        ]}
                    />
                </Search>
            )}
            {singles.data.length === 0 ? (
                none ? (
                    <Empty
                        icon={SquareStack}
                        title="Add your first single"
                        action={
                            <>
                                <Button asChild>
                                    <Link href="/admin/singles/create">Add cards</Link>
                                </Button>
                                <Button asChild variant="outline">
                                    <Link href="/admin/import">Import from TCGplayer</Link>
                                </Button>
                            </>
                        }
                    >
                        Look a card up, say how many you have in which condition, and it is for sale.
                    </Empty>
                ) : (
                    <Empty icon={SearchX} title={filtered ? 'No cards match' : 'Nothing in stock'}>
                        {filters.show === 'waiting'
                            ? 'No new prices wait for you.'
                            : 'Try another search, or show the cards that are sold out too.'}
                    </Empty>
                )
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Card</TableHead>
                                    <TableHead>Condition</TableHead>
                                    {locations.map((location) => (
                                        <TableHead key={location.id}>{location.name}</TableHead>
                                    ))}
                                    {has_prices && <TableHead className="text-right">Market</TableHead>}
                                    {has_prices && (
                                        <TableHead className="text-right">You pay, cash or credit</TableHead>
                                    )}
                                    <TableHead className="text-right">Price</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {singles.data.map((single) => {
                                    const offer = offers[single.variant_id];

                                    return (
                                        <TableRow key={single.id}>
                                            <TableCell>
                                                <CardName single={single} picture={pictures[single.card.product_id]} />
                                            </TableCell>
                                            <TableCell>
                                                {single.grader ? (
                                                    <>
                                                        {single.grader} {single.grade}
                                                        <span className="block text-xs text-muted-foreground">
                                                            {single.cert_number}
                                                        </span>
                                                    </>
                                                ) : (
                                                    names[single.condition]
                                                )}
                                                {single.finish !== 'Normal' && (
                                                    <span className="block text-xs text-muted-foreground">
                                                        {single.finish}
                                                    </span>
                                                )}
                                            </TableCell>
                                            {locations.map((location) => (
                                                <TableCell key={location.id}>
                                                    <StockCount variant={single.variant} location={location} />
                                                </TableCell>
                                            ))}
                                            {has_prices && (
                                                <TableCell
                                                    className="text-right tabular-nums"
                                                    title={
                                                        single.market_priced_at
                                                            ? `Seen ${formatDate(single.market_priced_at)}`
                                                            : undefined
                                                    }
                                                >
                                                    {single.market_price === null ? (
                                                        <span className="text-muted-foreground">Unknown</span>
                                                    ) : (
                                                        money(single.market_price)
                                                    )}
                                                </TableCell>
                                            )}
                                            {has_prices && (
                                                <TableCell className="text-right text-muted-foreground tabular-nums">
                                                    {offer && offerText(offer, money)}
                                                </TableCell>
                                            )}
                                            <TableCell className="text-right">
                                                <Price single={single} hasPrices={has_prices} />
                                            </TableCell>
                                        </TableRow>
                                    );
                                })}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={singles} />
        </>
    );
}

function CardName({ single: { card }, picture }: { single: Single; picture: string | undefined }) {
    return (
        <div className="flex items-center gap-3">
            {picture ? (
                <img src={picture} alt="" loading="lazy" className="h-14 w-10 shrink-0 object-contain" />
            ) : (
                <span className="h-14 w-10 shrink-0 rounded bg-muted" />
            )}
            <div className="min-w-40">
                <Link
                    href={`/admin/products/${card.product_id}`}
                    className="font-medium underline-offset-4 hover:underline"
                >
                    {card.name}
                </Link>
                <p className="text-xs whitespace-normal text-muted-foreground">
                    {[printing(card), card.rarity, card.language !== 'en' && card.language.toUpperCase()]
                        .filter(Boolean)
                        .join(', ')}
                </p>
                <p className="text-xs text-muted-foreground">{card.game_name}</p>
            </div>
        </div>
    );
}

function Price({ single, hasPrices }: { single: Single; hasPrices: boolean }) {
    const { money } = useMoney();
    const { price } = single.variant;
    const settle = (chosen: number, follows: boolean) =>
        router.put(`/admin/singles/${single.id}`, { price: chosen, follows_market: follows }, { preserveScroll: true });

    if (single.proposed_price !== null) {
        return (
            <div className="flex justify-end gap-2">
                <Button size="sm" onClick={() => settle(single.proposed_price ?? price, true)}>
                    Change to {money(single.proposed_price)}
                </Button>
                <Button size="sm" variant="outline" onClick={() => settle(price, false)}>
                    Keep {money(price)}
                </Button>
            </div>
        );
    }

    return (
        <EditDialog
            title={`Price of ${single.card.name}`}
            trigger={
                <Button
                    variant="outline"
                    size="sm"
                    className="tabular-nums"
                    aria-label={`${money(price)}${single.follows_market ? ', follows the market' : ''}. Change it`}
                >
                    {single.follows_market && <TrendingUp className="text-success" aria-hidden />}
                    {money(price)}
                </Button>
            }
        >
            {(close) => <PriceForm single={single} canFollow={hasPrices && !single.grader} close={close} />}
        </EditDialog>
    );
}

function PriceForm({ single, canFollow, close }: { single: Single; canFollow: boolean; close: () => void }) {
    const { currency } = useMoney();
    const form = useForm({ price: single.variant.price, follows_market: single.follows_market });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(`/admin/singles/${single.id}`, { onSuccess: close, preserveScroll: true });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            {canFollow && (
                <CheckField
                    label="Follow the market"
                    help="Slate sets the price from the market price and your rules, once a day."
                    checked={form.data.follows_market}
                    onChange={(follows) => form.setData('follows_market', follows)}
                />
            )}
            {!form.data.follows_market && (
                <MoneyField
                    label="Price"
                    currency={currency}
                    value={form.data.price}
                    error={form.errors.price}
                    onChange={(price) => form.setData('price', price)}
                />
            )}
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}

function FollowAll({ filters, total }: { filters: Filters; total: number }) {
    const set = (follow: boolean, close: () => void) =>
        router.put('/admin/singles/following', { ...filters, follow }, { onSuccess: close, preserveScroll: true });

    return (
        <EditDialog title="Follow the market" trigger={<Button variant="outline">Follow the market</Button>}>
            {(close) => (
                <div className="grid gap-4 text-sm">
                    <p>
                        This is for all {total.toLocaleString()} rows that your search shows, except graded cards.
                        Prices that you typed in are replaced by ones from the market.
                    </p>
                    <div className="flex flex-wrap justify-end gap-2">
                        <Button variant="outline" onClick={() => set(false, close)}>
                            Keep prices as they are
                        </Button>
                        <Button onClick={() => set(true, close)}>Follow the market</Button>
                    </div>
                </div>
            )}
        </EditDialog>
    );
}
