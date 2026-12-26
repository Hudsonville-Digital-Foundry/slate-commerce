import { router, useForm, useHttp, usePoll } from '@inertiajs/react';
import { type FormEvent, useEffect, useId, useState } from 'react';

import { Confirm, Notice, PageHeader } from '@/components/admin';
import { SelectField, TextAreaField, TextField } from '@/components/field';
import { ListingBadge } from '@/components/sync';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import type { Listing as SavedListing, ListingDetails, Requirements, Specific, SyncConnection } from '@/lib/sync';

interface Props {
    product: { id: number; title: string; variants?: { id: number; sku: string; option_values: string[] }[] };
    connection: SyncConnection;
    listings: SavedListing[];
    /** Zero stands for the whole product. */
    variant_id: number;
    details: ListingDetails;
}

export default function Listing(props: Props) {
    const { product, connection, listings, variant_id: variantId } = props;
    const listing = listings.find((l) => (l.variant_id ?? 0) === variantId);
    const variants = product.variants ?? [];
    const path = `/admin/products/${product.id}/listings/${connection.id}`;
    const offered = listing !== undefined && listing.status !== 'ended';
    usePoll(3000, { only: ['listings'] });

    return (
        <div className="space-y-6">
            <PageHeader
                title={`${product.title} on ${connection.name}`}
                back={{ href: `/admin/products/${product.id}`, label: product.title }}
            >
                {listing && <ListingBadge status={listing.status} />}
                {listing?.external_id && (
                    <Button asChild variant="outline">
                        <a href={listing.url} target="_blank" rel="noreferrer">
                            See it on {connection.name}
                        </a>
                    </Button>
                )}
                {offered && listing.status !== 'ending' && (
                    <Confirm
                        label="End listing"
                        question={`Take this off ${connection.name}?`}
                        href={`/admin/listings/${listing.id}`}
                    />
                )}
            </PageHeader>
            {listing?.error && <Notice tone="danger">{listing.error}</Notice>}
            {!listing?.error && connection.last_error && (
                <Notice tone="danger">
                    {connection.name} isn't working right now: {connection.last_error}
                </Notice>
            )}
            {variants.length > 1 && (
                <Card>
                    <CardContent>
                        <SelectField
                            label="What to list"
                            help="Together, shoppers choose a variant in one listing. By itself, a variant gets a listing of its own, such as for a used item."
                            value={String(variantId)}
                            options={[
                                ['0', 'All variants together'],
                                ...variants.map((v): [string, string] => [
                                    String(v.id),
                                    `Only ${v.option_values.join(' / ') || v.sku}`,
                                ]),
                            ]}
                            onChange={(id) => router.get(path, id === '0' ? {} : { variant: id })}
                        />
                    </CardContent>
                </Card>
            )}
            <DetailsForm key={variantId} {...props} path={path} offered={offered} />
        </div>
    );
}

function DetailsForm({
    connection,
    variant_id: variantId,
    details,
    path,
    offered,
}: Props & { path: string; offered: boolean }) {
    const form = useForm<{ variant_id: number | null; details: ListingDetails }>({
        variant_id: variantId || null,
        details: {
            ...details,
            condition_details: details.condition_details ?? {},
            specifics: details.specifics ?? {},
            terms: details.terms ?? {},
        },
    });
    const errors = form.errors as Record<string, string | undefined>;
    const { details: chosen } = form.data;
    const requirements = useHttp<Record<string, never>, Requirements>({});
    const needed = chosen.category_id ? requirements.response : null;
    const condition = needed?.conditions.find(({ id }) => id === chosen.condition);
    const requirementErrors = requirements.errors as Record<string, string | undefined>;

    const set = (change: Partial<ListingDetails>) =>
        form.setData((now) => ({ ...now, details: { ...now.details, ...change } }));

    const load = (categoryId: string) =>
        void requirements.get(`/admin/listings/${connection.id}/requirements?category=${categoryId}`, {
            onSuccess: ({ conditions, specifics, terms }) =>
                form.setData((now) => {
                    const state = conditions.find(({ id }) => id === now.details.condition);

                    return {
                        ...now,
                        details: {
                            ...now.details,
                            condition: state?.id ?? '',
                            condition_details: withoutUnknown(now.details.condition_details, state?.details),
                            specifics: withoutUnknown(now.details.specifics, specifics),
                            terms: { ...defaults(terms ?? []), ...now.details.terms },
                        },
                    };
                }),
        });

    useEffect(() => {
        if (chosen.category_id) {
            load(chosen.category_id);
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    const submit = (event: FormEvent) => {
        event.preventDefault();

        // What another category asked for would only be refused...
        const known = (values: Record<string, string>, fields: Specific[] | null | undefined) =>
            Object.fromEntries(
                (fields ?? []).flatMap(({ id }) => (values[id]?.trim() ? [[id, values[id].trim()] as const] : [])),
            );

        form.transform((data) => ({
            ...data,
            details: {
                ...data.details,
                specifics: known(data.details.specifics, needed?.specifics),
                condition_details: known(data.details.condition_details, condition?.details),
                terms: known(data.details.terms, needed?.terms),
            },
        }));
        form.put(path, { preserveScroll: true });
    };

    const specifics = needed?.specifics ?? [];
    const filled = (specific: Specific) => specific.required || !!details.specifics?.[specific.id];

    return (
        <form onSubmit={submit} className="space-y-6">
            <Card>
                <CardHeader>
                    <CardTitle>
                        <h2>Listing</h2>
                    </CardTitle>
                </CardHeader>
                <CardContent className="grid gap-4">
                    <TextField
                        label="Title"
                        help={`${chosen.title.length} of ${needed?.title_length ?? 80} characters. Only ${connection.name} shows this title. The price, stock, description, and pictures come from the product.`}
                        required
                        maxLength={needed?.title_length ?? 80}
                        value={chosen.title}
                        error={errors.title}
                        onChange={(title) => set({ title })}
                    />
                    <CategoryField
                        connectionId={connection.id}
                        title={chosen.title}
                        id={chosen.category_id}
                        name={chosen.category_name}
                        error={errors.category_id ?? requirementErrors.category}
                        onChange={(category) => {
                            set({ category_id: category.id, category_name: category.name, condition: '' });
                            load(category.id);
                        }}
                    />
                    {requirements.processing && (
                        <p role="status" className="text-sm text-muted-foreground">
                            Asking {connection.name} what it wants to know…
                        </p>
                    )}
                </CardContent>
            </Card>
            {needed && (
                <>
                    {needed.conditions.length > 0 && (
                        <Card>
                            <CardHeader>
                                <CardTitle>
                                    <h2>Condition</h2>
                                </CardTitle>
                            </CardHeader>
                            <CardContent className="grid gap-4 sm:grid-cols-2">
                                <SelectField
                                    label="Condition"
                                    className="sm:col-span-2"
                                    value={chosen.condition}
                                    error={errors.condition}
                                    options={[
                                        ['', 'Choose one'],
                                        ...needed.conditions.map(({ id, name }): [string, string] => [id, name]),
                                    ]}
                                    onChange={(id) => set({ condition: id })}
                                />
                                <Specifics
                                    fields={condition?.details ?? []}
                                    values={chosen.condition_details}
                                    onChange={(values) => set({ condition_details: values })}
                                />
                                {chosen.condition !== '' && chosen.condition !== 'NEW' && (
                                    <TextAreaField
                                        label="About its condition"
                                        help="Optional. Say what a buyer should know, such as a scratch."
                                        className="sm:col-span-2"
                                        rows={2}
                                        value={chosen.condition_note}
                                        onChange={(note) => set({ condition_note: note })}
                                    />
                                )}
                            </CardContent>
                        </Card>
                    )}
                    {specifics.length > 0 && (
                        <Card>
                            <CardHeader>
                                <CardTitle>
                                    <h2>Item details</h2>
                                </CardTitle>
                            </CardHeader>
                            <CardContent className="grid gap-4">
                                <div className="grid gap-4 sm:grid-cols-2">
                                    <Specifics
                                        fields={specifics.filter(filled)}
                                        values={chosen.specifics}
                                        onChange={(values) => set({ specifics: values })}
                                    />
                                </div>
                                {specifics.some((s) => !filled(s)) && (
                                    <details>
                                        <summary className="w-fit cursor-pointer rounded text-sm font-medium outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50">
                                            More details that help shoppers find it
                                        </summary>
                                        <div className="mt-4 grid gap-4 sm:grid-cols-2">
                                            <Specifics
                                                fields={specifics.filter((s) => !filled(s))}
                                                values={chosen.specifics}
                                                onChange={(values) => set({ specifics: values })}
                                            />
                                        </div>
                                    </details>
                                )}
                            </CardContent>
                        </Card>
                    )}
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>Shipping, returns, and other choices</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-4 sm:grid-cols-2">
                            <Specifics
                                fields={needed.terms ?? []}
                                values={chosen.terms}
                                onChange={(values) => set({ terms: values })}
                            />
                        </CardContent>
                    </Card>
                </>
            )}
            {(errors.listing ?? errors.variant_id) && (
                <p role="alert" className="text-sm text-destructive">
                    {errors.listing ?? errors.variant_id}
                </p>
            )}
            <Button disabled={form.processing || !needed || requirements.processing}>
                {offered ? 'Save changes' : `List on ${connection.name}`}
            </Button>
        </form>
    );
}

/** A value that a list doesn't have would look like nothing was chosen, and be refused. */
const withoutUnknown = (values: Record<string, string>, fields: Specific[] | null | undefined) =>
    Object.fromEntries(
        Object.entries(values).filter(([id, value]) => {
            const field = fields?.find((f) => f.id === id);
            const options = field?.options ?? [];

            return !field || field.free || field.several || !options.length || options.some((o) => o.id === value);
        }),
    );

const defaults = (fields: Specific[]) => Object.fromEntries(fields.map((f) => [f.id, f.default]));

function Specifics({
    fields,
    values,
    onChange,
}: {
    fields: Specific[];
    values: Record<string, string>;
    onChange: (values: Record<string, string>) => void;
}) {
    return fields.map((field) => (
        <SpecificField
            key={field.id}
            field={field}
            value={values[field.id] ?? ''}
            onChange={(value) => onChange({ ...values, [field.id]: value })}
        />
    ));
}

function SpecificField({
    field,
    value,
    onChange,
}: {
    field: Specific;
    value: string;
    onChange: (value: string) => void;
}) {
    const list = useId();
    const options = field.options ?? [];
    const label = field.required ? field.name : `${field.name} (optional)`;

    if (options.length > 0 && !field.free && !field.several) {
        return (
            <SelectField
                label={label}
                value={value}
                options={[
                    ['', field.required ? 'Choose one' : 'None'],
                    ...options.map(({ id, name }): [string, string] => [id, name]),
                ]}
                onChange={onChange}
            />
        );
    }

    return (
        <div>
            <TextField
                label={label}
                help={field.several ? 'Put semicolons between several.' : undefined}
                required={field.required}
                list={options.length > 0 ? list : undefined}
                autoComplete="off"
                value={value}
                onChange={onChange}
            />
            {options.length > 0 && (
                <datalist id={list}>
                    {options.map(({ id }) => (
                        <option key={id} value={id} />
                    ))}
                </datalist>
            )}
        </div>
    );
}

interface Category {
    id: string;
    name: string;
}

function CategoryField({
    connectionId,
    title,
    id,
    name,
    error,
    onChange,
}: {
    connectionId: number;
    title: string;
    id: string;
    name: string;
    error?: string;
    onChange: (category: Category) => void;
}) {
    const [text, setText] = useState('');
    const [searching, setSearching] = useState(id === '');
    const search = useHttp<Record<string, never>, Category[]>({});
    const searchErrors = search.errors as Record<string, string | undefined>;

    const find = () =>
        void search.get(
            `/admin/listings/${connectionId}/categories?search=${encodeURIComponent(text.trim() || title)}`,
        );

    if (!searching) {
        return (
            <div className="grid gap-1.5">
                <p className="text-sm font-medium">Category</p>
                <div className="flex flex-wrap items-center gap-3 text-sm">
                    <span>{name || id}</span>
                    <Button type="button" variant="outline" size="sm" onClick={() => setSearching(true)}>
                        Change
                    </Button>
                </div>
                {error && (
                    <p role="alert" className="text-xs text-destructive">
                        {error}
                    </p>
                )}
            </div>
        );
    }

    return (
        <div className="grid gap-3">
            <div className="flex items-end gap-2">
                <TextField
                    className="flex-1"
                    label="Category"
                    placeholder={title}
                    help="Describe the item in a few words. Without any, the title is used."
                    value={text}
                    error={searchErrors.category ?? error}
                    onChange={setText}
                    onKeyDown={(event) => {
                        if (event.key === 'Enter') {
                            event.preventDefault();
                            find();
                        }
                    }}
                />
                <Button type="button" variant="outline" className="mb-5" disabled={search.processing} onClick={find}>
                    {search.processing ? 'Searching' : 'Find'}
                </Button>
            </div>
            {search.response?.length === 0 && (
                <p className="text-sm text-muted-foreground">Nothing fits. Try other words.</p>
            )}
            {search.response && search.response.length > 0 && (
                <ul className="grid gap-1" aria-label="Categories">
                    {search.response.map((category) => (
                        <li key={category.id}>
                            <button
                                type="button"
                                className="w-full rounded-md border px-3 py-2 text-left text-sm outline-none hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50"
                                onClick={() => {
                                    setSearching(false);
                                    onChange(category);
                                }}
                            >
                                {category.name}
                            </button>
                        </li>
                    ))}
                </ul>
            )}
        </div>
    );
}
