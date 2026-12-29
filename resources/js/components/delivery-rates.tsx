import { useForm, usePage } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { CheckField, MoneyField, TextField, WeightField } from '@/components/field';
import { Row, Section } from '@/components/settings-list';
import { useStoreName } from '@/components/stores';
import { Button } from '@/components/ui/button';
import { useMoney } from '@/lib/money';
import { fromGrams, usePreferredWeightUnit, type WeightUnit } from '@/lib/units';

export interface ShippingRate {
    id: number;
    name: string;
    amount: number;
    countries: string[];
    regions: string[];
    excluded_regions: string[];
    minimum_subtotal: number;
    minimum_weight_grams: number;
    maximum_weight_grams: number | null;
    active: boolean;
}

export function DeliveryRates({ rates }: { rates: ShippingRate[] }) {
    const { money } = useMoney();
    const { store } = usePage().props;
    const storeName = useStoreName();
    const [unit] = usePreferredWeightUnit();

    return (
        <Section
            title={storeName(store.id) ? `Delivery rates for ${store.name}` : 'Delivery rates'}
            help="Shoppers choose one of these at checkout."
            add={(close) => <ShippingForm close={close} />}
        >
            {rates.map((rate) => (
                <Row
                    key={rate.id}
                    path={`/admin/settings/shipping-rates/${rate.id}`}
                    name={rate.name}
                    detail={[
                        money(rate.amount),
                        place(rate),
                        rate.minimum_subtotal > 0 && `over ${money(rate.minimum_subtotal)}`,
                        weights(rate, unit),
                        !rate.active && 'Off',
                    ]}
                    edit={(close) => <ShippingForm rate={rate} close={close} />}
                />
            ))}
        </Section>
    );
}

function place({ countries, regions, excluded_regions: excluded }: ShippingRate) {
    if (regions.length > 0) {
        return `${regions.join(', ')} in ${countries.join(', ')}`;
    }

    if (excluded.length > 0) {
        return `${countries.join(', ')} except ${excluded.join(', ')}`;
    }

    return countries.length > 0 ? countries.join(', ') : 'Everywhere';
}

function codes(text: string) {
    return text
        .toUpperCase()
        .split(/[\s,]+/)
        .filter(Boolean);
}

function weights({ minimum_weight_grams: from, maximum_weight_grams: to }: ShippingRate, unit: WeightUnit) {
    if (to !== null) {
        return `${fromGrams(from, unit)} to ${fromGrams(to, unit)} ${unit}`;
    }

    return from > 0 && `from ${fromGrams(from, unit)} ${unit}`;
}

function ShippingForm({ rate, close }: { rate?: ShippingRate; close: () => void }) {
    const { currency } = useMoney();
    const [countries, setCountries] = useState(rate?.countries.join(', ') ?? '');
    const [regions, setRegions] = useState(rate?.regions.join(', ') ?? '');
    const [excluded, setExcluded] = useState(rate?.excluded_regions.join(', ') ?? '');
    const form = useForm({
        name: rate?.name ?? '',
        amount: rate?.amount ?? 0,
        countries: rate?.countries ?? [],
        regions: rate?.regions ?? [],
        excluded_regions: rate?.excluded_regions ?? [],
        minimum_subtotal: rate?.minimum_subtotal ?? 0,
        minimum_weight_grams: rate?.minimum_weight_grams ?? 0,
        maximum_weight_grams: rate?.maximum_weight_grams ?? null,
        active: rate?.active ?? true,
    });
    const errors = form.errors as Record<string, string | undefined>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.submit(rate ? 'put' : 'post', `/admin/settings/shipping-rates${rate ? `/${rate.id}` : ''}`, {
            onSuccess: close,
        });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                required
                value={form.data.name}
                error={errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <MoneyField
                label="Price"
                currency={currency}
                value={form.data.amount}
                error={errors.amount}
                onChange={(amount) => form.setData('amount', amount)}
            />
            <TextField
                label="Countries"
                help="Two letter codes, such as US, CA. Leave it empty for everywhere."
                value={countries}
                error={Object.entries(errors).find(([key]) => key.startsWith('countries'))?.[1]}
                onChange={(text) => {
                    setCountries(text);
                    form.setData('countries', codes(text));
                }}
            />
            <TextField
                label="States or provinces"
                help="Codes, such as HI, AK. Shoppers there get this rate in place of the ones for the whole country. Leave it empty for the whole country."
                value={regions}
                error={Object.entries(errors).find(([key]) => key.startsWith('regions'))?.[1]}
                onChange={(text) => {
                    setRegions(text);
                    form.setData('regions', codes(text));
                }}
            />
            <TextField
                label="Don't deliver to"
                help="States or provinces that this rate leaves out, such as AK, HI. If no other rate covers them, shoppers there can't order."
                value={excluded}
                error={Object.entries(errors).find(([key]) => key.startsWith('excluded_regions'))?.[1]}
                onChange={(text) => {
                    setExcluded(text);
                    form.setData('excluded_regions', codes(text));
                }}
            />
            <MoneyField
                label="Smallest order"
                currency={currency}
                value={form.data.minimum_subtotal}
                error={errors.minimum_subtotal}
                onChange={(value) => form.setData('minimum_subtotal', value)}
            />
            <div className="grid gap-4 sm:grid-cols-2">
                <WeightField
                    label="Smallest weight"
                    value={form.data.minimum_weight_grams}
                    error={errors.minimum_weight_grams}
                    onChange={(value) => form.setData('minimum_weight_grams', value ?? 0)}
                />
                <WeightField
                    label="Largest weight"
                    help="Leave it empty for any weight."
                    value={form.data.maximum_weight_grams}
                    error={errors.maximum_weight_grams}
                    onChange={(value) => form.setData('maximum_weight_grams', value)}
                />
            </div>
            <CheckField label="On" checked={form.data.active} onChange={(active) => form.setData('active', active)} />
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}
