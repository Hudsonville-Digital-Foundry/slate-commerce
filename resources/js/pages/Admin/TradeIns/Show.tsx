import { Link, router, useForm, usePage } from '@inertiajs/react';
import { Trash2 } from 'lucide-react';
import { type FormEvent, useState } from 'react';

import { Confirm, EditDialog, PageHeader, Status } from '@/components/admin';
import { MoneyField, SelectField, TextAreaField, TextField } from '@/components/field';
import { CustomerField, type FoundVariant, type Person, personOf, VariantFinder } from '@/components/lookups';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useCan } from '@/lib/access';
import { formatDate, useMoney } from '@/lib/money';
import type { Lot } from '@/lib/singles';
import { conditions, type Rates, statuses, suggest, type TradeIn, type TradeInItem, worth } from '@/lib/trade-ins';
import { newKey } from '@/lib/utils';
import type { Location } from '@/types';

interface Props {
    /** Null while someone makes a new offer. */
    trade_in: TradeIn | null;
    rates: Rates;
    locations: Location[];
    /** How many the store has of each item, by its key. */
    stock: Record<string, number>;
    /** What the store pays for each trading card with a market price, by its key. */
    offers: Record<string, FoundVariant['offer']>;
    /** Whether it brought in cards that can go in a lot. */
    has_cards: boolean;
    /** The lots that are open. */
    lots: Lot[];
}

export default function Show({ trade_in: tradeIn, rates, locations, stock, offers, has_cards, lots }: Props) {
    const back = { href: '/admin/trade-ins', label: 'Trade-ins' };

    if (tradeIn && tradeIn.status !== 'offered') {
        return (
            <>
                <PageHeader ofStore={tradeIn.store_id} title={`Trade-in ${tradeIn.number}`} back={back} />
                <Decided
                    tradeIn={tradeIn}
                    location={locations.find((l) => l.id === tradeIn.location_id)}
                    lots={has_cards ? lots : null}
                />
            </>
        );
    }

    return (
        <>
            <PageHeader
                ofStore={tradeIn?.store_id ?? true}
                title={tradeIn ? `Offer ${tradeIn.number}` : 'New offer'}
                back={back}
            />
            {/* A saved offer starts over with what the server has... */}
            <OfferForm
                key={tradeIn?.id ?? 0}
                trade_in={tradeIn}
                rates={rates}
                locations={locations}
                stock={stock}
                offers={offers}
            />
        </>
    );
}

function OfferForm({ trade_in: tradeIn, rates, locations, stock, offers }: Omit<Props, 'has_cards' | 'lots'>) {
    const { money } = useMoney();
    const [person, setPerson] = useState<Person | null>(tradeIn?.customer ? personOf(tradeIn.customer) : null);
    const [key] = useState(newKey);
    const [onHand, setOnHand] = useState(stock);
    const [cards, setCards] = useState(offers);
    const form = useForm({
        key,
        customer_id: tradeIn?.customer_id ?? 0,
        location_id: tradeIn?.location_id ?? locations[0]?.id ?? 0,
        note: tradeIn?.note ?? '',
        items: tradeIn?.items ?? [],
    });
    const errors = form.errors as Record<string, string | undefined>;
    const { items } = form.data;

    const add = (item: Partial<TradeInItem>) =>
        form.setData('items', [
            ...items,
            {
                key: newKey(),
                variant_id: null,
                title: '',
                product_type: '',
                condition: '',
                quantity: 1,
                price: 0,
                cash: 0,
                credit: 0,
                ...item,
            },
        ]);

    const addVariant = (variant: FoundVariant) => {
        const at = items.findIndex((item) => item.variant_id === variant.id);

        // Scanning the same thing again means that there is one more...
        if (at >= 0) {
            form.setData(
                'items',
                items.map((item, index) => (index === at ? { ...item, quantity: item.quantity + 1 } : item)),
            );

            return;
        }

        const named = [...rates.types.map((rate) => rate.condition), ...conditions];
        const facts = {
            product_type: variant.product_type,
            condition: variant.variant.split(' / ').find((value) => named.includes(value)) ?? '',
            price: variant.price,
        };
        const itemKey = newKey();

        setOnHand({ ...onHand, [itemKey]: variant.on_hand });
        setCards({ ...cards, [itemKey]: variant.offer });
        add({
            key: itemKey,
            variant_id: variant.id,
            title: [variant.title, variant.variant].filter(Boolean).join(', '),
            ...facts,
            ...(variant.offer ?? suggest(rates, { ...facts, stock: variant.on_hand })),
        });
    };

    const submit = (event: FormEvent) => {
        event.preventDefault();

        if (tradeIn) {
            form.put(`/admin/trade-ins/${tradeIn.id}`, { preserveScroll: true, onSuccess: () => form.setDefaults() });
        } else {
            form.post('/admin/trade-ins');
        }
    };

    return (
        <form onSubmit={submit} className="grid items-start gap-6 lg:grid-cols-3">
            <div className="grid gap-6 lg:col-span-2">
                <Card>
                    <CardHeader>
                        <CardTitle>
                            <h2>Items</h2>
                        </CardTitle>
                    </CardHeader>
                    <CardContent className="grid gap-5">
                        <VariantFinder onChoose={addVariant} />
                        <Button type="button" variant="outline" size="sm" className="w-fit" onClick={() => add({})}>
                            Add something you don't sell yet
                        </Button>
                        {errors.items && (
                            <p role="alert" className="text-sm text-destructive">
                                {errors.items}
                            </p>
                        )}
                        <ul className="grid gap-5 divide-y [&>li:not(:last-child)]:pb-5">
                            {items.map((item, index) => (
                                <li key={item.key}>
                                    <ItemFields
                                        item={item}
                                        stock={onHand[item.key] ?? 0}
                                        card={cards[item.key] ?? null}
                                        rates={rates}
                                        errorOf={(field) => errors[`items.${index}.${field}`]}
                                        onChange={(next) => form.setData('items', items.with(index, next))}
                                        onRemove={() =>
                                            form.setData(
                                                'items',
                                                items.filter((each) => each !== item),
                                            )
                                        }
                                    />
                                </li>
                            ))}
                        </ul>
                    </CardContent>
                </Card>
            </div>
            <div className="grid gap-6">
                <Card>
                    <CardHeader>
                        <CardTitle>
                            <h2>Customer</h2>
                        </CardTitle>
                    </CardHeader>
                    <CardContent>
                        <CustomerField
                            person={person}
                            error={errors.customer_id}
                            onChoose={(chosen) => {
                                setPerson(chosen);
                                form.setData('customer_id', chosen?.id ?? 0);
                            }}
                        />
                    </CardContent>
                </Card>
                <Card>
                    <CardContent className="grid gap-4 text-sm">
                        <dl className="grid grid-cols-[1fr_auto] gap-2 tabular-nums">
                            <dt>In store credit</dt>
                            <dd className="text-right text-lg font-semibold">{money(worth(items, 'credit'))}</dd>
                            <dt className="text-muted-foreground">Or in cash</dt>
                            <dd className="text-right">{money(worth(items, 'cash'))}</dd>
                        </dl>
                        {locations.length > 1 && (
                            <SelectField
                                label="Where the items go"
                                value={String(form.data.location_id)}
                                error={errors.location_id}
                                options={locations.map((l) => [String(l.id), l.name])}
                                onChange={(id) => form.setData('location_id', Number(id))}
                            />
                        )}
                        <TextAreaField
                            label="Note for staff"
                            rows={2}
                            value={form.data.note}
                            error={errors.note}
                            onChange={(note) => form.setData('note', note)}
                        />
                        <Button
                            variant={tradeIn && !form.isDirty ? 'outline' : 'default'}
                            disabled={form.processing || (tradeIn !== null && !form.isDirty)}
                        >
                            Save offer
                        </Button>
                        {tradeIn &&
                            (form.isDirty ? (
                                <p className="text-muted-foreground">Save your changes before the customer decides.</p>
                            ) : (
                                <Decision tradeIn={tradeIn} />
                            ))}
                    </CardContent>
                </Card>
            </div>
            <datalist id="conditions">
                {conditions.map((condition) => (
                    <option key={condition} value={condition} />
                ))}
            </datalist>
        </form>
    );
}

interface ItemFieldsProps {
    item: TradeInItem;
    stock: number;
    card: FoundVariant['offer'];
    rates: Rates;
    errorOf: (field: string) => string | undefined;
    onChange: (item: TradeInItem) => void;
    onRemove: () => void;
}

function ItemFields({ item, stock, card, rates, errorOf, onChange, onRemove }: ItemFieldsProps) {
    const { currency } = useMoney();
    // The amounts are remembered as text while someone types, so a suggestion needs new fields...
    const [suggested, setSuggested] = useState(0);
    const set = (values: Partial<TradeInItem>) => onChange({ ...item, ...values });
    const priced = (values: Partial<TradeInItem>) => {
        const next = { ...item, ...values };

        // What a card is worth follows the market, not what the store asks for it...
        if (card) {
            onChange(next);

            return;
        }

        onChange({ ...next, ...suggest(rates, { ...next, stock }) });
        setSuggested(suggested + 1);
    };
    const name = item.title || 'this item';

    return (
        <div className="grid gap-3">
            <div className="flex items-start gap-3">
                {item.variant_id ? (
                    <p className="flex-1 text-sm">
                        <span className="font-medium">{item.title}</span>
                        <span className="block text-muted-foreground">
                            {stock} on hand
                            {card &&
                                (card.cash + card.credit === 0
                                    ? ". By your rules for singles, you don't buy it."
                                    : ', priced by your rules for singles')}
                        </span>
                    </p>
                ) : (
                    <div className="grid flex-1 gap-3 sm:grid-cols-3">
                        <TextField
                            label="What is it?"
                            required
                            maxLength={200}
                            value={item.title}
                            error={errorOf('title')}
                            onChange={(title) => set({ title })}
                        />
                        <TextField
                            label="Product type"
                            list="product-types"
                            maxLength={200}
                            value={item.product_type}
                            onChange={(type) => priced({ product_type: type })}
                        />
                        <TextField
                            label="Condition"
                            list="conditions"
                            maxLength={200}
                            value={item.condition}
                            onChange={(condition) => priced({ condition })}
                        />
                        <datalist id="product-types">
                            {[...new Set(rates.types.map((rate) => rate.product_type))].filter(Boolean).map((type) => (
                                <option key={type} value={type} />
                            ))}
                        </datalist>
                    </div>
                )}
                <Button type="button" variant="ghost" size="icon-sm" aria-label={`Remove ${name}`} onClick={onRemove}>
                    <Trash2 aria-hidden />
                </Button>
            </div>
            <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                <TextField
                    label="Quantity"
                    type="number"
                    min={1}
                    required
                    value={String(item.quantity)}
                    error={errorOf('quantity')}
                    onChange={(quantity) => set({ quantity: Number(quantity) })}
                />
                <MoneyField
                    label="Sells for"
                    currency={currency}
                    value={item.price}
                    error={errorOf('price')}
                    onChange={(price) => priced({ price })}
                />
                <MoneyField
                    key={`credit-${suggested}`}
                    label="Credit"
                    currency={currency}
                    value={item.credit}
                    onChange={(credit) => set({ credit })}
                />
                <MoneyField
                    key={`cash-${suggested}`}
                    label="Cash"
                    currency={currency}
                    value={item.cash}
                    onChange={(cash) => set({ cash })}
                />
            </div>
        </div>
    );
}

function Decision({ tradeIn }: { tradeIn: TradeIn }) {
    const { money } = useMoney();
    const [refused, setRefused] = useState('');
    const amounts = { credit: worth(tradeIn.items, 'credit'), cash: worth(tradeIn.items, 'cash') };
    const path = `/admin/trade-ins/${tradeIn.id}/decision`;

    const accept = (payout: string) =>
        router.post(path, { payout }, { onError: (errors) => setRefused(Object.values(errors).join(' ')) });

    return (
        <div className="grid gap-2 border-t pt-4">
            <p className="font-medium">What does the customer say?</p>
            {refused && (
                <p role="alert" className="text-destructive">
                    {refused}
                </p>
            )}
            <Pay label="Pay in store credit" amount={money(amounts.credit)} onPay={() => accept('credit')} main />
            <Pay label="Pay in cash" amount={money(amounts.cash)} onPay={() => accept('cash')} />
            <Pay label="Pay by check" amount={money(amounts.cash)} onPay={() => accept('check')} />
            <Confirm
                label="They declined"
                question="Close this offer without buying anything?"
                method="post"
                href={path}
            />
        </div>
    );
}

function Pay({ label, amount, main, onPay }: { label: string; amount: string; main?: boolean; onPay: () => void }) {
    return (
        <EditDialog
            title={`${label}: ${amount}`}
            trigger={
                <Button type="button" variant={main ? 'default' : 'outline'}>
                    {label}
                </Button>
            }
        >
            {(close) => (
                <div className="grid gap-4 text-sm">
                    <p>The items go into stock. This can't be undone.</p>
                    <Button
                        type="button"
                        className="w-fit"
                        onClick={() => {
                            close();
                            onPay();
                        }}
                    >
                        {label}
                    </Button>
                </div>
            )}
        </EditDialog>
    );
}

interface DecidedProps {
    tradeIn: TradeIn;
    location?: Location;
    /** Null when it has no cards to put in one. */
    lots: Lot[] | null;
}

function Decided({ tradeIn, location, lots }: DecidedProps) {
    const { money } = useMoney();
    const { desks } = usePage().props;
    const can = useCan();
    const paid = tradeIn.payout === 'credit' ? 'credit' : 'cash';
    const accepted = tradeIn.status === 'accepted';
    const ways = { credit: 'in store credit', cash: 'in cash', check: 'by check', '': '' };

    return (
        <>
            <p className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
                <Status value={statuses[tradeIn.status]} />
                {[
                    accepted && `Paid ${money(tradeIn.total, tradeIn.currency)} ${ways[tradeIn.payout]}`,
                    formatDate(tradeIn.decided_at),
                    tradeIn.user && `offered by ${tradeIn.user.name}`,
                    location?.name,
                ]
                    .filter(Boolean)
                    .join(', ')}
            </p>
            <div className="grid items-start gap-6 lg:grid-cols-3">
                <Card className="lg:col-span-2">
                    <CardContent>
                        <ul className="divide-y text-sm">
                            {tradeIn.items.map((item) => (
                                <li key={item.key} className="flex justify-between gap-4 py-3 first:pt-0 last:pb-0">
                                    <div>
                                        {item.variant && can('products.view') ? (
                                            <Link
                                                href={`/admin/products/${item.variant.product_id}`}
                                                className="font-medium underline-offset-4 hover:underline"
                                            >
                                                {item.title}
                                            </Link>
                                        ) : (
                                            <p className="font-medium">{item.title}</p>
                                        )}
                                        <p className="text-muted-foreground">
                                            {[
                                                item.condition,
                                                `sells for ${money(item.price, tradeIn.currency)}`,
                                                accepted &&
                                                    item.variant?.product?.status === 'draft' &&
                                                    'a draft until you publish it',
                                            ]
                                                .filter(Boolean)
                                                .join(', ')}
                                        </p>
                                    </div>
                                    <p className="text-right tabular-nums">
                                        {money(item[paid], tradeIn.currency)} × {item.quantity}
                                    </p>
                                </li>
                            ))}
                        </ul>
                    </CardContent>
                </Card>
                <Card>
                    <CardContent className="grid gap-4 text-sm">
                        {tradeIn.customer && <CustomerField person={personOf(tradeIn.customer)} />}
                        {tradeIn.customer && can('customers.view') && (
                            <Link href={`/admin/customers/${tradeIn.customer.id}`} className="w-fit underline">
                                Open customer
                            </Link>
                        )}
                        {tradeIn.lot && desks?.includes('singles') && (
                            <Link href={`/admin/singles/lots/${tradeIn.lot.id}`} className="w-fit underline">
                                Cards are in the lot {tradeIn.lot.name}
                            </Link>
                        )}
                        {lots && <PutInLot tradeIn={tradeIn} lots={lots} />}
                        {tradeIn.note && <p className="break-words whitespace-pre-line">{tradeIn.note}</p>}
                    </CardContent>
                </Card>
            </div>
        </>
    );
}

function PutInLot({ tradeIn, lots }: { tradeIn: TradeIn; lots: Lot[] }) {
    const form = useForm({ lot_id: 0 });

    return (
        <form
            onSubmit={(event) => {
                event.preventDefault();
                form.post(`/admin/trade-ins/${tradeIn.id}/lot`);
            }}
            className="grid gap-3 border-t pt-4"
        >
            <SelectField
                label="Put the cards in a lot"
                help="What you paid for them is added to its cost."
                value={String(form.data.lot_id)}
                error={form.errors.lot_id}
                options={[['0', 'A new lot'], ...lots.map((lot): [string, string] => [String(lot.id), lot.name])]}
                onChange={(id) => form.setData('lot_id', Number(id))}
            />
            <Button variant="outline" className="w-fit" disabled={form.processing}>
                Put in lot
            </Button>
        </form>
    );
}
