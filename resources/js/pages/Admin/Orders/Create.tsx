import { Link, useForm, useHttp, usePage } from '@inertiajs/react';
import { SearchX, X } from 'lucide-react';
import { type FormEvent, useEffect, useState } from 'react';

import { AddressFields, emptyAddress, type Regions } from '@/components/address';
import { Empty, PageHeader, Search } from '@/components/admin';
import type { Quote } from '@/components/checkout';
import { MoneyField, SelectField, TextAreaField, TextField } from '@/components/field';
import { Contents } from '@/components/properties';
import { useStoreName } from '@/components/stores';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { useMoney } from '@/lib/money';
import type { Lot, LotTotals } from '@/lib/singles';
import type { Company } from '@/lib/wholesale';
import type { Address, Customer } from '@/types';

import { Line } from './Show';

type Buyer = Customer & { company?: Company | null };

interface Props {
    search: string;
    customers: Buyer[];
    regions: Regions;
    /** Missing until staff choose who the order is for. */
    customer?: Buyer;
    /** The lot of singles that is sold with this order, when there is one. */
    lot?: Lot;
    lot_totals?: LotTotals;
}

interface Choice {
    id: number;
    title: string;
    variant: string;
    sku: string;
    /** Null when the stock isn't counted. */
    available: number | null;
    made_to_order: boolean;
}

interface EntryLine {
    variant_id: number;
    quantity: number;
    /** Null for the customer's own price. */
    unit_price: number | null;
}

export default function Create({ search, customers, regions, customer, lot, lot_totals: totals }: Props) {
    if (customer) {
        return (
            <Entry key={customer.id} customer={customer} regions={regions} sold={lot && totals && { lot, totals }} />
        );
    }

    return (
        <>
            <PageHeader
                title={lot ? `Sell ${lot.name}` : 'Enter an order'}
                description={lot ? 'Who is it for?' : 'Who is it for? Their prices depend on it.'}
                back={
                    lot
                        ? { href: `/admin/singles/lots/${lot.id}`, label: lot.name }
                        : { href: '/admin/orders', label: 'Orders' }
                }
            />
            <Search path="/admin/orders/create" placeholder="Business, name, or email" filters={{ search }}>
                {lot && <input type="hidden" name="lot" value={lot.id} />}
            </Search>
            {customers.length > 0 ? (
                <Card>
                    <CardContent>
                        <ul className="divide-y text-sm">
                            {customers.map((each) => (
                                <li key={each.id}>
                                    <Link
                                        href={`/admin/orders/create?customer=${each.id}${lot ? `&lot=${lot.id}` : ''}`}
                                        className="flex flex-wrap justify-between gap-x-4 rounded px-2 py-3 hover:bg-muted/50"
                                    >
                                        <span className="font-medium">{each.company?.name ?? nameOf(each)}</span>
                                        <span className="break-all text-muted-foreground">
                                            {each.company && nameOf(each) !== each.email && `${nameOf(each)}, `}
                                            {each.email}
                                        </span>
                                    </Link>
                                </li>
                            ))}
                        </ul>
                    </CardContent>
                </Card>
            ) : (
                <Empty icon={SearchX} title="Nobody found">
                    To enter an order for a new business, add it under Wholesale first, with the person who orders.
                </Empty>
            )}
        </>
    );
}

function nameOf({ first_name: first, last_name: last, email }: Customer) {
    return `${first} ${last}`.trim() || (email ?? '');
}

interface EntryProps {
    customer: Buyer;
    regions: Regions;
    sold?: { lot: Lot; totals: LotTotals };
}

function Entry({ customer, regions, sold }: EntryProps) {
    const { money, currency } = useMoney();
    const tax = (quote: Quote) =>
        quote.tax_pending || country.length !== 2 ? 'Needs the address' : money(quote.tax_total);
    const { store } = usePage().props;
    const storeName = useStoreName()(sold?.lot.store_id ?? store.id);
    const { company } = customer;
    const addresses = customer.addresses
        .toSorted((a, b) => Number(b.is_default) - Number(a.is_default))
        .map(({ id: _id, is_default: _default, ...address }): Address => address);
    const [choices, setChoices] = useState<Record<number, Choice>>({});
    const [quote, setQuote] = useState<Quote | null>(null);
    const [problem, setProblem] = useState('');
    const pricing = useHttp<Record<string, never>, Quote>({});
    const form = useForm({
        customer_id: customer.id,
        lines: [] as EntryLine[],
        address: addresses[0] ?? {
            ...emptyAddress,
            first_name: customer.first_name,
            last_name: customer.last_name,
            company: company?.name ?? '',
        },
        price: sold?.totals.price ?? 0,
        shipping_total: 0,
        po_number: '',
        note: '',
    });
    const { data } = form;
    const errors = form.errors as Record<string, string | undefined>;
    const { country, region, postal_code: postalCode, city, address1 } = data.address;
    const lines = JSON.stringify(data.lines);
    const lotPath = `/admin/singles/lots/${sold?.lot.id}`;
    const days = company?.payment_days ?? 0;

    // The server prices everything, just like at the checkout...
    useEffect(() => {
        if (!sold && data.lines.length === 0) {
            setQuote(null);
            setProblem('');

            return;
        }

        let current = true;
        const timer = setTimeout(() => {
            pricing.transform(() => ({
                customer_id: customer.id,
                ...(sold ? { price: data.price } : { lines: data.lines }),
                shipping_total: data.shipping_total,
                address: { country, region, postal_code: postalCode, city, address1 },
            }));
            void pricing.post(sold ? `${lotPath}/order-quotes` : '/admin/orders/quotes', {
                headers: { 'X-Store': String(store.id) },
                onSuccess: (next) => {
                    if (current) {
                        setQuote(next);
                        setProblem('');
                    }
                },
                onError: (refused) => {
                    if (current) {
                        setQuote(null);
                        setProblem(Object.values(refused).join(' '));
                    }
                },
            });
        }, 400);

        return () => {
            current = false;
            clearTimeout(timer);
        };
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [lines, data.price, data.shipping_total, country, region, postalCode, city, address1]);

    const change = (index: number, values: Partial<EntryLine>) =>
        form.setData(
            'lines',
            data.lines.map((line, i) => (i === index ? { ...line, ...values } : line)),
        );

    const add = (choice: Choice) => {
        setChoices({ ...choices, [choice.id]: choice });

        if (!data.lines.some((line) => line.variant_id === choice.id)) {
            form.setData('lines', [...data.lines, { variant_id: choice.id, quantity: 1, unit_price: null }]);
        }
    };

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform(({ lines: entered, price, ...rest }) =>
            sold ? { ...rest, price } : { ...rest, lines: entered },
        );
        form.post(sold ? `${lotPath}/order` : '/admin/orders');
    };

    const problemOf = (index: number) => {
        const own = `lines.${index}.`;
        const refused = Object.entries(errors).find(([key]) => key.startsWith(own))?.[1];

        return refused ?? quote?.problems.find(({ field }) => field.startsWith(own))?.message;
    };
    const general = [
        problem,
        errors.lines,
        errors.lot,
        errors.customer_id,
        ...(quote?.problems.filter(({ field }) => !field.startsWith('lines.')).map(({ message }) => message) ?? []),
    ].filter(Boolean);

    return (
        <>
            <PageHeader
                title={`Order for ${company?.name ?? nameOf(customer)}`}
                description={[
                    customer.email,
                    days > 0 ? `pays within ${days} days` : 'gets a link to pay',
                    company?.tax_exempt && 'no sales tax',
                    storeName && `from ${storeName}`,
                ]
                    .filter(Boolean)
                    .join(', ')}
                back={{
                    href: `/admin/orders/create${sold ? `?lot=${sold.lot.id}` : ''}`,
                    label: 'Choose someone else',
                }}
            />
            <form onSubmit={submit} className="grid items-start gap-6 lg:grid-cols-3">
                <div className="grid gap-6 lg:col-span-2">
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>{sold ? sold.lot.name : 'Items'}</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-4 text-sm">
                            {sold && (
                                <>
                                    <p>
                                        {sold.totals.cards === 1
                                            ? '1 card'
                                            : `${sold.totals.cards.toLocaleString()} cards`}
                                        , worth {money(sold.totals.value)}. Every card is on the order, and the price is
                                        spread over them by what they're worth.
                                    </p>
                                    <MoneyField
                                        label="Price of the lot"
                                        help="Before delivery and tax."
                                        currency={currency}
                                        value={data.price}
                                        error={errors.price}
                                        onChange={(price) => form.setData('price', price)}
                                    />
                                </>
                            )}
                            {data.lines.length > 0 && (
                                <ul className="divide-y">
                                    {data.lines.map((line, index) => {
                                        const choice = choices[line.variant_id];
                                        const priced = quote?.lines.find((l) => l.variant_id === line.variant_id);

                                        return (
                                            <li key={line.variant_id} className="grid gap-3 py-4 first:pt-0">
                                                <div className="flex items-start justify-between gap-3">
                                                    <div>
                                                        <p className="font-medium">{choice?.title}</p>
                                                        <p className="text-muted-foreground">{detailsOf(choice)}</p>
                                                        <Contents of={priced?.bundle} quantity={line.quantity} />
                                                    </div>
                                                    <Button
                                                        type="button"
                                                        variant="ghost"
                                                        size="icon"
                                                        aria-label={`Remove ${choice?.title}`}
                                                        onClick={() =>
                                                            form.setData(
                                                                'lines',
                                                                data.lines.filter((_, i) => i !== index),
                                                            )
                                                        }
                                                    >
                                                        <X aria-hidden />
                                                    </Button>
                                                </div>
                                                <div className="grid items-start gap-3 sm:grid-cols-3">
                                                    <TextField
                                                        label="Quantity"
                                                        type="number"
                                                        min={1}
                                                        required
                                                        value={line.quantity ? String(line.quantity) : ''}
                                                        error={problemOf(index)}
                                                        onChange={(value) =>
                                                            change(index, { quantity: Math.round(Number(value)) })
                                                        }
                                                    />
                                                    <MoneyField
                                                        label="Agreed price"
                                                        help="Leave it empty for their own price."
                                                        currency={currency}
                                                        optional
                                                        value={line.unit_price}
                                                        onChange={(price) => change(index, { unit_price: price })}
                                                    />
                                                    {priced && (
                                                        <p className="tabular-nums sm:pt-8 sm:text-right">
                                                            {money(priced.price)} each,{' '}
                                                            {money(priced.price * priced.quantity)}
                                                        </p>
                                                    )}
                                                </div>
                                            </li>
                                        );
                                    })}
                                </ul>
                            )}
                            {!sold && <VariantPicker onChoose={add} />}
                        </CardContent>
                    </Card>
                    <Card>
                        <CardContent className="grid gap-6">
                            {addresses.length > 1 && (
                                <SelectField
                                    label="Known addresses"
                                    value={String(
                                        addresses.findIndex((a) => JSON.stringify(a) === JSON.stringify(data.address)),
                                    )}
                                    options={[
                                        ...addresses.map((address, index): [string, string] => [
                                            String(index),
                                            [address.address1, address.city, address.region].filter(Boolean).join(', '),
                                        ]),
                                        ['-1', 'Another address'],
                                    ]}
                                    onChange={(index) =>
                                        form.setData(
                                            'address',
                                            addresses[Number(index)] ?? { ...emptyAddress, country },
                                        )
                                    }
                                />
                            )}
                            <AddressFields
                                kind="shipping"
                                legend="Address"
                                address={data.address}
                                countries={[]}
                                regions={regions}
                                errorOf={(key) => errors[`address.${key}`]}
                                onChange={(address) => form.setData('address', address)}
                            />
                        </CardContent>
                    </Card>
                </div>
                <Card>
                    <CardContent className="grid gap-4 text-sm">
                        <MoneyField
                            label="Delivery"
                            help={
                                quote?.taxes_included
                                    ? 'What you charge for it, with any tax included.'
                                    : 'What you charge for it. Tax is added when it applies.'
                            }
                            currency={currency}
                            value={data.shipping_total}
                            error={errors.shipping_total}
                            onChange={(amount) => form.setData('shipping_total', amount)}
                        />
                        <TextField
                            label="PO number"
                            help="What the customer calls this order."
                            maxLength={100}
                            value={data.po_number}
                            error={errors.po_number}
                            onChange={(number) => form.setData('po_number', number)}
                        />
                        <TextAreaField
                            label="Note for staff"
                            rows={3}
                            value={data.note}
                            error={errors.note}
                            onChange={(note) => form.setData('note', note)}
                        />
                        {quote && (
                            <dl className="grid grid-cols-[1fr_auto] gap-2 border-t pt-4 tabular-nums">
                                <Line label="Subtotal" value={money(quote.subtotal)} />
                                <Line label="Delivery" value={money(quote.shipping_total)} />
                                {!quote.taxes_included && <Line label="Tax" value={tax(quote)} />}
                                <Line label="Total" value={money(quote.total)} strong />
                                {quote.taxes_included && <Line label="Tax included in the total" value={tax(quote)} />}
                            </dl>
                        )}
                        {general.map((message) => (
                            <p key={message} role="alert" className="text-destructive">
                                {message}
                            </p>
                        ))}
                        <Button disabled={form.processing || !quote || pricing.processing}>Place order</Button>
                        <p className="text-muted-foreground">
                            {days > 0
                                ? `${customer.email} gets an email with the order. They have ${days} days to pay.`
                                : `${customer.email} gets an email with a link to pay. Send the order after they have paid.`}
                        </p>
                    </CardContent>
                </Card>
            </form>
        </>
    );
}

function detailsOf(choice?: Choice) {
    if (!choice) {
        return '';
    }

    return [choice.variant, choice.sku, stockOf(choice)].filter(Boolean).join(', ');
}

function stockOf({ available, made_to_order }: Choice) {
    if (made_to_order) {
        return available ? `${available} in stock, then made to order` : 'made to order';
    }

    return available !== null && `${available} left`;
}

function VariantPicker({ onChoose }: { onChoose: (choice: Choice) => void }) {
    const [search, setSearch] = useState('');
    const [found, setFound] = useState<Choice[] | null>(null);
    const http = useHttp<Record<string, never>, Choice[]>({});

    const find = () =>
        void http.get(`/admin/orders/variants?${new URLSearchParams({ search })}`, { onSuccess: setFound });

    return (
        <div className="grid gap-2">
            <div className="flex gap-2">
                <Input
                    type="search"
                    aria-label="Find a product to add"
                    placeholder="Product name or SKU"
                    value={search}
                    onChange={(event) => setSearch(event.target.value)}
                    onKeyDown={(event) => {
                        // Enter would otherwise place the order...
                        if (event.key === 'Enter') {
                            event.preventDefault();
                            find();
                        }
                    }}
                />
                <Button type="button" variant="outline" disabled={http.processing} onClick={find}>
                    Find
                </Button>
            </div>
            {found && (
                <ul className="grid max-h-64 overflow-y-auto rounded-md border">
                    {found.length === 0 && <li className="p-3 text-muted-foreground">No product has this name.</li>}
                    {found.map((choice) => (
                        <li key={choice.id}>
                            <button
                                type="button"
                                className="flex w-full flex-wrap justify-between gap-x-4 p-2 text-left outline-none hover:bg-muted/50 focus-visible:bg-muted"
                                onClick={() => onChoose(choice)}
                            >
                                <span className="font-medium">{choice.title}</span>
                                <span className="text-muted-foreground">{detailsOf(choice)}</span>
                            </button>
                        </li>
                    ))}
                </ul>
            )}
        </div>
    );
}
