import { useForm, usePage } from '@inertiajs/react';
import { type FormEvent, type ReactNode, useState } from 'react';

import { Confirm, EditDialog, PageHeader } from '@/components/admin';
import { CheckField, MoneyField, SelectField, TextField, WeightField } from '@/components/field';
import { useStoreName } from '@/components/stores';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useMoney } from '@/lib/money';
import { fromGrams, usePreferredWeightUnit, type WeightUnit } from '@/lib/units';
import type { Address, Box, Location } from '@/types';

interface ShippingRate {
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

interface TaxRate {
    id: number;
    name: string;
    country: string;
    region: string;
    rate_ppm: number;
    applies_to_shipping: boolean;
}

interface Storefront {
    stock_counts: 'never' | 'low' | 'always';
    low_stock: number;
    prices_include_tax: boolean;
}

interface Props {
    storefront: Storefront;
    locations: Location[];
    boxes: Box[];
    shipping_rates: ShippingRate[];
    tax_rates: TaxRate[];
    /** The module that works out the tax, or empty. */
    tax_service: string;
}

export default function Settings({
    storefront,
    locations,
    boxes,
    shipping_rates,
    tax_rates,
    tax_service: taxService,
}: Props) {
    const { money } = useMoney();
    const { store } = usePage().props;
    const storeName = useStoreName();
    const [unit] = usePreferredWeightUnit();
    const small = unit === 'g' || unit === 'kg' ? 'g' : 'oz';

    return (
        <>
            <PageHeader title="Settings" />
            <StorefrontForm key={store.id} settings={storefront} />
            <Section
                title={storeName(store.id) ? `Delivery for ${store.name}` : 'Delivery'}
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
                            place(rate),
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
                        : "The rates for the places where you collect tax. Slate doesn't know tax law, so check them with an accountant. For exact rates, switch on Stripe Tax under Modules."
                }
                top={<TaxesForm key={store.id} included={storefront.prices_include_tax} />}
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
                        detail={[
                            location.sells_online ? 'Sells online' : 'In person only',
                            location.address && `${location.address.address1}, ${location.address.city}`,
                        ]}
                        edit={(close) => (
                            <LocationForm location={location} close={close} position={location.position} />
                        )}
                    />
                ))}
            </Section>
            <Section
                title="Boxes"
                help="The boxes and envelopes you send parcels in, to choose from when you buy a shipping label."
                add={(close) => <BoxForm close={close} />}
            >
                {boxes.map((box) => (
                    <Row
                        key={box.id}
                        path={`/admin/settings/boxes/${box.id}`}
                        name={box.name}
                        detail={[
                            `${box.length} × ${box.width} × ${box.height} ${box.unit}`,
                            box.weight_grams > 0 && `${fromGrams(box.weight_grams, small)} ${small} empty`,
                        ]}
                        edit={(close) => <BoxForm box={box} close={close} />}
                    />
                ))}
            </Section>
        </>
    );
}

function StorefrontForm({ settings }: { settings: Storefront }) {
    const { store } = usePage().props;
    const storeName = useStoreName();
    const form = useForm({ stock_counts: settings.stock_counts, low_stock: settings.low_stock });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put('/admin/settings/storefront', { preserveScroll: true });
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>{storeName(store.id) ? `Stock on the site of ${store.name}` : 'Stock on your site'}</h2>
                </CardTitle>
                <p className="text-sm text-muted-foreground">
                    Shoppers always see whether they can buy something. You can also tell them how many are left.
                </p>
            </CardHeader>
            <CardContent>
                <form onSubmit={submit} className="grid max-w-md gap-4">
                    <SelectField
                        label="Show how many are left"
                        value={form.data.stock_counts}
                        error={form.errors.stock_counts}
                        options={[
                            ['never', 'Never'],
                            ['low', 'When there are only a few'],
                            ['always', 'Always'],
                        ]}
                        onChange={(value) => form.setData('stock_counts', value as Storefront['stock_counts'])}
                    />
                    {form.data.stock_counts === 'low' && (
                        <TextField
                            label="From how many"
                            help="With 5, shoppers see the number once there are 5 or fewer."
                            type="number"
                            min={1}
                            max={1000}
                            required
                            value={String(form.data.low_stock)}
                            error={form.errors.low_stock}
                            onChange={(value) => form.setData('low_stock', Number(value))}
                        />
                    )}
                    <Button disabled={form.processing} className="w-fit">
                        Save
                    </Button>
                </form>
            </CardContent>
        </Card>
    );
}

function TaxesForm({ included }: { included: boolean }) {
    const { store } = usePage().props;
    const storeName = useStoreName();
    const form = useForm({ prices_include_tax: included });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put('/admin/settings/taxes', { preserveScroll: true });
    };

    return (
        <form onSubmit={submit} className="grid max-w-md gap-4">
            <SelectField
                label={storeName(store.id) ? `Prices of ${store.name}` : 'Your prices'}
                help={
                    form.data.prices_include_tax
                        ? 'Shoppers pay the price they see, and Slate works out how much of it is tax. That goes for products, delivery, tickets, and new repairs.'
                        : 'Shoppers see the tax at checkout, on top of the price. This is how most shops in the US do it.'
                }
                value={form.data.prices_include_tax ? 'included' : 'added'}
                options={[
                    ['added', "Don't include tax"],
                    ['included', 'Include tax'],
                ]}
                onChange={(value) => form.setData('prices_include_tax', value === 'included')}
            />
            {form.data.prices_include_tax !== included && (
                <p className="text-sm text-muted-foreground">
                    Saving this doesn't change the prices themselves, so check them afterwards. Orders you already have
                    stay as they are.
                </p>
            )}
            <Button disabled={form.processing} className="w-fit">
                Save
            </Button>
        </form>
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

type FormSlot = (close: () => void) => ReactNode;

function Section({
    title,
    help,
    top,
    add,
    children,
}: {
    title: string;
    help: string;
    /** Goes above the list. */
    top?: ReactNode;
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
                {top}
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
    detail: (string | false | null)[];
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

const noAddress: Address = {
    first_name: '',
    last_name: '',
    company: '',
    address1: '',
    address2: '',
    city: '',
    region: '',
    postal_code: '',
    country: '',
    phone: '',
};

const addressFields: [field: keyof Address, label: string, help?: string][] = [
    ['company', 'Name on the label', 'Leave it empty to use the name of your store.'],
    ['address1', 'Street'],
    ['address2', 'Apartment, suite or unit'],
    ['city', 'City'],
    ['region', 'State or province', 'A code, such as MI.'],
    ['postal_code', 'Postal code'],
    ['country', 'Country', 'A two letter code, such as US.'],
    ['phone', 'Phone', 'Some carriers ask for it.'],
];

function LocationForm({ location, position, close }: { location?: Location; position: number; close: () => void }) {
    const form = useForm({
        name: location?.name ?? '',
        sells_online: location?.sells_online ?? true,
        position,
        address: location?.address ?? noAddress,
    });
    const errors = form.errors as Record<string, string | undefined>;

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
                error={errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <TextField
                label="Order"
                help="Online orders take stock from the lowest number first."
                type="number"
                value={String(form.data.position)}
                error={errors.position}
                onChange={(value) => form.setData('position', Number(value))}
            />
            <CheckField
                label="Sell this stock online"
                checked={form.data.sells_online}
                onChange={(value) => form.setData('sells_online', value)}
            />
            <fieldset className="grid gap-4 rounded-md border p-4 sm:grid-cols-2">
                <legend className="px-1 text-sm font-medium">Address</legend>
                <p className="text-xs text-muted-foreground sm:col-span-2">
                    Needed to buy shipping labels for parcels that leave from here, and to work out the tax on repairs.
                </p>
                {addressFields.map(([field, label, help]) => (
                    <TextField
                        key={field}
                        label={label}
                        help={help}
                        value={form.data.address[field]}
                        maxLength={field === 'country' ? 2 : 100}
                        onChange={(value) => form.setData('address', { ...form.data.address, [field]: value })}
                    />
                ))}
                {errors.address && (
                    <p role="alert" className="text-sm text-destructive sm:col-span-2">
                        {errors.address}
                    </p>
                )}
            </fieldset>
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}

function BoxForm({ box, close }: { box?: Box; close: () => void }) {
    const [preferred] = usePreferredWeightUnit();
    const form = useForm({
        name: box?.name ?? '',
        length: String(box?.length ?? ''),
        width: String(box?.width ?? ''),
        height: String(box?.height ?? ''),
        unit: box?.unit ?? (preferred === 'g' || preferred === 'kg' ? 'cm' : 'in'),
        weight_grams: box?.weight_grams ?? 0,
    });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            length: Number(data.length),
            width: Number(data.width),
            height: Number(data.height),
        }));
        form.submit(box ? 'put' : 'post', `/admin/settings/boxes${box ? `/${box.id}` : ''}`, { onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                help="Such as Small box or Padded envelope."
                required
                value={form.data.name}
                error={form.errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <div className="grid grid-cols-2 gap-4">
                {(['length', 'width', 'height'] as const).map((side) => (
                    <TextField
                        key={side}
                        type="number"
                        min={0.01}
                        step="any"
                        required
                        label={side.charAt(0).toUpperCase() + side.slice(1)}
                        value={form.data[side]}
                        error={form.errors[side]}
                        onChange={(value) => form.setData(side, value)}
                    />
                ))}
                <SelectField
                    label="Unit"
                    value={form.data.unit}
                    options={[
                        ['in', 'Inches'],
                        ['cm', 'Centimeters'],
                    ]}
                    onChange={(unit) => form.setData('unit', unit)}
                />
            </div>
            <WeightField
                label="Weight when empty"
                value={form.data.weight_grams}
                error={form.errors.weight_grams}
                onChange={(value) => form.setData('weight_grams', value ?? 0)}
            />
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}
