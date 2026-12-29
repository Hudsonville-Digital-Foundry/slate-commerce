import { Link, useForm } from '@inertiajs/react';
import { SquareStack } from 'lucide-react';
import type { FormEvent } from 'react';

import { Confirm, EditDialog, Empty, Notice, PageHeader, Pager, Search } from '@/components/admin';
import { MoneyField, Select, TextField } from '@/components/field';
import { LotForm } from '@/components/lot-form';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { formatDate, useMoney } from '@/lib/money';
import {
    type Condition,
    type Game,
    type Lot as LotType,
    type LotCard,
    type LotTotals,
    printing,
    type Single,
} from '@/lib/singles';
import type { Paginated } from '@/types';

type Filters = { search: string; game: string; condition: string };

interface Props {
    lot: LotType;
    cards: Paginated<LotCard>;
    /** Which card each variant is. */
    copies: Record<string, Single>;
    totals: LotTotals;
    games: Game[];
    conditions: Condition[];
    filters: Filters;
    /** The first cards in stock that match the filters. */
    found: Single[];
    matches: number;
}

export default function Lot(props: Props) {
    const { lot, cards, copies, totals, conditions } = props;
    const { money } = useMoney();
    const path = `/admin/singles/lots/${lot.id}`;
    const open = lot.status === 'open';
    const manyLocations = new Set(cards.data.map(({ location }) => location.id)).size > 1;

    return (
        <>
            <PageHeader
                ofStore={lot.store_id}
                title={lot.name}
                description={
                    lot.sold_at
                        ? `Sold ${formatDate(lot.sold_at)}${lot.buyer && ` to ${lot.buyer}`}`
                        : lot.buyer && `For ${lot.buyer}`
                }
                back={{ href: '/admin/singles/lots', label: 'Lots' }}
            >
                {open && (
                    <Confirm label="Delete" question="Delete this lot and put its cards back on sale?" href={path} />
                )}
                {!open && lot.order && (
                    <Button asChild variant="outline">
                        <Link href={`/admin/orders/${lot.order.id}`}>Order {lot.order.number}</Link>
                    </Button>
                )}
                {!open && (!lot.order || lot.order.status === 'canceled') && (
                    <Confirm
                        label="Undo the sale"
                        question="Undo this sale and put the cards back?"
                        href={`${path}/sale`}
                    />
                )}
                {cards.total > 0 && (
                    <>
                        <Button asChild variant="outline">
                            <a href={`${path}/cards.csv`} download>
                                List for the buyer
                            </a>
                        </Button>
                        <EditDialog title="Copy this lot" trigger={<Button variant="outline">Copy</Button>}>
                            {(close) => <CopyForm lot={lot} close={close} />}
                        </EditDialog>
                    </>
                )}
                {open && (
                    <>
                        <EditDialog title="Change lot" trigger={<Button variant="outline">Change</Button>}>
                            {(close) => <LotForm lot={lot} close={close} />}
                        </EditDialog>
                        {totals.cards > 0 && (
                            <>
                                <EditDialog
                                    title="Sell this lot"
                                    trigger={<Button variant="outline">Mark as sold</Button>}
                                >
                                    {(close) => <SaleForm lot={lot} price={totals.price} close={close} />}
                                </EditDialog>
                                <Button asChild>
                                    <Link href={`/admin/orders/create?lot=${lot.id}`}>Sell with an order</Link>
                                </Button>
                            </>
                        )}
                    </>
                )}
            </PageHeader>
            {lot.note && <p className="text-sm whitespace-pre-line">{lot.note}</p>}
            <Money lot={lot} totals={totals} />
            {open && <AddCards {...props} path={path} />}
            {cards.data.length === 0 ? (
                <Empty icon={SquareStack} title="No cards in this lot yet">
                    Search your stock above, or add the cards that came with it.
                </Empty>
            ) : (
                <Card>
                    <CardHeader>
                        <CardTitle>
                            <h2>Cards in the lot</h2>
                        </CardTitle>
                    </CardHeader>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Card</TableHead>
                                    <TableHead>Condition</TableHead>
                                    {manyLocations && <TableHead>Location</TableHead>}
                                    <TableHead className="text-right">Came with it</TableHead>
                                    <TableHead className="text-right">In the lot</TableHead>
                                    <TableHead className="text-right">Worth each</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {cards.data.map((card) => {
                                    const copy = copies[card.variant_id];

                                    return (
                                        <TableRow key={card.id}>
                                            <TableCell>
                                                {copy ? <CardName single={copy} /> : card.variant.sku}
                                            </TableCell>
                                            <TableCell>{copy && state(copy, conditions)}</TableCell>
                                            {manyLocations && <TableCell>{card.location.name}</TableCell>}
                                            <TableCell className="text-right tabular-nums">{card.bought}</TableCell>
                                            <TableCell className="text-right tabular-nums">
                                                {open ? (
                                                    <Quantity
                                                        card={card}
                                                        name={copy?.card.name ?? 'this card'}
                                                        path={path}
                                                    />
                                                ) : (
                                                    card.quantity
                                                )}
                                            </TableCell>
                                            <TableCell className="text-right tabular-nums">
                                                {money(card.value ?? copy?.market_price ?? card.variant.price)}
                                            </TableCell>
                                        </TableRow>
                                    );
                                })}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={cards} />
        </>
    );
}

const count = (cards: number) => (cards === 1 ? '1 card' : `${cards.toLocaleString()} cards`);

const state = (single: Single, conditions: Condition[]) =>
    [
        single.grader
            ? `${single.grader} ${single.grade}`
            : conditions.find(({ code }) => code === single.condition)?.name,
        single.finish !== 'Normal' && single.finish,
    ]
        .filter(Boolean)
        .join(', ');

function CardName({ single: { card } }: { single: Single }) {
    return (
        <div className="min-w-40">
            <Link
                href={`/admin/products/${card.product_id}`}
                className="font-medium underline-offset-4 hover:underline"
            >
                {card.name}
            </Link>
            <p className="text-xs whitespace-normal text-muted-foreground">
                {[printing(card), card.language !== 'en' && card.language.toUpperCase()].filter(Boolean).join(', ')}
            </p>
        </div>
    );
}

function Money({ lot, totals }: { lot: LotType; totals: LotTotals }) {
    const { money } = useMoney();
    const figures: [label: string, amount: string, note?: string][] = [
        ['Cards', totals.cards.toLocaleString(), `Worth ${money(totals.value)}`],
        ['You paid', money(lot.cost)],
        ['From your stock', money(totals.added), count(totals.added_cards)],
        ['Kept for the store', money(totals.removed), count(totals.removed_cards)],
        ['Price', money(totals.price), lot.price === null ? `${lot.percent}% of the value` : 'Fixed'],
        ['Margin', money(totals.margin)],
    ];

    return (
        <Card>
            <CardContent className="grid gap-3">
                <dl className="grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-6">
                    {figures.map(([label, amount, note]) => (
                        <div key={label}>
                            <dt className="text-sm text-muted-foreground">{label}</dt>
                            <dd className="text-lg font-semibold tabular-nums">{amount}</dd>
                            {note && <dd className="text-xs text-muted-foreground">{note}</dd>}
                        </div>
                    ))}
                </dl>
                <p className="text-xs text-muted-foreground">
                    Your margin is the price, minus what you paid and what the cards from your stock are worth, plus
                    what the cards you kept are worth.
                </p>
            </CardContent>
        </Card>
    );
}

function AddCards({ lot, path, games, conditions, filters, found, matches }: Props & { path: string }) {
    const searched = !!(filters.search || filters.game || filters.condition);

    return (
        <Card>
            <CardHeader>
                <CardTitle className="flex flex-wrap items-center justify-between gap-2">
                    <h2>Add cards from your stock</h2>
                    <span className="flex flex-wrap gap-2">
                        <Button asChild variant="outline" size="sm">
                            <Link href={`/admin/singles/scans?lot=${lot.id}`}>Scan cards that came with it</Link>
                        </Button>
                        <Button asChild variant="outline" size="sm">
                            <Link href={`/admin/singles/create?lot=${lot.id}`}>Add cards that came with it</Link>
                        </Button>
                    </span>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4">
                <Search
                    key={JSON.stringify(filters)}
                    path={path}
                    placeholder="Name, set, number, or cert"
                    filters={filters}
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
                </Search>
                {searched && matches === 0 && <Notice tone="info">No cards in stock match.</Notice>}
                {matches > 0 && (
                    <>
                        <AddAll key={JSON.stringify(filters)} filters={filters} matches={matches} path={path} />
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Card</TableHead>
                                    <TableHead>Condition</TableHead>
                                    <TableHead className="text-right">Your price</TableHead>
                                    <TableHead className="text-right">On sale</TableHead>
                                    <TableHead />
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {found.map((single) => (
                                    <Found key={single.id} single={single} conditions={conditions} path={path} />
                                ))}
                            </TableBody>
                        </Table>
                        {matches > found.length && (
                            <p className="text-xs text-muted-foreground">
                                These are the first {found.length} of {matches.toLocaleString()}.
                            </p>
                        )}
                    </>
                )}
            </CardContent>
        </Card>
    );
}

function Found({ single, conditions, path }: { single: Single; conditions: Condition[]; path: string }) {
    const { money } = useMoney();
    const form = useForm({ variant_id: single.variant_id, quantity: 1 });
    const available = (single.variant.levels ?? []).reduce(
        (sum, level) => sum + Math.max(level.on_hand - level.committed, 0),
        0,
    );

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`${path}/cards`, { preserveScroll: true, preserveState: true });
    };

    return (
        <TableRow>
            <TableCell>
                <CardName single={single} />
            </TableCell>
            <TableCell>{state(single, conditions)}</TableCell>
            <TableCell className="text-right tabular-nums">{money(single.variant.price)}</TableCell>
            <TableCell className="text-right tabular-nums">{available}</TableCell>
            <TableCell>
                <form onSubmit={submit} className="flex justify-end gap-2">
                    <Input
                        type="number"
                        min={1}
                        max={available}
                        className="h-(--control-sm) w-20"
                        aria-label={`How many ${single.card.name} to add`}
                        disabled={available === 0}
                        value={form.data.quantity}
                        onChange={(event) => form.setData('quantity', Number(event.target.value))}
                    />
                    <Button size="sm" variant="outline" disabled={available === 0 || form.processing}>
                        Add
                    </Button>
                </form>
            </TableCell>
        </TableRow>
    );
}

function AddAll({ filters, matches, path }: { filters: Filters; matches: number; path: string }) {
    const { currency } = useMoney();
    const form = useForm<{ keep: number; most: number; maximum_price: number | null }>({
        keep: 0,
        most: 0,
        maximum_price: null,
    });
    const problem = Object.values(form.errors).join(' ');

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            search: filters.search,
            game: filters.game,
            condition: filters.condition,
            maximum_price: data.maximum_price || null,
        }));
        form.post(`${path}/cards`, { preserveScroll: true, preserveState: true });
    };

    return (
        <form onSubmit={submit} className="grid gap-3 rounded-lg border p-3">
            <div className="grid items-start gap-3 sm:grid-cols-3">
                <TextField
                    label="Keep in the store"
                    help="Copies of each card."
                    type="number"
                    min={0}
                    value={String(form.data.keep)}
                    onChange={(keep) => form.setData('keep', Number(keep))}
                />
                <TextField
                    label="At most in the lot"
                    help="Copies of each card. 0 for no limit."
                    type="number"
                    min={0}
                    value={String(form.data.most)}
                    onChange={(most) => form.setData('most', Number(most))}
                />
                <MoneyField
                    label="Only cards up to"
                    help="Your price. 0 for any."
                    currency={currency}
                    value={form.data.maximum_price ?? 0}
                    onChange={(price) => form.setData('maximum_price', price)}
                />
            </div>
            {problem && (
                <p role="alert" className="text-sm text-destructive">
                    {problem}
                </p>
            )}
            <Button className="w-fit" disabled={form.processing}>
                {matches === 1 ? 'Add what is in stock' : 'Add all that match'}
            </Button>
        </form>
    );
}

function Quantity({ card, name, path }: { card: LotCard; name: string; path: string }) {
    return (
        <EditDialog
            title={`${name} in this lot`}
            trigger={
                <Button
                    variant="outline"
                    size="sm"
                    className="tabular-nums"
                    aria-label={`${card.quantity} ${name} in the lot. Change it`}
                >
                    {card.quantity}
                </Button>
            }
        >
            {(close) => <QuantityForm card={card} path={path} close={close} />}
        </EditDialog>
    );
}

function QuantityForm({ card, path, close }: { card: LotCard; path: string; close: () => void }) {
    const form = useForm({ quantity: card.quantity });
    const save = (quantity: number) => {
        form.transform(() => ({ quantity }));
        form.put(`${path}/cards/${card.id}`, { onSuccess: close, preserveScroll: true });
    };

    return (
        <form
            onSubmit={(event) => {
                event.preventDefault();
                save(form.data.quantity);
            }}
            className="grid gap-4"
        >
            <TextField
                label="Copies in the lot"
                help="Any copies you take out go on sale in your store."
                type="number"
                min={0}
                required
                value={String(form.data.quantity)}
                error={form.errors.quantity}
                onChange={(quantity) => form.setData('quantity', Number(quantity))}
            />
            <div className="flex flex-wrap justify-end gap-2">
                <Button type="button" variant="outline" disabled={form.processing} onClick={() => save(0)}>
                    Take them all out
                </Button>
                <Button disabled={form.processing}>Save</Button>
            </div>
        </form>
    );
}

function SaleForm({ lot, price, close }: { lot: LotType; price: number; close: () => void }) {
    const { currency } = useMoney();
    const form = useForm({ buyer: lot.buyer, price });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`/admin/singles/lots/${lot.id}/sale`, { onSuccess: close, preserveScroll: true });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Buyer"
                value={form.data.buyer}
                error={form.errors.buyer}
                onChange={(buyer) => form.setData('buyer', buyer)}
            />
            <MoneyField
                label="Price"
                help="What the buyer pays for the whole lot."
                currency={currency}
                value={form.data.price}
                error={form.errors.price}
                onChange={(amount) => form.setData('price', amount)}
            />
            <p className="text-sm text-muted-foreground">
                This takes the cards out of your stock. It doesn't make an order or take a payment, so settle up with
                the buyer yourself.
            </p>
            <Button disabled={form.processing}>Mark as sold</Button>
        </form>
    );
}

function CopyForm({ lot, close }: { lot: LotType; close: () => void }) {
    const form = useForm({ name: lot.name });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post(`/admin/singles/lots/${lot.id}/copies`, { onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <p className="text-sm">
                You'll get a new lot with the same cards, as far as you have them in stock now. It's handy for a buyer
                who wants the same thing every time.
            </p>
            <TextField
                label="Name of the new lot"
                required
                value={form.data.name}
                error={form.errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <Button disabled={form.processing}>Copy</Button>
        </form>
    );
}
