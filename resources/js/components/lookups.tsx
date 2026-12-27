import { useHttp } from '@inertiajs/react';
import { type FormEvent, type ReactNode, useState } from 'react';

import { EditDialog } from '@/components/admin';
import { TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { customerLabel, realName } from '@/lib/customers';
import { useMoney } from '@/lib/money';

export interface Person {
    id: number;
    name: string;
    email: string;
    phone: string;
    store_credit: number;
}

export interface FoundVariant {
    id: number;
    product_id: number;
    title: string;
    /** Empty for a product without options. */
    variant: string;
    sku: string;
    product_type: string;
    status: string;
    price: number;
    on_hand: number;
    /** What the store pays for a trading card with a market price. */
    offer: { cash: number; credit: number } | null;
}

interface FinderProps<T> {
    path: string;
    label: string;
    nothing: string;
    describe: (found: T) => ReactNode;
    onChoose: (found: T) => void;
}

export function Finder<T extends { id: number }>({ path, label, nothing, describe, onChoose }: FinderProps<T>) {
    const [search, setSearch] = useState('');
    const [found, setFound] = useState<T[] | null>(null);
    const http = useHttp<Record<string, never>, { data: T[] }>({});

    const find = () =>
        void http.get(`${path}?${new URLSearchParams({ search })}`, { onSuccess: ({ data }) => setFound(data) });

    return (
        <div className="grid min-w-0 gap-2">
            <div className="flex gap-2">
                <Input
                    type="search"
                    aria-label={label}
                    placeholder={label}
                    value={search}
                    onChange={(event) => setSearch(event.target.value)}
                    onKeyDown={(event) => {
                        // Enter would otherwise send the form around it. Barcode scanners press it too...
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
                <ul className="grid max-h-64 overflow-y-auto rounded-md border text-sm">
                    {found.length === 0 && <li className="p-3 text-muted-foreground">{nothing}</li>}
                    {found.map((each) => (
                        <li key={each.id}>
                            <button
                                type="button"
                                className="flex w-full items-center justify-between gap-3 p-2.5 text-left outline-none hover:bg-muted/50 focus-visible:bg-muted"
                                onClick={() => {
                                    onChoose(each);
                                    setFound(null);
                                    setSearch('');
                                }}
                            >
                                {describe(each)}
                            </button>
                        </li>
                    ))}
                </ul>
            )}
        </div>
    );
}

interface VariantFinderProps {
    nothing?: string;
    onChoose: (variant: FoundVariant) => void;
}

export function VariantFinder({ nothing = 'No product matches. Add it as a new one.', onChoose }: VariantFinderProps) {
    const { money } = useMoney();

    return (
        <Finder<FoundVariant>
            path="/admin/lookups/variants"
            label="Name, SKU, or barcode"
            nothing={nothing}
            onChoose={onChoose}
            describe={(v) => (
                <>
                    <span>
                        <span className="font-medium">{v.title}</span>
                        <span className="block text-muted-foreground">
                            {[v.variant, v.sku, `${v.on_hand} on hand`, v.status === 'draft' && 'Draft']
                                .filter(Boolean)
                                .join(', ')}
                        </span>
                    </span>
                    <span className="tabular-nums">{money(v.price)}</span>
                </>
            )}
        />
    );
}

interface CustomerFieldProps {
    person: Person | null;
    error?: string;
    /** Left out when the customer can't change anymore. */
    onChoose?: (person: Person | null) => void;
}

export function CustomerField({ person, error, onChoose }: CustomerFieldProps) {
    const { money } = useMoney();

    if (person) {
        return (
            <div className="flex flex-wrap items-start justify-between gap-3 text-sm">
                <div className="min-w-0">
                    <p className="font-medium">{customerLabel(person)}</p>
                    {realName(person.name) && person.email && <p className="break-all">{person.email}</p>}
                    {person.phone && <p>{person.phone}</p>}
                    {person.store_credit !== 0 && (
                        <p className="text-muted-foreground">{money(person.store_credit)} of store credit</p>
                    )}
                </div>
                {onChoose && (
                    <Button type="button" variant="ghost" size="sm" onClick={() => onChoose(null)}>
                        Change
                    </Button>
                )}
            </div>
        );
    }

    return (
        <div className="grid gap-3">
            <Finder<Person>
                path="/admin/lookups/customers"
                label="Name, email, phone, or number"
                nothing="Nobody matches. Add them as a new customer."
                onChoose={(found) => onChoose?.(found)}
                describe={(found) => (
                    <span className="min-w-0">
                        <span className="font-medium">{customerLabel(found)}</span>
                        <span className="block break-all text-muted-foreground">
                            {[realName(found.name) && found.email, found.phone].filter(Boolean).join(', ')}
                        </span>
                    </span>
                )}
            />
            <EditDialog
                title="New customer"
                trigger={
                    <Button type="button" variant="outline" size="sm" className="w-fit">
                        New customer
                    </Button>
                }
            >
                {(close) => (
                    <PersonForm
                        onAdd={(added) => {
                            close();
                            onChoose?.(added);
                        }}
                    />
                )}
            </EditDialog>
            {error && (
                <p role="alert" className="text-sm text-destructive">
                    {error}
                </p>
            )}
        </div>
    );
}

function PersonForm({ onAdd }: { onAdd: (person: Person) => void }) {
    const form = useHttp<{ first_name: string; last_name: string; email: string; phone: string }, Person>({
        first_name: '',
        last_name: '',
        email: '',
        phone: '',
    });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        // This form is inside another one, as far as React knows...
        event.stopPropagation();
        void form.post('/admin/lookups/customers', { onSuccess: onAdd });
    };

    return (
        <form onSubmit={submit} className="grid gap-4 sm:grid-cols-2">
            <TextField
                label="First name"
                required
                value={form.data.first_name}
                error={form.errors.first_name}
                onChange={(value) => form.setData('first_name', value)}
            />
            <TextField
                label="Last name"
                value={form.data.last_name}
                error={form.errors.last_name}
                onChange={(value) => form.setData('last_name', value)}
            />
            <TextField
                label="Email"
                type="email"
                help="They need one to use store credit online."
                value={form.data.email}
                error={form.errors.email}
                onChange={(value) => form.setData('email', value)}
            />
            <TextField
                label="Phone"
                type="tel"
                value={form.data.phone}
                error={form.errors.phone}
                onChange={(value) => form.setData('phone', value)}
            />
            <Button disabled={form.processing} className="w-fit">
                Add customer
            </Button>
        </form>
    );
}

/** Someone as a page's own data has them. */
export function personOf(customer: {
    id: number;
    first_name: string;
    last_name: string;
    email: string | null;
    phone: string;
    store_credit: number;
}): Person {
    return {
        id: customer.id,
        name: `${customer.first_name} ${customer.last_name}`.trim(),
        email: customer.email ?? '',
        phone: customer.phone,
        store_credit: customer.store_credit,
    };
}
