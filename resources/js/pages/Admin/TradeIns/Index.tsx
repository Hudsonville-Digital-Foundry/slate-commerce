import { Link, useForm } from '@inertiajs/react';
import { HandCoins, SearchX } from 'lucide-react';
import type { FormEvent } from 'react';

import { Confirm, EditDialog, Empty, PageHeader, Pager, Search, Status } from '@/components/admin';
import { MoneyField, Select, TextField } from '@/components/field';
import { personOf } from '@/components/lookups';
import { StoreFilter } from '@/components/stores';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useCan } from '@/lib/access';
import { formatDate, useMoney } from '@/lib/money';
import { conditions, type Rate, type Rates, statuses, type TradeIn, worth } from '@/lib/trade-ins';
import type { Paginated } from '@/types';

interface Props {
    trade_ins: Paginated<TradeIn>;
    filters: { search: string; status: string; store_id: number };
    rates: Rates;
}

export default function Index({ trade_ins: tradeIns, filters, rates }: Props) {
    const { money } = useMoney();
    const can = useCan();
    const manages = can('tradeins.manage');
    const filtered = Object.values(filters).some(Boolean);

    return (
        <>
            <PageHeader title="Trade-ins" description="What customers sell to you, for money or store credit.">
                {can('tradeins.take') && (
                    <Button asChild>
                        <Link href="/admin/trade-ins/create">New offer</Link>
                    </Button>
                )}
            </PageHeader>
            <Search path="/admin/trade-ins" placeholder="Number, customer or item" filters={filters}>
                <StoreFilter value={filters.store_id} />
                <Select
                    name="status"
                    aria-label="Status"
                    defaultValue={filters.status}
                    options={[
                        ['', 'Any status'],
                        ['offered', 'Waiting for an answer'],
                        ['accepted', 'Accepted'],
                        ['declined', 'Declined'],
                    ]}
                />
            </Search>
            {tradeIns.data.length === 0 ? (
                <Empty
                    icon={filtered ? SearchX : HandCoins}
                    title={filtered ? 'No trade-ins match' : 'No trade-ins yet'}
                >
                    {filtered
                        ? 'Try another search, or clear the filters.'
                        : 'Make an offer for what a customer brings. When they accept, it goes into stock and they get paid.'}
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Trade-in</TableHead>
                                    <TableHead>Customer</TableHead>
                                    <TableHead>Items</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead className="text-right">Paid</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {tradeIns.data.map((tradeIn) => (
                                    <TableRow key={tradeIn.id}>
                                        <TableCell>
                                            <Link
                                                href={`/admin/trade-ins/${tradeIn.id}`}
                                                className="font-medium underline-offset-4 hover:underline"
                                            >
                                                {tradeIn.number}
                                            </Link>
                                            <p className="text-xs text-muted-foreground">
                                                {formatDate(tradeIn.created_at)}
                                            </p>
                                        </TableCell>
                                        <TableCell>
                                            {tradeIn.customer &&
                                                (personOf(tradeIn.customer).name || tradeIn.customer.email)}
                                        </TableCell>
                                        <TableCell className="max-w-72 truncate">
                                            {tradeIn.items.map((item) => item.title).join(', ')}
                                        </TableCell>
                                        <TableCell>
                                            <Status value={statuses[tradeIn.status]} />
                                        </TableCell>
                                        <TableCell className="text-right tabular-nums">
                                            {tradeIn.status === 'accepted'
                                                ? `${money(tradeIn.total, tradeIn.currency)} ${tradeIn.payout}`
                                                : tradeIn.status === 'offered' &&
                                                  `Up to ${money(worth(tradeIn.items, 'credit'), tradeIn.currency)}`}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={tradeIns} />
            {manages && <RatesCard rates={rates} />}
        </>
    );
}

/** Which items a rate is for, in words. */
const describe = (rate: RateValues, money: (amount: number) => string) =>
    [
        rate.product_type,
        rate.condition,
        rate.minimum_price > 0 && `${money(rate.minimum_price)} or more`,
        rate.minimum_stock > 0 && `${rate.minimum_stock} or more in stock`,
    ]
        .filter(Boolean)
        .join(', ');

const percent = (ppm: number) => `${ppm / 10_000}%`;

function RatesCard({ rates }: { rates: Rates }) {
    const { money } = useMoney();

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>What you pay</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4 text-sm">
                <p className="text-muted-foreground">
                    A part of the price that you sell for. When several rates fit an item, the one that says most about
                    it counts. An offer starts with these amounts, and you can change them for each item. The usual rate
                    is in the settings of the Trade-ins module.
                </p>
                <Table>
                    <TableHeader>
                        <TableRow>
                            <TableHead>For</TableHead>
                            <TableHead className="text-right">Cash or check</TableHead>
                            <TableHead className="text-right">Store credit</TableHead>
                            <TableHead>
                                <span className="sr-only">Actions</span>
                            </TableHead>
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {rates.types.map((rate) => (
                            <TableRow key={rate.id}>
                                <TableCell className="font-medium">{describe(rate, money)}</TableCell>
                                <TableCell className="text-right">{percent(rate.cash_ppm)}</TableCell>
                                <TableCell className="text-right">{percent(rate.credit_ppm)}</TableCell>
                                <TableCell className="text-right">
                                    <RateDialog trigger="Edit" rate={rate} />
                                    <Confirm
                                        label="Delete"
                                        question={`Delete the rate for ${describe(rate, money)}?`}
                                        href={`/admin/trade-in-rates/${rate.id}`}
                                    />
                                </TableCell>
                            </TableRow>
                        ))}
                        <TableRow>
                            <TableCell>Everything else</TableCell>
                            <TableCell className="text-right">{percent(rates.cash_ppm)}</TableCell>
                            <TableCell className="text-right">{percent(rates.credit_ppm)}</TableCell>
                            <TableCell />
                        </TableRow>
                    </TableBody>
                </Table>
                <RateDialog
                    trigger="Add a rate"
                    rate={{
                        product_type: '',
                        condition: '',
                        minimum_price: 0,
                        minimum_stock: 0,
                        cash_ppm: rates.cash_ppm,
                        credit_ppm: rates.credit_ppm,
                    }}
                />
            </CardContent>
        </Card>
    );
}

type RateValues = Omit<Rate, 'id'>;

function RateDialog({ trigger, rate }: { trigger: string; rate: RateValues }) {
    return (
        <EditDialog
            title={trigger === 'Edit' ? 'Change rate' : trigger}
            trigger={
                trigger === 'Edit' ? (
                    <Button variant="ghost" size="sm">
                        {trigger}
                    </Button>
                ) : (
                    <Button variant="outline" size="sm" className="w-fit">
                        {trigger}
                    </Button>
                )
            }
        >
            {(close) => <RateForm rate={rate} close={close} />}
        </EditDialog>
    );
}

function RateForm({ rate, close }: { rate: RateValues; close: () => void }) {
    const { currency, money } = useMoney();
    const known = 'id' in rate;
    const form = useForm({
        product_type: rate.product_type,
        condition: rate.condition,
        minimum_price: rate.minimum_price,
        minimum_stock: String(rate.minimum_stock || ''),
        cash_ppm: String(rate.cash_ppm / 10_000),
        credit_ppm: String(rate.credit_ppm / 10_000),
    });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            minimum_stock: Number(data.minimum_stock),
            cash_ppm: Math.round(Number(data.cash_ppm) * 10_000),
            credit_ppm: Math.round(Number(data.credit_ppm) * 10_000),
        }));
        form.post('/admin/trade-in-rates', { preserveScroll: true, onSuccess: close });
    };

    const field = (key: 'cash_ppm' | 'credit_ppm', label: string) => (
        <TextField
            label={label}
            type="number"
            min={0}
            max={100}
            step="any"
            required
            value={form.data[key]}
            error={form.errors[key]}
            onChange={(value) => form.setData(key, value)}
        />
    );

    return (
        <form onSubmit={submit} className="grid gap-4">
            {known ? (
                <p className="text-sm font-medium">{describe(rate, money)}</p>
            ) : (
                <>
                    <p className="text-sm text-muted-foreground">Leave empty what doesn't matter.</p>
                    <TextField
                        label="Product type"
                        help="The same as on your products, such as Consoles."
                        value={form.data.product_type}
                        error={form.errors.product_type}
                        onChange={(value) => form.setData('product_type', value)}
                    />
                    <TextField
                        label="Condition"
                        list="rate-conditions"
                        value={form.data.condition}
                        error={form.errors.condition}
                        onChange={(value) => form.setData('condition', value)}
                    />
                    <datalist id="rate-conditions">
                        {conditions.map((condition) => (
                            <option key={condition} value={condition} />
                        ))}
                    </datalist>
                    <MoneyField
                        label="Sells for at least"
                        currency={currency}
                        value={form.data.minimum_price}
                        error={form.errors.minimum_price}
                        onChange={(value) => form.setData('minimum_price', value)}
                    />
                    <TextField
                        label="You already have at least"
                        type="number"
                        min={0}
                        value={form.data.minimum_stock}
                        error={form.errors.minimum_stock}
                        onChange={(value) => form.setData('minimum_stock', value)}
                    />
                </>
            )}
            {field('cash_ppm', 'Cash or check, in percent')}
            {field('credit_ppm', 'Store credit, in percent')}
            <Button disabled={form.processing} className="w-fit">
                Save
            </Button>
        </form>
    );
}
