import { Link, useForm, useHttp, usePage } from '@inertiajs/react';
import { ChevronDown, ChevronUp, ExternalLink, Trash2 } from 'lucide-react';
import { type FormEvent, useEffect, useId, useRef, useState } from 'react';

import { Confirm, Notice, PageHeader } from '@/components/admin';
import { CopyPhotos } from '@/components/copy-photos';
import { CheckField, MoneyField, SelectField, TextAreaField, TextField, WeightField } from '@/components/field';
import { FileButton, Gallery } from '@/components/gallery';
import { VariantFinder } from '@/components/lookups';
import { RichTextField } from '@/components/rich-text';
import { useStoreName } from '@/components/stores';
import { ListingBadge } from '@/components/sync';
import { AllVariants, OptionFields } from '@/components/variant-options';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { useCan } from '@/lib/access';
import type { Rule } from '@/lib/collections';
import { useMoney } from '@/lib/money';
import type { Listing, SyncConnection } from '@/lib/sync';
import { describePlan } from '@/lib/subscriptions';
import { formatBytes } from '@/lib/units';
import { addOption, type Choices, copyVariant, removed, removeOption, variantName } from '@/lib/variants';
import type { BundleItem, Download, Medium, Photo, ProductInput, SubscriptionPlan, VariantInput } from '@/types';

interface Props {
    product: ProductInput;
    collections: { id: number; title: string; store_id: number; rules: Rule[] }[];
    has_tax_codes: boolean;
    marketplaces: SyncConnection[];
    listings: Listing[];
    /** The plans that a product can have. Empty while subscriptions are switched off. */
    plans: SubscriptionPlan[];
    /** The IDs of one-of-a-kind variants that sold. */
    gone: number[];
    /** Whether this is a trading card, whose options Slate sets itself. */
    is_card: boolean;
}

const fill = (product: ProductInput): ProductInput => ({
    ...product,
    options: product.options ?? [],
    media: product.media ?? [],
});

export default function Edit({
    product,
    collections,
    has_tax_codes: hasTaxCodes,
    marketplaces,
    listings,
    plans,
    gone,
    is_card: isCard,
}: Props) {
    const { currency } = useMoney();
    const { stores = [] } = usePage().props;
    const storeName = useStoreName();
    const form = useForm<ProductInput>(fill(product));
    const errors = form.errors as Record<string, string | undefined>;
    const { data } = form;
    const [showsGone, setShowsGone] = useState(false);
    const sold = data.variants.filter(({ id }) => gone.includes(id)).length;

    // Rows that show everything about a variant. A shop with a single one sees it all anyway...
    const [open, setOpen] = useState<number[]>([]);
    const [priced, setPriced] = useState(0);
    const inRows = data.variants.length > 1;
    const leaving = removed(product.variants, data.variants);

    const submit = (event: FormEvent) => {
        event.preventDefault();

        form.transform((now) => ({ ...now, variants: now.variants.map((v) => ({ ...v, id: Math.max(0, v.id) })) }));

        // From here on, new variants go by the IDs they were saved with...
        const onSuccess = ({ props }: { props: unknown }) => {
            const { product: saved } = props as Partial<Props>;

            if (saved) {
                form.setData(fill(saved));
            }
        };

        if (product.id === 0) {
            form.post('/admin/products', { onSuccess });
        } else {
            form.put(`/admin/products/${product.id}`, { preserveScroll: true, onSuccess });
        }
    };

    // What the server said was about variants by their place, which may be another one now...
    const choose = (change: (now: Choices) => Partial<Choices>) => {
        form.clearErrors();
        form.setData((now) => ({ ...now, ...change(now) }));
    };

    const setVariant = (index: number, change: Partial<VariantInput>) =>
        form.setData(
            'variants',
            data.variants.map((variant, i) => (i === index ? { ...variant, ...change } : variant)),
        );
    const setPhotos = (index: number, change: (photos: Photo[]) => Photo[]) =>
        form.setData((now) => ({
            ...now,
            variants: now.variants.map((v, i) => (i === index ? { ...v, photos: change(v.photos ?? []) } : v)),
        }));

    // A variant can't show an image that the product doesn't have anymore...
    const setImages = (change: (images: Medium[]) => Medium[]) =>
        form.setData((now) => {
            const images = change(now.media);

            return {
                ...now,
                media: images,
                variants: now.variants.map((v) =>
                    images.some((image) => image.url === v.image_url) ? v : { ...v, image_url: '' },
                ),
            };
        });

    const addVariant = () => {
        const last = data.variants[data.variants.length - 1];

        if (last) {
            const added = {
                ...copyVariant(
                    data.variants,
                    last,
                    last.option_values.map(() => ''),
                ),
                one_of_a_kind: last.one_of_a_kind,
            };
            choose(({ variants }) => ({ variants: [...variants, added] }));
            setOpen([...open, added.id]);
        }
    };

    return (
        <form onSubmit={submit} className="space-y-6">
            <PageHeader
                saves
                title={product.id === 0 ? 'Add product' : product.title}
                back={{ href: '/admin/products', label: 'Products' }}
            >
                {product.id !== 0 && (
                    <Confirm
                        label="Delete"
                        question={`Delete ${product.title}? This can't be undone.`}
                        href={`/admin/products/${product.id}`}
                    />
                )}
                {product.id !== 0 && (
                    <Button asChild variant="outline">
                        <a href={`/admin/products/${product.id}/preview`} target="_blank" rel="noreferrer">
                            {product.status === 'active' ? 'View in shop' : 'Preview'}
                            <ExternalLink aria-hidden />
                            <span className="sr-only">(opens in a new tab)</span>
                        </a>
                    </Button>
                )}
                <Button disabled={form.processing}>Save</Button>
            </PageHeader>
            {form.hasErrors && (
                <p role="alert" className="rounded-lg border border-destructive/25 bg-danger-soft p-4 text-sm">
                    {Object.values(errors)[0]}
                </p>
            )}
            <div className="grid items-start gap-6 lg:grid-cols-3">
                <div className="grid gap-6 lg:col-span-2">
                    <Card>
                        <CardContent className="grid gap-4">
                            <TextField
                                label="Title"
                                required
                                value={data.title}
                                error={errors.title}
                                onChange={(title) => form.setData('title', title)}
                            />
                            <RichTextField
                                media="pictures"
                                html
                                label="Description"
                                value={data.description}
                                onChange={(description) => form.setData('description', description)}
                            />
                        </CardContent>
                    </Card>
                    <Gallery
                        media={data.media}
                        error={Object.entries(errors).find(([field]) => field.startsWith('media.'))?.[1]}
                        onChange={setImages}
                    />
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>Variants</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-6">
                            {data.options.map((option, index) => (
                                <OptionFields
                                    key={index}
                                    index={index}
                                    choices={data}
                                    saved={product.variants}
                                    error={errors.options}
                                    namesOnly={isCard}
                                    onName={(name) => form.setData('options', data.options.with(index, name))}
                                    onVariants={(variants) => choose(() => ({ variants }))}
                                    onRemove={
                                        data.options.length > 1 || !data.variants.some((v) => v.one_of_a_kind)
                                            ? () => choose((now) => removeOption(now, index))
                                            : undefined
                                    }
                                />
                            ))}
                            {data.options.length < 3 && (
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                    className="w-fit"
                                    onClick={() => choose(addOption)}
                                >
                                    Add option
                                </Button>
                            )}
                            {inRows && !isCard && (
                                <AllVariants
                                    choices={data}
                                    saved={product.variants}
                                    title={data.title}
                                    currency={currency}
                                    onChange={(variants) => choose(() => ({ variants }))}
                                    onPrice={(price) => {
                                        form.setData(
                                            'variants',
                                            data.variants.map((v) => (v.one_of_a_kind ? v : { ...v, price })),
                                        );
                                        setPriced(priced + 1);
                                    }}
                                />
                            )}
                            {leaving.length > 0 && (
                                <Notice>
                                    When you save, {nameSome(leaving.map((v) => variantName(v.option_values)))}{' '}
                                    {leaving.length === 1
                                        ? 'goes away, along with its stock'
                                        : 'go away, along with their stock'}
                                    . Orders that have {leaving.length === 1 ? 'it' : 'them'} stay as they are.
                                </Notice>
                            )}
                            {sold > 0 && (
                                <div className="flex flex-wrap items-center justify-between gap-2 text-sm text-muted-foreground">
                                    {sold === 1
                                        ? 'One copy sold, so it left your shop. It comes back if you put it in stock again.'
                                        : `${sold} copies sold, so they left your shop. They come back if you put them in stock again.`}
                                    <Button
                                        type="button"
                                        variant="outline"
                                        size="sm"
                                        onClick={() => setShowsGone(!showsGone)}
                                    >
                                        {showsGone ? 'Hide' : 'Show'} what sold
                                    </Button>
                                </div>
                            )}
                            {data.variants.map((variant, index) => {
                                const broken = hasError(errors, index);

                                if (!showsGone && gone.includes(variant.id) && !broken) {
                                    return null;
                                }

                                const shared = {
                                    variant,
                                    currency,
                                    onChange: (change: Partial<VariantInput>) => setVariant(index, change),
                                    onRemove: inRows
                                        ? () =>
                                              choose(({ variants }) => ({
                                                  variants: variants.filter(({ id }) => id !== variant.id),
                                              }))
                                        : undefined,
                                };
                                // An amount field keeps what was typed, so a price for all of them starts it over...
                                const key = `${variant.id}-${priced}`;

                                return inRows && !broken && !open.includes(variant.id) ? (
                                    <VariantRow key={key} {...shared} onOpen={() => setOpen([...open, variant.id])} />
                                ) : (
                                    <VariantFields
                                        key={key}
                                        {...shared}
                                        options={data.options}
                                        // The only variant takes its values from the options above it...
                                        hidesValues={!inRows && !isCard && !variant.one_of_a_kind}
                                        images={data.media.filter((image) => !image.video)}
                                        errors={errors}
                                        prefix={`variants.${index}`}
                                        onPhotos={(change) => setPhotos(index, change)}
                                        onClose={
                                            inRows && !broken
                                                ? () => setOpen(open.filter((id) => id !== variant.id))
                                                : undefined
                                        }
                                    />
                                );
                            })}
                            {data.options.length > 0 && (
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                    className="w-fit"
                                    onClick={addVariant}
                                >
                                    Add variant
                                </Button>
                            )}
                            {product.id !== 0 && (
                                <p className="text-sm text-muted-foreground">Change stock on the Inventory page.</p>
                            )}
                        </CardContent>
                    </Card>
                </div>
                <div className="grid gap-6">
                    <Card>
                        <CardContent className="grid gap-4">
                            <SelectField
                                label="Status"
                                help={
                                    product.id !== 0 && product.status !== 'active'
                                        ? 'Shoppers only see active products. Preview shows you what you saved last, and its link works for a week for anyone you send it to.'
                                        : 'Shoppers only see active products.'
                                }
                                value={data.status}
                                options={[
                                    ['draft', 'Draft'],
                                    ['active', 'Active'],
                                    ['archived', 'Archived'],
                                ]}
                                onChange={(status) => form.setData('status', status)}
                            />
                            <TextField
                                label="Vendor"
                                value={data.vendor}
                                onChange={(vendor) => form.setData('vendor', vendor)}
                            />
                            <TextField
                                label="Type"
                                value={data.product_type}
                                onChange={(type) => form.setData('product_type', type)}
                            />
                            <SelectField
                                label="Condition"
                                help="Google, Facebook, and the others ask for this when you list your products there. Slate goes by an option called Condition if the product has one. Otherwise it's new."
                                value={data.condition ?? ''}
                                error={errors.condition}
                                options={[
                                    ['', 'Let Slate work it out'],
                                    ['new', 'New'],
                                    ['used', 'Used'],
                                    ['refurbished', 'Refurbished'],
                                ]}
                                onChange={(condition) =>
                                    form.setData('condition', condition as ProductInput['condition'])
                                }
                            />
                            {hasTaxCodes && (
                                <TaxCodeField
                                    code={data.tax_code ?? ''}
                                    error={errors.tax_code}
                                    onChange={(code) => form.setData('tax_code', code)}
                                />
                            )}
                            <TagsField tags={data.tags} onChange={(tags) => form.setData('tags', tags)} />
                        </CardContent>
                    </Card>
                    {stores.length > 1 && (
                        <Card>
                            <CardHeader>
                                <CardTitle>
                                    <h2>Sold in</h2>
                                </CardTitle>
                                <p className="text-sm text-muted-foreground">
                                    They all sell from the same stock. The price is the same too, unless a store has its
                                    own price list.
                                </p>
                            </CardHeader>
                            <CardContent className="grid gap-3">
                                {stores.map(({ id, name }) => (
                                    <CheckField
                                        key={id}
                                        label={name}
                                        checked={data.store_ids.includes(id)}
                                        onChange={(checked) =>
                                            form.setData(
                                                'store_ids',
                                                checked
                                                    ? [...data.store_ids, id]
                                                    : data.store_ids.filter((other) => other !== id),
                                            )
                                        }
                                    />
                                ))}
                                {errors.store_ids && <p className="text-xs text-destructive">{errors.store_ids}</p>}
                            </CardContent>
                        </Card>
                    )}
                    {plans.length > 0 && (
                        <Card>
                            <CardHeader>
                                <CardTitle>
                                    <h2>Subscriptions</h2>
                                </CardTitle>
                                <p className="text-sm text-muted-foreground">
                                    How often shoppers can get this without ordering it again.
                                </p>
                            </CardHeader>
                            <CardContent className="grid gap-3">
                                {plans.map((plan) => (
                                    <CheckField
                                        key={plan.id}
                                        label={plan.name}
                                        help={describePlan(plan)}
                                        checked={data.plan_ids.includes(plan.id)}
                                        onChange={(checked) =>
                                            form.setData((now) => {
                                                const chosen = checked
                                                    ? [...now.plan_ids, plan.id]
                                                    : now.plan_ids.filter((other) => other !== plan.id);

                                                return {
                                                    ...now,
                                                    plan_ids: chosen,
                                                    subscription_only: now.subscription_only && chosen.length > 0,
                                                };
                                            })
                                        }
                                    />
                                ))}
                                {data.plan_ids.length > 0 && (
                                    <CheckField
                                        label="Only sell it as a subscription"
                                        checked={data.subscription_only}
                                        onChange={(only) => form.setData('subscription_only', only)}
                                    />
                                )}
                                {errors.plan_ids && <p className="text-xs text-destructive">{errors.plan_ids}</p>}
                            </CardContent>
                        </Card>
                    )}
                    {product.id !== 0 && marketplaces.length > 0 && (
                        <Marketplaces productId={product.id} marketplaces={marketplaces} listings={listings} />
                    )}
                    {collections.length > 0 && (
                        <Card>
                            <CardHeader>
                                <CardTitle>
                                    <h2>Collections</h2>
                                </CardTitle>
                            </CardHeader>
                            <CardContent className="grid gap-3">
                                {collections.some(({ rules }) => rules.length > 0) && (
                                    <p className="text-xs text-muted-foreground">
                                        Collections with rules find this product by themselves when it fits. Check one
                                        to have it there anyway.
                                    </p>
                                )}
                                {collections.map(({ id, title, store_id: storeId, rules }) => (
                                    <CheckField
                                        key={id}
                                        help={rules.length > 0 ? 'Has rules' : undefined}
                                        label={storeName(storeId) ? `${title} (${storeName(storeId)})` : title}
                                        checked={data.collection_ids.includes(id)}
                                        onChange={(checked) =>
                                            form.setData(
                                                'collection_ids',
                                                checked
                                                    ? [...data.collection_ids, id]
                                                    : data.collection_ids.filter((other) => other !== id),
                                            )
                                        }
                                    />
                                ))}
                            </CardContent>
                        </Card>
                    )}
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>Search engines</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-4">
                            <TextField
                                label="Handle"
                                help="The last part of the product's address."
                                value={data.handle}
                                error={errors.handle}
                                onChange={(handle) => form.setData('handle', handle)}
                            />
                            <TextField
                                label="Title"
                                value={data.seo_title}
                                onChange={(title) => form.setData('seo_title', title)}
                            />
                            <TextAreaField
                                label="Description"
                                value={data.seo_description}
                                onChange={(text) => form.setData('seo_description', text)}
                            />
                        </CardContent>
                    </Card>
                </div>
            </div>
        </form>
    );
}

/** Names a few things in a sentence, such as "S / Red, S / Blue, and 4 more". */
function nameSome(names: string[]) {
    const shown = names.length > 4 ? [...names.slice(0, 3), `${names.length - 3} more`] : names;

    return new Intl.ListFormat('en-US').format(shown);
}

/** Whether something is wrong with a variant, so that it can't stay out of sight. */
function hasError(errors: Record<string, string | undefined>, index: number) {
    return Object.keys(errors).some((field) => field.startsWith(`variants.${index}.`));
}

function Marketplaces({
    productId,
    marketplaces,
    listings,
}: {
    productId: number;
    marketplaces: SyncConnection[];
    listings: Listing[];
}) {
    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Marketplaces</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4">
                {marketplaces.map(({ id, name }) => {
                    const here = listings.filter((listing) => listing.connection_id === id);
                    const first = here.find((listing) => listing.status === 'refused') ?? here[0];
                    const query = first?.variant_id ? `?variant=${first.variant_id}` : '';

                    return (
                        <div key={id} className="flex flex-wrap items-center justify-between gap-2">
                            <span className="flex items-center gap-2 text-sm font-medium">
                                {name}
                                {first && <ListingBadge status={first.status} />}
                            </span>
                            <Button asChild variant="outline" size="sm">
                                <Link href={`/admin/products/${productId}/listings/${id}${query}`}>
                                    {first ? 'Open listing' : `List on ${name}`}
                                </Link>
                            </Button>
                        </div>
                    );
                })}
            </CardContent>
        </Card>
    );
}

interface VariantRowProps {
    variant: VariantInput;
    currency: string;
    onChange: (change: Partial<VariantInput>) => void;
    onRemove?: () => void;
    onOpen: () => void;
}

/** The short version of a variant, for a list of many. */
function VariantRow({ variant, currency, onChange, onRemove, onOpen }: VariantRowProps) {
    const name = variantName(variant.option_values) || 'New variant';

    return (
        <div
            role="group"
            aria-label={name}
            className="grid grid-cols-2 items-end gap-3 rounded-md border p-3 sm:grid-cols-[minmax(0,1fr)_8rem_12rem_auto]"
        >
            <p className="col-span-2 self-center text-sm font-medium break-words sm:col-span-1">{name}</p>
            <MoneyField
                label="Price"
                currency={currency}
                value={variant.price}
                onChange={(price) => onChange({ price })}
            />
            <TextField label="SKU" value={variant.sku} onChange={(sku) => onChange({ sku })} />
            <div className="col-span-2 flex justify-end sm:col-span-1">
                <Button type="button" variant="ghost" size="icon" aria-label={`More about ${name}`} onClick={onOpen}>
                    <ChevronDown />
                </Button>
                <Button type="button" variant="ghost" size="icon" aria-label={`Remove ${name}`} onClick={onRemove}>
                    <Trash2 />
                </Button>
            </div>
        </div>
    );
}

interface VariantFieldsProps {
    variant: VariantInput;
    options: string[];
    hidesValues: boolean;
    images: Medium[];
    currency: string;
    errors: Record<string, string | undefined>;
    prefix: string;
    onChange: (change: Partial<VariantInput>) => void;
    onPhotos: (change: (photos: Photo[]) => Photo[]) => void;
    onRemove?: () => void;
    onClose?: () => void;
}

function VariantFields({
    variant,
    options,
    hidesValues,
    images,
    currency,
    errors,
    prefix,
    onChange,
    onPhotos,
    onRemove,
    onClose,
}: VariantFieldsProps) {
    const can = useCan();
    const isBundle = !!variant.bundle?.length;

    return (
        <fieldset className="grid gap-4 rounded-md border p-4 sm:grid-cols-2">
            <legend className="px-1 text-sm font-medium">
                {variant.option_values.filter(Boolean).join(' / ') || 'Default'}
            </legend>
            {(hidesValues ? [] : options).map((option, index) => (
                <TextField
                    key={index}
                    label={option || `Option ${index + 1}`}
                    required
                    value={variant.option_values[index] ?? ''}
                    error={errors[`${prefix}.option_values`]}
                    onChange={(value) =>
                        onChange({ option_values: variant.option_values.map((v, i) => (i === index ? value : v)) })
                    }
                />
            ))}
            <MoneyField
                label="Price"
                currency={currency}
                value={variant.price}
                error={errors[`${prefix}.price`]}
                onChange={(price) => onChange({ price })}
            />
            <MoneyField
                label="Price before a sale"
                currency={currency}
                optional
                value={variant.compare_at_price}
                onChange={(amount) => onChange({ compare_at_price: amount })}
            />
            {can('costs.view') && (
                <MoneyField
                    label="What it costs you"
                    help={
                        isBundle
                            ? "Leave it empty to add up what's in the bundle. Shoppers never see this."
                            : 'For reports about your profit. Shoppers never see this.'
                    }
                    currency={currency}
                    optional
                    value={variant.cost ?? null}
                    error={errors[`${prefix}.cost`]}
                    onChange={(cost) => onChange({ cost })}
                />
            )}
            <TextField label="SKU" value={variant.sku} onChange={(sku) => onChange({ sku })} />
            <TextField label="Barcode" value={variant.barcode} onChange={(barcode) => onChange({ barcode })} />
            {!isBundle && variant.requires_shipping && (
                <WeightField
                    label="Weight"
                    help="Delivery rates can depend on it."
                    value={variant.weight_grams}
                    error={errors[`${prefix}.weight_grams`]}
                    onChange={(weight) => onChange({ weight_grams: weight ?? 0 })}
                />
            )}
            {options.length > 0 && images.length > 0 && (
                <VariantImage
                    images={images}
                    value={variant.image_url}
                    onChange={(url) => onChange({ image_url: url })}
                />
            )}
            <BundleFields
                items={variant.bundle ?? []}
                errors={errors}
                prefix={`${prefix}.bundle`}
                onChange={(bundle) => onChange({ bundle })}
            />
            <div className="grid gap-3 sm:col-span-2 sm:grid-cols-3">
                {!isBundle && (
                    <>
                        <CheckField
                            label="Count stock"
                            checked={variant.track_inventory}
                            onChange={(checked) => onChange({ track_inventory: checked })}
                        />
                        <CheckField
                            label="Needs delivery"
                            checked={variant.requires_shipping}
                            onChange={(checked) => onChange({ requires_shipping: checked })}
                        />
                    </>
                )}
                <CheckField
                    label="Charge tax"
                    checked={variant.taxable}
                    onChange={(taxable) => onChange({ taxable })}
                />
            </div>
            {!isBundle && variant.track_inventory && !variant.one_of_a_kind && (
                <div className="sm:col-span-2">
                    <CheckField
                        label="Make more when it runs out"
                        help="Orders use up your stock first. After that, shoppers can still buy it, and they see that it's made to order."
                        checked={variant.made_to_order}
                        onChange={(checked) => onChange({ made_to_order: checked })}
                    />
                </div>
            )}
            {!isBundle && (variant.track_inventory || variant.one_of_a_kind) && (
                <div className="sm:col-span-2">
                    <CheckField
                        label="One of a kind"
                        help="There's no other like it, such as a graded card or a used console. It leaves your shop when it sells, and comes back if it's returned."
                        checked={variant.one_of_a_kind}
                        onChange={(checked) => onChange({ one_of_a_kind: checked })}
                    />
                </div>
            )}
            {variant.one_of_a_kind && (
                <CopyPhotos
                    photos={variant.photos ?? []}
                    name={variant.option_values.filter(Boolean).join(' / ') || 'this copy'}
                    error={Object.entries(errors).find(([field]) => field.startsWith(`${prefix}.photos`))?.[1]}
                    onChange={onPhotos}
                />
            )}
            <Downloads
                downloads={variant.downloads ?? []}
                error={errors[`${prefix}.downloads`]}
                onChange={(downloads) => onChange({ downloads })}
            />
            <div className="flex flex-wrap justify-between gap-2 sm:col-span-2">
                {onRemove && (
                    <Button type="button" variant="ghost" size="sm" className="text-destructive" onClick={onRemove}>
                        Remove variant
                    </Button>
                )}
                {onClose && (
                    <Button type="button" variant="ghost" size="sm" onClick={onClose}>
                        <ChevronUp />
                        Show less
                    </Button>
                )}
            </div>
        </fieldset>
    );
}

function BundleFields({
    items,
    errors,
    prefix,
    onChange,
}: {
    items: BundleItem[];
    errors: Record<string, string | undefined>;
    prefix: string;
    onChange: (items: BundleItem[]) => void;
}) {
    const { money } = useMoney();
    const [open, setOpen] = useState(false);

    if (items.length === 0 && !open) {
        return (
            <Button
                type="button"
                variant="outline"
                size="sm"
                className="w-fit sm:col-span-2"
                onClick={() => setOpen(true)}
            >
                Make this a bundle
            </Button>
        );
    }

    const separately = items.reduce((sum, item) => sum + item.price * item.quantity, 0);

    return (
        <fieldset className="grid gap-3 sm:col-span-2">
            <legend className="mb-1.5 text-sm font-medium">What's in the bundle</legend>
            <p className="text-xs text-muted-foreground">
                When you sell one of these, the stock comes from the products you add here. Stock, delivery, and weight
                follow from them too.
            </p>
            {items.map((item, index) => {
                const name = [item.title, item.variant_title].filter(Boolean).join(', ');

                return (
                    <div key={item.variant_id} className="flex items-start gap-3">
                        <div className="min-w-0 flex-1 text-sm">
                            <Link
                                href={`/admin/products/${item.product_id}`}
                                className="font-medium underline-offset-4 hover:underline"
                            >
                                {name}
                            </Link>
                            <p className="text-muted-foreground">
                                {[item.sku, `${money(item.price)} each`].filter(Boolean).join(', ')}
                            </p>
                            {errors[`${prefix}.${index}`] && (
                                <p role="alert" className="text-destructive">
                                    {errors[`${prefix}.${index}`]}
                                </p>
                            )}
                        </div>
                        <Input
                            type="number"
                            min={1}
                            max={1000}
                            required
                            className="w-20"
                            aria-label={`How many of ${name}`}
                            value={item.quantity || ''}
                            onChange={(event) =>
                                onChange(
                                    items.map((other, i) =>
                                        i === index
                                            ? { ...other, quantity: Math.round(Number(event.target.value)) }
                                            : other,
                                    ),
                                )
                            }
                        />
                        <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            aria-label={`Take ${name} out of the bundle`}
                            onClick={() => onChange(items.filter((_, i) => i !== index))}
                        >
                            <Trash2 />
                        </Button>
                    </div>
                );
            })}
            {items.length > 0 && (
                <p className="text-sm text-muted-foreground tabular-nums">
                    Bought separately, that's {money(separately)}.
                </p>
            )}
            <VariantFinder
                nothing="No product matches. Another bundle can't go in here."
                onChoose={(found) => {
                    if (!items.some((item) => item.variant_id === found.id)) {
                        onChange([
                            ...items,
                            {
                                variant_id: found.id,
                                quantity: 1,
                                product_id: found.product_id,
                                title: found.title,
                                variant_title: found.variant,
                                sku: found.sku,
                                price: found.price,
                            },
                        ]);
                    }
                }}
            />
            {errors[prefix] && (
                <p role="alert" className="text-sm text-destructive">
                    {errors[prefix]}
                </p>
            )}
        </fieldset>
    );
}

function VariantImage({
    images,
    value,
    onChange,
}: {
    images: Medium[];
    value: string;
    onChange: (url: string) => void;
}) {
    const name = useId();

    return (
        <fieldset className="sm:col-span-2">
            <legend className="mb-1.5 text-sm font-medium">Image</legend>
            <div className="flex flex-wrap gap-2">
                {[{ url: '', alt: '', thumbnail_url: '' }, ...images].map((image, index) => (
                    <label
                        key={image.url}
                        className="grid size-14 cursor-pointer place-items-center overflow-hidden rounded-md border text-xs text-muted-foreground has-checked:border-brand-strong has-checked:ring-1 has-checked:ring-brand-strong has-focus-visible:ring-2 has-focus-visible:ring-ring"
                    >
                        <input
                            type="radio"
                            name={name}
                            className="sr-only"
                            aria-label={index === 0 ? 'No image of its own' : image.alt || `Image ${index}`}
                            checked={value === image.url}
                            onChange={() => onChange(image.url)}
                        />
                        {index === 0 ? (
                            'None'
                        ) : (
                            <img src={image.thumbnail_url} alt="" className="size-full object-cover" />
                        )}
                    </label>
                ))}
            </div>
        </fieldset>
    );
}

function Downloads({
    downloads,
    error,
    onChange,
}: {
    downloads: Download[];
    error?: string;
    onChange: (downloads: Download[]) => void;
}) {
    const upload = useHttp<{ file: File | null }, Download>({ file: null });
    // The list can change while a large file is on its way...
    const latest = useRef(downloads);
    latest.current = downloads;

    const send = (file: File | undefined, save: (sent: Download) => Download[]) => {
        if (file) {
            upload.transform(() => ({ file }));
            void upload.post('/admin/products/downloads', { onSuccess: (sent) => onChange(save(sent)) });
        }
    };

    const problem = upload.errors.file ?? error;

    return (
        <fieldset className="grid gap-3 sm:col-span-2">
            <legend className="mb-1.5 text-sm font-medium">Files to download</legend>
            {downloads.length === 0 && (
                <p className="text-xs text-muted-foreground">
                    Shoppers get these when they have paid, such as an e-book or a pattern.
                </p>
            )}
            {downloads.map((download, index) => (
                <div key={download.id || download.file} className="flex flex-wrap items-end gap-2">
                    <TextField
                        className="min-w-48 flex-1"
                        label="File name"
                        help={download.file ? formatBytes(download.size) : undefined}
                        error={download.file ? undefined : "This file is missing, so shoppers can't get it. Upload it."}
                        required
                        maxLength={200}
                        value={download.name}
                        onChange={(name) => onChange(downloads.map((d, i) => (i === index ? { ...d, name } : d)))}
                    />
                    <div className="mb-5 flex items-center gap-1">
                        <FileButton
                            label={download.file ? 'Replace' : 'Upload'}
                            busy={upload.processing}
                            onChoose={(file) =>
                                send(file, ({ file: path, size }) =>
                                    latest.current.map((d) =>
                                        d.id === download.id && d.file === download.file
                                            ? { ...d, file: path, size }
                                            : d,
                                    ),
                                )
                            }
                        />
                        <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            aria-label={`Remove ${download.name}`}
                            onClick={() => onChange(downloads.filter((_, i) => i !== index))}
                        >
                            <Trash2 />
                        </Button>
                    </div>
                </div>
            ))}
            <FileButton
                label={upload.processing ? `Uploading ${upload.progress?.percentage ?? 0}%` : 'Add file'}
                busy={upload.processing}
                onChoose={(file) => send(file, (sent) => [...latest.current, sent])}
            />
            {problem && (
                <p role="alert" className="text-sm text-destructive">
                    {problem}
                </p>
            )}
        </fieldset>
    );
}

interface TaxCode {
    id: string;
    name: string;
    description: string;
}

/** Says what kind of goods a product is, in the words of the store's tax service. */
function TaxCodeField({ code, error, onChange }: { code: string; error?: string; onChange: (code: string) => void }) {
    const { get, response, processing } = useHttp<Record<string, never>, TaxCode[]>({});
    const list = useId();
    const codes = response ?? [];
    const chosen = codes.find(({ id }) => id === code);

    useEffect(() => {
        void get('/admin/tax-codes');
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    return (
        <>
            <TextField
                label="Tax code"
                help={
                    chosen
                        ? `${chosen.name}. ${chosen.description}`
                        : processing
                          ? 'Loading the list…'
                          : 'Food, clothing and some other goods are taxed differently in some states. Type to search, or leave it empty for your usual kind.'
                }
                list={list}
                placeholder="Type to search"
                autoComplete="off"
                value={code}
                error={error}
                onChange={onChange}
            />
            <datalist id={list}>
                {codes.map(({ id, name }) => (
                    <option key={id} value={id}>
                        {name}
                    </option>
                ))}
            </datalist>
        </>
    );
}

function TagsField({ tags, onChange }: { tags: string[]; onChange: (tags: string[]) => void }) {
    return (
        <TextField
            label="Tags"
            help="Separate tags with commas."
            defaultValue={undefined}
            value={tags.join(',')}
            onChange={(text) => onChange(text === '' ? [] : text.split(',').map((tag) => tag.trimStart()))}
        />
    );
}
