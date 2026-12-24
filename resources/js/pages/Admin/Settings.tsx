import { useForm } from '@inertiajs/react';
import { type FormEvent, type ReactNode, useState } from 'react';

import { Confirm, EditDialog, PageHeader } from '@/components/admin';
import { CheckField, MoneyField, TextField, WeightField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useMoney } from '@/lib/money';
import { fromGrams, usePreferredWeightUnit, type WeightUnit } from '@/lib/units';
import type { Location } from '@/types';

interface ShippingRate {
    id: number;
    name: string;
    amount: number;
    countries: string[];
    minimum_subtotal: number;
    minimum_weight_grams: number;
    maximum_weight_grams: number | null;
    active: boolean;
}

interface TaxRate {
    id: number;
    name: string;
    country: string;
    region: string;
    rate_ppm: number;
    applies_to_shipping: boolean;
}

interface Props {
    locations: Location[];
    shipping_rates: ShippingRate[];
    tax_rates: TaxRate[];
    /** The module that works out the tax, or empty. */
    tax_service: string;
}

export default function Settings({ locations, shipping_rates, tax_rates, tax_service: taxService }: Props) {
    const { money } = useMoney();
    const [unit] = usePreferredWeightUnit();

    return (
        <>
            <PageHeader title="Settings" />
            <Section
                title="Delivery"
                help="Shoppers choose one of these at checkout."
                add={(close) => <ShippingForm close={close} />}
            >
                {shipping_rates.map((rate) => (
                    <Row
                        key={rate.id}
                        path={`/admin/settings/shipping-rates/${rate.id}`}
                        name={rate.name}
                        detail={[
                            money(rate.amount),
                            rate.countries.length > 0 ? rate.countries.join(', ') : 'Everywhere',
                            rate.minimum_subtotal > 0 && `over ${money(rate.minimum_subtotal)}`,
                            weights(rate, unit),
                            !rate.active && 'Off',
                        ]}
                        edit={(close) => <ShippingForm rate={rate} close={close} />}
                    />
                ))}
            </Section>
            <Section
                title="Tax"
                help={
                    taxService
                        ? `${taxService} works out the tax. Slate only uses these rates when it doesn't answer, so add one for each place where you collect tax.`
                        : "Slate adds these on top of your prices. It doesn't know tax law, so check the rates with an accountant. For exact rates, switch on Stripe Tax under Modules."
                }
                add={(close) => <TaxForm close={close} />}
            >
                {tax_rates.map((rate) => (
                    <Row
                        key={rate.id}
                        path={`/admin/settings/tax-rates/${rate.id}`}
                        name={rate.name}
                        detail={[
                            `${rate.rate_ppm / 10_000}%`,
                            [rate.region, rate.country].filter(Boolean).join(', '),
                            rate.applies_to_shipping && 'also on delivery',
                        ]}
                        edit={(close) => <TaxForm rate={rate} close={close} />}
                    />
                ))}
            </Section>
            <Section
                title="Locations"
                help="Where you keep stock. Online orders use the first location that has enough."
                add={(close) => <LocationForm close={close} position={locations.length} />}
            >
                {locations.map((location) => (
                    <Row
                        key={location.id}
                        path={`/admin/settings/locations/${location.id}`}
                        name={location.name}
                        detail={[location.sells_online ? 'Sells online' : 'In person only']}
                        edit={(close) => (
                            <LocationForm location={location} close={close} position={location.position} />
                        )}
                    />
                ))}
            </Section>
        </>
    );
}

function weights({ minimum_weight_grams: from, maximum_weight_grams: to }: ShippingRate, unit: WeightUnit) {
    if (to !== null) {
        return `${fromGrams(from, unit)} to ${fromGrams(to, unit)} ${unit}`;
    }

    return from > 0 && `from ${fromGrams(from, unit)} ${unit}`;
}

type FormSlot = (close: () => void) => ReactNode;

function Section({
    title,
    help,
    add,
    children,
}: {
    title: string;
    help: string;
    add: FormSlot;
    children: ReactNode[];
}) {
    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>{title}</h2>
                </CardTitle>
                <p className="text-sm text-muted-foreground">{help}</p>
            </CardHeader>
            <CardContent className="grid gap-4">
                {children.length > 0 && <ul className="divide-y text-sm">{children}</ul>}
                <EditDialog
                    title={`Add to ${title.toLowerCase()}`}
                    trigger={
                        <Button variant="outline" size="sm" className="w-fit">
                            Add
                        </Button>
                    }
                >
                    {add}
                </EditDialog>
            </CardContent>
        </Card>
    );
}

interface RowProps {
    path: string;
    name: string;
    detail: (string | false)[];
    edit: FormSlot;
}

function Row({ path, name, detail, edit }: RowProps) {
    return (
        <li className="flex items-center justify-between gap-4 py-2">
            <div>
                <p className="font-medium">{name}</p>
                <p className="text-muted-foreground">{detail.filter(Boolean).join(', ')}</p>
            </div>
            <div className="flex">
                <EditDialog
                    title={name}
                    trigger={
                        <Button variant="ghost" size="sm">
                            Edit
                        </Button>
                    }
                >
                    {edit}
                </EditDialog>
                <Confirm label="Delete" question={`Delete ${name}?`} href={path} />
            </div>
        </li>
    );
}

function ShippingForm({ rate, close }: { rate?: ShippingRate; close: () => void }) {
    const { currency } = useMoney();
    const [countries, setCountries] = useState(rate?.countries.join(', ') ?? '');
    const form = useForm({
        name: rate?.name ?? '',
        amount: rate?.amount ?? 0,
        countries: rate?.countries ?? [],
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
                    form.setData(
                        'countries',
                        text
                            .toUpperCase()
                            .split(/[\s,]+/)
                            .filter(Boolean),
                    );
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

function TaxForm({ rate, close }: { rate?: TaxRate; close: () => void }) {
    const form = useForm({
        name: rate?.name ?? 'Sales tax',
        country: rate?.country ?? '',
        region: rate?.region ?? '',
        rate_ppm: rate?.rate_ppm ?? 0,
        applies_to_shipping: rate?.applies_to_shipping ?? false,
    });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.submit(rate ? 'put' : 'post', `/admin/settings/tax-rates${rate ? `/${rate.id}` : ''}`, {
            onSuccess: close,
        });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                required
                value={form.data.name}
                error={form.errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <TextField
                label="Percent"
                type="number"
                min={0}
                max={100}
                step={0.0001}
                required
                value={String(form.data.rate_ppm / 10_000)}
                error={form.errors.rate_ppm}
                onChange={(value) => form.setData('rate_ppm', Math.round(Number(value) * 10_000))}
            />
            <TextField
                label="Country"
                help="A two letter code, such as US."
                required
                maxLength={2}
                value={form.data.country}
                error={form.errors.country}
                onChange={(country) => form.setData('country', country.toUpperCase())}
            />
            <TextField
                label="State or province"
                help="A code, such as MI. Leave it empty for the whole country."
                value={form.data.region}
                error={form.errors.region}
                onChange={(region) => form.setData('region', region.toUpperCase())}
            />
            <CheckField
                label="Also tax delivery"
                checked={form.data.applies_to_shipping}
                onChange={(value) => form.setData('applies_to_shipping', value)}
            />
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}

function LocationForm({ location, position, close }: { location?: Location; position: number; close: () => void }) {
    const form = useForm({ name: location?.name ?? '', sells_online: location?.sells_online ?? true, position });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.submit(location ? 'put' : 'post', `/admin/settings/locations${location ? `/${location.id}` : ''}`, {
            onSuccess: close,
        });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                required
                value={form.data.name}
                error={form.errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <TextField
                label="Order"
                help="Online orders take stock from the lowest number first."
                type="number"
                value={String(form.data.position)}
                error={form.errors.position}
                onChange={(value) => form.setData('position', Number(value))}
            />
            <CheckField
                label="Sell this stock online"
                checked={form.data.sells_online}
                onChange={(value) => form.setData('sells_online', value)}
            />
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}
