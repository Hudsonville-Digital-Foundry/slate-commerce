import { useForm, useHttp } from '@inertiajs/react';
import { ArrowLeft, Trash2 } from 'lucide-react';
import type { FormEvent } from 'react';

import { Confirm, PageHeader } from '@/components/admin';
import { CheckField, MoneyField, SelectField, TextAreaField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useMoney } from '@/lib/money';
import type { ProductInput, VariantInput } from '@/types';

interface Props {
    product: ProductInput;
    collections: { id: number; title: string }[];
}

export default function Edit({ product, collections }: Props) {
    const { currency } = useMoney();
    const form = useForm<ProductInput>({ ...product, options: product.options ?? [], images: product.images ?? [] });
    const errors = form.errors as Record<string, string | undefined>;
    const { data } = form;

    const submit = (event: FormEvent) => {
        event.preventDefault();

        if (product.id === 0) {
            form.post('/admin/products');
        } else {
            form.put(`/admin/products/${product.id}`, { preserveScroll: true });
        }
    };

    const setVariant = (index: number, change: Partial<VariantInput>) =>
        form.setData(
            'variants',
            data.variants.map((variant, i) => (i === index ? { ...variant, ...change } : variant)),
        );

    // Every variant keeps one value for each option...
    const addOption = () =>
        form.setData((now) => ({
            ...now,
            options: [...now.options, ''],
            variants: now.variants.map((v) => ({ ...v, option_values: [...v.option_values, ''] })),
        }));
    const removeOption = (index: number) =>
        form.setData((now) => ({
            ...now,
            options: now.options.filter((_, i) => i !== index),
            variants: now.variants.map((v) => ({ ...v, option_values: v.option_values.filter((_, i) => i !== index) })),
        }));
    const addVariant = () => {
        const last = data.variants[data.variants.length - 1];

        if (last) {
            form.setData('variants', [
                ...data.variants,
                { ...last, id: 0, sku: '', barcode: '', option_values: last.option_values.map(() => '') },
            ]);
        }
    };

    return (
        <form onSubmit={submit} className="space-y-6">
            <PageHeader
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
                            <TextAreaField
                                label="Description"
                                help="HTML is allowed."
                                rows={6}
                                value={data.description}
                                onChange={(description) => form.setData('description', description)}
                            />
                        </CardContent>
                    </Card>
                    <Images images={data.images} onChange={(images) => form.setData('images', images)} />
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>Variants</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-6">
                            {data.options.map((option, index) => (
                                <div key={index} className="flex items-end gap-2">
                                    <TextField
                                        className="flex-1"
                                        label={`Option ${index + 1}`}
                                        placeholder="Size, color or material"
                                        required
                                        value={option}
                                        error={errors.options}
                                        onChange={(name) =>
                                            form.setData(
                                                'options',
                                                data.options.map((o, i) => (i === index ? name : o)),
                                            )
                                        }
                                    />
                                    {(data.variants.length === 1 || data.options.length > 1) && (
                                        <Button
                                            type="button"
                                            variant="ghost"
                                            size="icon"
                                            aria-label={`Remove option ${index + 1}`}
                                            onClick={() => removeOption(index)}
                                        >
                                            <Trash2 />
                                        </Button>
                                    )}
                                </div>
                            ))}
                            {data.options.length < 3 && (
                                <Button type="button" variant="outline" size="sm" className="w-fit" onClick={addOption}>
                                    Add option
                                </Button>
                            )}
                            {data.variants.map((variant, index) => (
                                <VariantFields
                                    key={variant.id || `new-${index}`}
                                    variant={variant}
                                    options={data.options}
                                    currency={currency}
                                    errors={errors}
                                    prefix={`variants.${index}`}
                                    onChange={(change) => setVariant(index, change)}
                                    onRemove={
                                        data.variants.length > 1
                                            ? () =>
                                                  form.setData(
                                                      'variants',
                                                      data.variants.filter((_, i) => i !== index),
                                                  )
                                            : undefined
                                    }
                                />
                            ))}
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
                                help="Shoppers only see active products."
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
                            <TagsField tags={data.tags} onChange={(tags) => form.setData('tags', tags)} />
                        </CardContent>
                    </Card>
                    {collections.length > 0 && (
                        <Card>
                            <CardHeader>
                                <CardTitle>
                                    <h2>Collections</h2>
                                </CardTitle>
                            </CardHeader>
                            <CardContent className="grid gap-3">
                                {collections.map(({ id, title }) => (
                                    <CheckField
                                        key={id}
                                        label={title}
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

interface VariantFieldsProps {
    variant: VariantInput;
    options: string[];
    currency: string;
    errors: Record<string, string | undefined>;
    prefix: string;
    onChange: (change: Partial<VariantInput>) => void;
    onRemove?: () => void;
}

function VariantFields({ variant, options, currency, errors, prefix, onChange, onRemove }: VariantFieldsProps) {
    return (
        <fieldset className="grid gap-4 rounded-md border p-4 sm:grid-cols-2">
            <legend className="px-1 text-sm font-medium">
                {variant.option_values.filter(Boolean).join(' / ') || 'Default'}
            </legend>
            {options.map((option, index) => (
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
            <TextField label="SKU" value={variant.sku} onChange={(sku) => onChange({ sku })} />
            <TextField label="Barcode" value={variant.barcode} onChange={(barcode) => onChange({ barcode })} />
            <div className="grid gap-3 sm:col-span-2 sm:grid-cols-3">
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
                <CheckField
                    label="Charge tax"
                    checked={variant.taxable}
                    onChange={(taxable) => onChange({ taxable })}
                />
            </div>
            {onRemove && (
                <Button type="button" variant="ghost" size="sm" className="w-fit text-destructive" onClick={onRemove}>
                    Remove variant
                </Button>
            )}
        </fieldset>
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

type Images = ProductInput['images'];

function Images({ images, onChange }: { images: Images; onChange: (images: Images) => void }) {
    const upload = useHttp<{ image: File | null }, { url: string }>({ image: null });

    const add = (file: File | undefined) => {
        if (file) {
            upload.transform(() => ({ image: file }));
            void upload.post('/admin/products/images', {
                onSuccess: ({ url }) => onChange([...images, { url, alt: '' }]),
            });
        }
    };

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Images</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4">
                {images.map((image, index) => (
                    <div key={image.url} className="flex items-end gap-3">
                        <img src={image.url} alt="" className="size-16 rounded border object-cover" />
                        <TextField
                            className="flex-1"
                            label="What the image shows"
                            value={image.alt}
                            onChange={(alt) => onChange(images.map((i) => (i === image ? { ...i, alt } : i)))}
                        />
                        {index > 0 && (
                            <Button
                                type="button"
                                variant="ghost"
                                size="icon"
                                aria-label="Make this the first image"
                                onClick={() => onChange([image, ...images.filter((i) => i !== image)])}
                            >
                                <ArrowLeft />
                            </Button>
                        )}
                        <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            aria-label="Remove image"
                            onClick={() => onChange(images.filter((i) => i !== image))}
                        >
                            <Trash2 />
                        </Button>
                    </div>
                ))}
                <label className="w-fit cursor-pointer rounded-md border px-3 py-1.5 text-sm font-medium shadow-xs focus-within:ring-[3px] focus-within:ring-ring/50 hover:bg-accent">
                    {upload.processing ? 'Uploading' : 'Add image'}
                    <input
                        type="file"
                        accept="image/jpeg,image/png,image/webp,image/gif,image/avif"
                        className="sr-only"
                        disabled={upload.processing}
                        onChange={(event) => {
                            add(event.target.files?.[0]);
                            event.target.value = '';
                        }}
                    />
                </label>
                {upload.errors.image && (
                    <p role="alert" className="text-sm text-destructive">
                        {upload.errors.image}
                    </p>
                )}
            </CardContent>
        </Card>
    );
}
