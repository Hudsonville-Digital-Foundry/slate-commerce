import { SelectField, TextField } from '@/components/field';
import type { Address } from '@/types';

export const emptyAddress: Address = {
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

const countryNames = new Intl.DisplayNames(undefined, { type: 'region' });

/** The states and provinces of the countries where every address has one. */
export type Regions = Record<string, { code: string; name: string }[]>;

interface AddressFieldsProps {
    kind: 'shipping' | 'billing';
    legend: string;
    address: Address;
    /** Empty when any country will do. */
    countries: string[];
    regions: Regions;
    errorOf: (key: keyof Address) => string | undefined;
    onChange: (address: Address) => void;
}

export function AddressFields({ kind, legend, address, countries, regions, errorOf, onChange }: AddressFieldsProps) {
    const states = regions[address.country];
    const set = (key: keyof Address) => (value: string) => onChange({ ...address, [key]: value });
    const field = (key: keyof Address, label: string, autoComplete: string, required = true) => (
        <TextField
            label={required ? label : `${label} (optional)`}
            autoComplete={`${kind} ${autoComplete}`}
            required={required}
            value={address[key]}
            error={errorOf(key)}
            onChange={set(key)}
        />
    );

    return (
        <fieldset className="grid gap-4 sm:grid-cols-2">
            <legend className="mb-4 text-base font-semibold">{legend}</legend>
            {field('first_name', 'First name', 'given-name')}
            {field('last_name', 'Last name', 'family-name')}
            <div className="sm:col-span-2">{field('address1', 'Address', 'address-line1')}</div>
            <div className="sm:col-span-2">{field('address2', 'Apartment or suite', 'address-line2', false)}</div>
            {field('city', 'City', 'address-level2')}
            {states ? (
                <SelectField
                    label={address.country === 'US' ? 'State' : 'Province'}
                    autoComplete={`${kind} address-level1`}
                    required
                    value={states.some(({ code }) => code === address.region) ? address.region : ''}
                    error={errorOf('region')}
                    options={[
                        ['', address.country === 'US' ? 'Choose a state' : 'Choose a province'],
                        ...states.map(({ code, name }): [string, string] => [code, name]),
                    ]}
                    onChange={set('region')}
                />
            ) : (
                field('region', 'State or province code', 'address-level1', false)
            )}
            {field('postal_code', 'Postal code', 'postal-code', false)}
            {countries.length > 0 ? (
                <SelectField
                    label="Country"
                    autoComplete={`${kind} country`}
                    value={address.country}
                    error={errorOf('country')}
                    options={[
                        ['', 'Choose a country'],
                        ...countries.map((c): [string, string] => [c, countryNames.of(c) ?? c]),
                    ]}
                    onChange={set('country')}
                />
            ) : (
                <TextField
                    label="Country code"
                    help="Two letters, such as US."
                    autoComplete={`${kind} country`}
                    required
                    maxLength={2}
                    value={address.country}
                    error={errorOf('country')}
                    onChange={(value) => set('country')(value.toUpperCase())}
                />
            )}
            <div className="sm:col-span-2">{field('phone', 'Phone', 'tel', false)}</div>
        </fieldset>
    );
}
