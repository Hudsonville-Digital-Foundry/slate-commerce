import { router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Confirm, Empty, PageHeader, Pager, Status } from '@/components/admin';
import { CollectionRules } from '@/components/collection-rules';
import { SelectField, TextAreaField, TextField } from '@/components/field';
import { ProductPicker } from '@/components/marketing';
import { Picture } from '@/components/picture';
import { RichTextField } from '@/components/rich-text';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { type Collection, sorts } from '@/lib/collections';
import type { Paginated } from '@/types';

interface Member {
    id: number;
    title: string;
    status: string;
    thumbnail_url: string;
    picked: boolean;
}

interface Props {
    collection: Collection;
    /** Null for a collection that isn't saved yet. */
    products: Paginated<Member> | null;
    tags: string[];
}

export default function Edit({ collection, products, tags }: Props) {
    const isNew = collection.id === 0;
    const path = `/admin/collections/${collection.id}`;
    const form = useForm({
        title: collection.title,
        handle: collection.handle,
        description: collection.description,
        rules: collection.rules,
        any_rule: collection.any_rule,
        sort: collection.sort,
        image_url: collection.image_url,
        image_alt: collection.image_alt,
        seo_title: collection.seo_title,
        seo_description: collection.seo_description,
    });
    const { data } = form;
    const errors = form.errors as Record<string, string | undefined>;

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.submit(isNew ? 'post' : 'put', isNew ? '/admin/collections' : path, {
            preserveScroll: true,
            onSuccess: () => form.setDefaults(),
        });
    };

    return (
        <>
            <PageHeader
                saves
                ofStore
                title={isNew ? 'Add collection' : collection.title}
                back={{ href: '/admin/collections', label: 'Collections' }}
            >
                {!isNew && (
                    <Confirm label="Delete" question={`Delete ${collection.title}? Its products stay.`} href={path} />
                )}
                <Button form="collection" disabled={form.processing}>
                    Save
                </Button>
            </PageHeader>
            <div className="grid items-start gap-6 lg:grid-cols-3">
                <form id="collection" onSubmit={submit} className="contents">
                    <div className="grid min-w-0 gap-6 lg:col-span-2">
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
                                    help="Your site shows it above the products."
                                    value={data.description}
                                    error={errors.description}
                                    onChange={(description) => form.setData('description', description)}
                                />
                            </CardContent>
                        </Card>
                        <Card>
                            <CardHeader>
                                <CardTitle>
                                    <h2>Rules</h2>
                                </CardTitle>
                            </CardHeader>
                            <CardContent>
                                <CollectionRules
                                    rules={data.rules}
                                    anyRule={data.any_rule}
                                    tags={tags}
                                    error={errors.rules}
                                    onChange={(change) => form.setData((now) => ({ ...now, ...change }))}
                                />
                            </CardContent>
                        </Card>
                    </div>
                    <div className="grid min-w-0 gap-6 lg:row-span-2">
                        <Card>
                            <CardHeader>
                                <CardTitle>
                                    <h2>Order</h2>
                                </CardTitle>
                            </CardHeader>
                            <CardContent>
                                <SelectField
                                    label="Show products by"
                                    help="Shoppers see this order first. They can still choose another one."
                                    value={data.sort}
                                    options={sorts}
                                    error={errors.sort}
                                    onChange={(sort) => form.setData('sort', sort)}
                                />
                            </CardContent>
                        </Card>
                        <Card>
                            <CardHeader>
                                <CardTitle>
                                    <h2>Picture</h2>
                                </CardTitle>
                            </CardHeader>
                            <CardContent>
                                <Picture
                                    url={data.image_url}
                                    alt={data.image_alt}
                                    error={errors.image_url}
                                    onChange={(image) => form.setData((now) => ({ ...now, ...image }))}
                                />
                            </CardContent>
                        </Card>
                        <Card>
                            <CardHeader>
                                <CardTitle>
                                    <h2>Search engines</h2>
                                </CardTitle>
                            </CardHeader>
                            <CardContent className="grid gap-4">
                                <TextField
                                    label="Handle"
                                    help="The last part of its address. Leave it empty to use the title."
                                    value={data.handle}
                                    error={errors.handle}
                                    onChange={(handle) => form.setData('handle', handle)}
                                />
                                <TextField
                                    label="Title for search engines"
                                    help="Leave it empty to use the title."
                                    value={data.seo_title}
                                    error={errors.seo_title}
                                    onChange={(title) => form.setData('seo_title', title)}
                                />
                                <TextAreaField
                                    label="Description for search engines"
                                    rows={2}
                                    value={data.seo_description}
                                    error={errors.seo_description}
                                    onChange={(description) => form.setData('seo_description', description)}
                                />
                            </CardContent>
                        </Card>
                    </div>
                </form>
                {products && (
                    <div className="grid min-w-0 grid-cols-1 gap-4 lg:col-span-2">
                        <Products path={path} products={products} hasRules={collection.rules.length > 0} />
                    </div>
                )}
            </div>
        </>
    );
}

function Products({ path, products, hasRules }: { path: string; products: Paginated<Member>; hasRules: boolean }) {
    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>
                        {products.total === 1 ? '1 product' : `${products.total.toLocaleString()} products`} in this
                        collection
                    </h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid grid-cols-1 gap-4">
                <ProductPicker
                    title={hasRules ? "Add one that the rules don't find" : 'Add a product'}
                    onChoose={(product) =>
                        router.post(
                            `${path}/products`,
                            { product_id: product.id },
                            { preserveScroll: true, preserveState: true },
                        )
                    }
                />
                {products.data.length === 0 ? (
                    <Empty>
                        {hasRules ? 'No product fits the rules yet.' : 'Nothing here yet. Add a rule or a product.'}
                    </Empty>
                ) : (
                    <ul className="divide-y">
                        {products.data.map((product) => (
                            <li key={product.id} className="flex min-h-12 items-center gap-3 py-2 text-sm">
                                {product.thumbnail_url ? (
                                    <img
                                        src={product.thumbnail_url}
                                        alt=""
                                        className="size-8 shrink-0 rounded object-cover"
                                    />
                                ) : (
                                    <span className="size-8 shrink-0 rounded bg-muted" />
                                )}
                                <a
                                    href={`/admin/products/${product.id}`}
                                    className="min-w-0 flex-1 truncate underline-offset-4 hover:underline"
                                >
                                    {product.title}
                                </a>
                                {product.status !== 'active' && <Status value={product.status} />}
                                {product.picked && (
                                    <>
                                        {hasRules && <Badge variant="secondary">Picked by hand</Badge>}
                                        <Button
                                            type="button"
                                            variant="ghost"
                                            size="sm"
                                            aria-label={`Take out ${product.title}`}
                                            onClick={() =>
                                                router.delete(`${path}/products/${product.id}`, {
                                                    preserveScroll: true,
                                                    preserveState: true,
                                                })
                                            }
                                        >
                                            Take out
                                        </Button>
                                    </>
                                )}
                            </li>
                        ))}
                    </ul>
                )}
                <Pager page={products} />
            </CardContent>
        </Card>
    );
}
