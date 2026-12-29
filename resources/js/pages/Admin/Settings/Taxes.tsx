import { useForm, usePage } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { PageHeader } from '@/components/admin';
import { CheckField, SelectField, TextField } from '@/components/field';
import { Row, Section } from '@/components/settings-list';
import { useStoreName } from '@/components/stores';
import { Button } from '@/components/ui/button';

interface TaxRate {
    id: number;
    name: string;
    country: string;
    region: string;
    rate_ppm: number;
    applies_to_shipping: boolean;
}

interface Props {
    prices_include_tax: boolean;
    tax_rates: TaxRate[];
    /** The module that works out the tax, or empty. */
    tax_service: string;
}

export default function Taxes({ prices_include_tax: included, tax_rates, tax_service: taxService }: Props) {
    const { store } = usePage().props;

    return (
        <>
            <PageHeader title="Tax" />
            <Section
                title="Tax rates"
                help={
                    taxService
                        ? `${taxService} works out the tax. Slate only uses these rates when it doesn't answer, so add one for each place where you collect tax.`
                        : "The rates for the places where you collect tax. Slate doesn't know tax law, so check them with an accountant. For exact rates, switch on Stripe Tax under Modules."
                }
                top={<TaxesForm key={store.id} included={included} />}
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
        </>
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
