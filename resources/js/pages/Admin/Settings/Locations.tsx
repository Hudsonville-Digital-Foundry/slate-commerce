import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { PageHeader } from '@/components/admin';
import { CheckField, TextField } from '@/components/field';
import { Row, Section } from '@/components/settings-list';
import { Button } from '@/components/ui/button';
import type { Address, Location } from '@/types';

export default function Locations({ locations }: { locations: Location[] }) {
    return (
        <>
            <PageHeader title="Locations" />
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
        </>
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
