import { router, useForm, useHttp, usePage } from '@inertiajs/react';
import { Printer } from 'lucide-react';
import { type FormEvent, useState } from 'react';

import { Confirm, Notice } from '@/components/admin';
import { Select, SelectField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useCan } from '@/lib/access';
import { formatDate, useMoney } from '@/lib/money';
import { fromGrams, usePreferredWeightUnit, type WeightUnit, weightUnits } from '@/lib/units';
import type { Address, Box, Order, OrderItem, ShippingLabel } from '@/types';

export interface PackingDesk {
    /** Whether a module that sells labels is on. */
    sells: boolean;
    locations: { id: number; name: string; address: Address }[];
    boxes: Box[];
}

interface Rate {
    provider: string;
    ref: string;
    carrier: string;
    service: string;
    amount: number;
    currency: string;
    days: number;
    test: boolean;
}

interface Quote {
    id: string;
    rates: Rate[];
    problems: string[];
}

interface FormProps {
    order: Order;
    desk: PackingDesk;
    left: (item: OrderItem) => number;
    close: () => void;
}

const boxKey = 'slate:box';
const ownSize = '';

/** Asks for the parcel first, and then offers what the carriers charge for it. */
export function LabelForm({ order, desk, left, close }: FormProps) {
    const [quote, setQuote] = useState<Quote | null>(null);
    const [preferred, prefer] = usePreferredWeightUnit();
    const lastBox = globalThis.localStorage?.getItem(boxKey) ?? '';
    const [box, setBox] = useState<Box | undefined>(desk.boxes.find((b) => String(b.id) === lastBox) ?? desk.boxes[0]);
    // Until someone weighs the parcel, its weight follows from what is in it...
    const [weighed, setWeighed] = useState<string | null>(null);
    const [size, setSize] = useState({ length: '', width: '', height: '', unit: preferred === 'kg' ? 'cm' : 'in' });
    const [unit, setUnit] = useState<WeightUnit>(preferred === 'lb' ? 'oz' : preferred);
    const [quantities, setQuantities] = useState<Record<string, number>>(() =>
        Object.fromEntries(order.items.map((item) => [item.id, item.requires_shipping ? left(item) : 0])),
    );
    const [location, setLocation] = useState(String(desk.locations[0]?.id ?? ''));
    const http = useHttp<Record<string, never>, Quote>({});
    const errors = http.errors as Record<string, string | undefined>;

    const inside = order.items.filter((item) => (quantities[item.id] ?? 0) > 0);
    const unweighed = inside.some((item) => item.weight_grams === 0);
    const estimate = unweighed
        ? ''
        : fromGrams(
              inside.reduce((sum, item) => sum + item.weight_grams * quantities[item.id], box?.weight_grams ?? 0),
              unit,
          );
    const weight = weighed ?? (Number(estimate) > 0 ? estimate : '');
    const change = () => setQuote(null);

    const ask = (event: FormEvent) => {
        event.preventDefault();
        const { length, width, height, unit: sizeUnit } = box ?? size;

        http.transform(() => ({
            location_id: Number(location),
            length: Number(length),
            width: Number(width),
            height: Number(height),
            unit: sizeUnit,
            weight: Number(weight),
            weight_unit: unit,
            quantities,
        }));
        void http.post(`/admin/orders/${order.id}/label-quotes`, { onSuccess: setQuote });
    };

    if (desk.locations.length === 0) {
        return (
            <Notice>
                Slate needs to know where parcels leave from. Add an address to a location under Settings, then
                Locations.
            </Notice>
        );
    }

    if (quote) {
        return <Rates order={order} quote={quote} back={change} close={close} />;
    }

    return (
        <form onSubmit={ask} className="grid gap-4">
            {order.items
                .filter((item) => left(item) > 0)
                .map((item) => (
                    <TextField
                        key={item.id}
                        type="number"
                        min={0}
                        max={left(item)}
                        label={[item.title, item.variant_title].filter(Boolean).join(', ')}
                        help={`Up to ${left(item)}`}
                        value={String(quantities[item.id] ?? 0)}
                        onChange={(value) => setQuantities({ ...quantities, [item.id]: Number(value) })}
                    />
                ))}
            <Problem message={errors.quantities} />
            {desk.locations.length > 1 && (
                <SelectField
                    label="Send from"
                    value={location}
                    options={desk.locations.map((l): [string, string] => [String(l.id), l.name])}
                    onChange={setLocation}
                />
            )}
            <Problem message={errors.location_id} />
            {desk.boxes.length > 0 && (
                <SelectField
                    label="Box"
                    value={String(box?.id ?? ownSize)}
                    options={[
                        ...desk.boxes.map((b): [string, string] => [String(b.id), `${b.name} (${sizeOf(b)})`]),
                        [ownSize, 'Another size'],
                    ]}
                    onChange={(id) => {
                        setBox(desk.boxes.find((b) => String(b.id) === id));
                        localStorage.setItem(boxKey, id);
                    }}
                />
            )}
            {!box && (
                <div className="grid grid-cols-[1fr_1fr_1fr_auto] items-end gap-2">
                    {(['length', 'width', 'height'] as const).map((side) => (
                        <TextField
                            key={side}
                            type="number"
                            min={0.01}
                            step="any"
                            required
                            label={side.charAt(0).toUpperCase() + side.slice(1)}
                            value={size[side]}
                            onChange={(value) => setSize({ ...size, [side]: value })}
                        />
                    ))}
                    <Select
                        aria-label="Unit of the size"
                        value={size.unit}
                        options={['in', 'cm']}
                        onChange={(event) => setSize({ ...size, unit: event.target.value })}
                    />
                </div>
            )}
            <Problem message={errors.length ?? errors.width ?? errors.height} />
            <div className="grid grid-cols-[1fr_auto] items-start gap-2">
                <TextField
                    label="Weight with the box"
                    help={
                        weighed === null && weight
                            ? 'Worked out from your products. Weigh the parcel to be sure.'
                            : 'Carriers charge more later when this is too low.'
                    }
                    type="number"
                    min={0.001}
                    step="any"
                    required
                    value={weight}
                    error={errors.weight}
                    onChange={setWeighed}
                />
                <Select
                    aria-label="Unit of the weight"
                    className="mt-5"
                    value={unit}
                    options={[...weightUnits]}
                    onChange={(event) => {
                        setUnit(event.target.value as WeightUnit);
                        prefer(event.target.value as WeightUnit);
                    }}
                />
            </div>
            <Problem message={errors.order} />
            <Button disabled={http.processing}>{http.processing ? 'Asking the carriers…' : 'See prices'}</Button>
        </form>
    );
}

const sizeOf = (box: Box) => `${box.length} × ${box.width} × ${box.height} ${box.unit}`;

function Rates({ order, quote, back, close }: { order: Order; quote: Quote; back: () => void; close: () => void }) {
    const { money } = useMoney();
    const [picked, setPicked] = useState(0);
    const rate = quote.rates[picked];
    const form = useForm({ quote: quote.id, provider: '', rate: '' });
    const errors = form.errors as Record<string, string | undefined>;

    const buy = (event: FormEvent) => {
        event.preventDefault();
        form.transform((data) => ({ ...data, provider: rate.provider, rate: rate.ref }));
        form.post(`/admin/orders/${order.id}/labels`, { onSuccess: close, preserveScroll: true });
    };

    return (
        <form onSubmit={buy} className="grid gap-4">
            <p className="text-sm text-muted-foreground">
                The customer paid {money(order.shipping_total, order.currency)} for{' '}
                {order.shipping_method || 'delivery'}.
            </p>
            {quote.problems.map((problem) => (
                <Notice key={problem}>{problem}</Notice>
            ))}
            {quote.rates.length > 0 && (
                <fieldset className="max-h-80 divide-y overflow-y-auto rounded-md border">
                    <legend className="sr-only">Service</legend>
                    {quote.rates.map((r, index) => (
                        <label
                            key={`${r.provider}:${r.ref}`}
                            className="flex cursor-pointer items-center gap-3 px-3 py-2.5 text-sm has-checked:bg-secondary"
                        >
                            <input
                                type="radio"
                                name="rate"
                                className="accent-primary"
                                checked={picked === index}
                                onChange={() => setPicked(index)}
                            />
                            <span className="min-w-0 flex-1">
                                <span className="font-medium">
                                    {r.carrier} {r.service}
                                </span>
                                {r.days > 0 && (
                                    <span className="block text-muted-foreground">
                                        About {r.days} {r.days === 1 ? 'day' : 'days'}
                                    </span>
                                )}
                            </span>
                            <span className="tabular-nums">{money(r.amount, r.currency)}</span>
                        </label>
                    ))}
                </fieldset>
            )}
            {rate?.test && (
                <Notice>
                    This is a sample label that carriers refuse. Buying it still marks the items as sent and emails the
                    customer.
                </Notice>
            )}
            <Problem message={errors.rate ?? errors.quantities ?? errors.order} />
            <div className="flex flex-wrap justify-between gap-2">
                <Button type="button" variant="outline" onClick={back}>
                    Back
                </Button>
                {rate && (
                    <Button disabled={form.processing}>
                        {rate.test ? 'Make a sample label' : `Buy label for ${money(rate.amount, rate.currency)}`}
                    </Button>
                )}
            </div>
        </form>
    );
}

/** The labels of an order, to print or void. */
export function Labels({ order }: { order: Order }) {
    const { money } = useMoney();
    const sends = useCan()('orders.send');
    const problem = usePage().props.errors?.label;

    if (order.labels.length === 0) {
        return null;
    }

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Shipping labels</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-3 text-sm">
                <Problem message={problem} />
                <ul className="divide-y">
                    {order.labels.map((l) => (
                        <li
                            key={l.id}
                            className="flex flex-wrap items-center justify-between gap-3 py-3 first:pt-0 last:pb-0"
                        >
                            <div className="min-w-0">
                                <p className="font-medium">
                                    {l.carrier} {l.service}, {money(l.amount, l.currency)}
                                    {l.test && ' (sample)'}
                                </p>
                                <p className="break-words text-muted-foreground">
                                    {[l.tracking_number, formatDate(l.created_at), l.user && `by ${l.user.name}`]
                                        .filter(Boolean)
                                        .join(', ')}
                                </p>
                                {stateOf(l) && <p className="text-muted-foreground">{stateOf(l)}</p>}
                                {l.error && <p className="text-destructive">{l.error}</p>}
                            </div>
                            {sends && l.status === 'bought' && l.refund === '' && (
                                <div className="flex items-center gap-1">
                                    <Button asChild variant="outline" size="sm">
                                        <a
                                            href={`/admin/orders/${order.id}/labels/${l.id}`}
                                            target="_blank"
                                            rel="noreferrer"
                                        >
                                            <Printer aria-hidden />
                                            Print
                                        </a>
                                    </Button>
                                    <Confirm
                                        label="Void"
                                        question="Void this label? You can't use it anymore, and its items have to be sent again."
                                        href={`/admin/orders/${order.id}/labels/${l.id}`}
                                    />
                                </div>
                            )}
                            {(l.status === 'buying' || l.refund === 'requested') && (
                                <Button
                                    variant="outline"
                                    size="sm"
                                    onClick={() => router.reload({ only: ['order', 'desk'] })}
                                >
                                    Check again
                                </Button>
                            )}
                        </li>
                    ))}
                </ul>
            </CardContent>
        </Card>
    );
}

function stateOf({ status, refund }: ShippingLabel) {
    if (status === 'buying') {
        return 'Waiting for the label. Slate keeps asking for it.';
    }
    if (status === 'failed') {
        return 'Not bought.';
    }

    return {
        '': '',
        requested: 'Voiding it. Slate keeps asking.',
        pending: 'Voided. The carrier can take weeks to return the money.',
        refunded: 'Voided, and the money was returned.',
        rejected: 'Voided, but the carrier kept the money.',
    }[refund];
}

function Problem({ message }: { message?: string }) {
    return message ? (
        <p role="alert" className="text-sm text-destructive">
            {message}
        </p>
    ) : null;
}
