import { useForm, useHttp } from '@inertiajs/react';
import { Plus, X } from 'lucide-react';
import { type FormEvent, useState } from 'react';

import { Confirm, EditDialog, Empty, PageHeader, Pager } from '@/components/admin';
import { MoneyField, TextField } from '@/components/field';
import { ProductPicker } from '@/components/marketing';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { PriceListForm } from '@/components/wholesale';
import { useMoney } from '@/lib/money';
import {
    describeList,
    describeQuantities,
    type ListedProduct,
    type ListedVariant,
    type PriceList as List,
    type Tier,
} from '@/lib/wholesale';
import type { Paginated } from '@/types';

interface Props {
    price_list: List;
    products: ListedProduct[];
    page: Paginated<unknown>;
}

export default function PriceList({ price_list: list, products, page }: Props) {
    const { money } = useMoney();
    const path = `/admin/wholesale/price-lists/${list.id}`;

    const pricesOf = ({ tiers }: ListedVariant) =>
        tiers
            .map(({ quantity, price }, index) => (index === 0 ? money(price) : `${money(price)} from ${quantity}`))
            .join(', ');

    return (
        <>
            <PageHeader
                title={list.name}
                description={describeList(list)}
                back={{ href: '/admin/wholesale/price-lists', label: 'Price lists' }}
            >
                <Confirm label="Delete" question={`Delete ${list.name}?`} href={path} />
            </PageHeader>
            <div className="grid items-start gap-6 lg:grid-cols-3">
                <Card className="lg:col-span-2">
                    <CardHeader className="flex flex-wrap items-center justify-between gap-2">
                        <CardTitle>
                            <h2>Products with their own prices or cases</h2>
                        </CardTitle>
                        <EditDialog
                            title="Add a product"
                            trigger={
                                <Button variant="outline" size="sm">
                                    Add product
                                </Button>
                            }
                        >
                            {(close) => <AddProduct path={path} close={close} />}
                        </EditDialog>
                    </CardHeader>
                    <CardContent className="grid gap-4">
                        {products.length === 0 ? (
                            <Empty>
                                Every product follows the percentage. Add a product to set a price, or to sell it by the
                                case.
                            </Empty>
                        ) : (
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>Product</TableHead>
                                        <TableHead>Price each</TableHead>
                                        <TableHead>
                                            <span className="sr-only">Actions</span>
                                        </TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {products.map((product) => (
                                        <TableRow key={product.id}>
                                            <TableCell className="align-top font-medium whitespace-normal">
                                                {product.title}
                                            </TableCell>
                                            <TableCell className="whitespace-normal">
                                                <ul className="grid gap-2">
                                                    {product.variants.map((variant) => (
                                                        <li key={variant.variant_id}>
                                                            {product.variants.length > 1 && (
                                                                <span className="font-medium">{variant.title}: </span>
                                                            )}
                                                            <span className="tabular-nums">{pricesOf(variant)}</span>{' '}
                                                            <s className="text-muted-foreground tabular-nums">
                                                                {money(variant.usual_price)}
                                                            </s>
                                                            <span className="block text-xs text-muted-foreground">
                                                                {describeQuantities(variant)}
                                                            </span>
                                                        </li>
                                                    ))}
                                                </ul>
                                            </TableCell>
                                            <TableCell className="text-right align-top">
                                                <EditDialog
                                                    title={product.title}
                                                    trigger={
                                                        <Button variant="ghost" size="sm">
                                                            Edit
                                                        </Button>
                                                    }
                                                >
                                                    {(close) => (
                                                        <ProductForm path={path} product={product} close={close} />
                                                    )}
                                                </EditDialog>
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        )}
                        <Pager page={page} />
                    </CardContent>
                </Card>
                <Card>
                    <CardContent>
                        <PriceListForm list={list} />
                    </CardContent>
                </Card>
            </div>
        </>
    );
}

function AddProduct({ path, close }: { path: string; close: () => void }) {
    const [product, setProduct] = useState<ListedProduct | null>(null);
    const http = useHttp<Record<string, never>, ListedProduct>({});

    return product ? (
        <ProductForm path={path} product={product} close={close} />
    ) : (
        <ProductPicker
            title=""
            onChoose={({ id }) => void http.get(`${path}/products/${id}`, { onSuccess: setProduct })}
        />
    );
}

type Item = Pick<ListedVariant, 'variant_id' | 'minimum_quantity' | 'case_quantity' | 'prices'>;

function ProductForm({ path, product, close }: { path: string; product: ListedProduct; close: () => void }) {
    const { currency, money } = useMoney();
    const form = useForm({
        items: product.variants.map(({ variant_id, minimum_quantity, case_quantity, prices }): Item => ({
            variant_id,
            minimum_quantity,
            case_quantity,
            prices,
        })),
    });
    const { items } = form.data;
    const errors = form.errors as Record<string, string | undefined>;
    // Remounts the money fields, which keep what was typed...
    const [copies, setCopies] = useState(0);

    const change = (index: number, values: Partial<Item>) =>
        form.setData(
            'items',
            items.map((item, i) => (i === index ? { ...item, ...values } : item)),
        );
    const setTier = (index: number, at: number, values: Partial<Tier>) =>
        change(index, {
            prices: items[index]?.prices.map((tier, i) => (i === at ? { ...tier, ...values } : tier)) ?? [],
        });

    const copyFirst = () => {
        const [first] = items;

        if (first) {
            form.setData(
                'items',
                items.map(({ variant_id }) => ({ ...first, variant_id })),
            );
            setCopies((n) => n + 1);
        }
    };

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(`${path}/products/${product.id}`, { preserveScroll: true, onSuccess: close });
    };

    return (
        <form onSubmit={submit} className="grid gap-6">
            {product.variants.map((variant, index) => {
                const item = items[index];

                return (
                    item && (
                        <fieldset key={`${variant.variant_id}-${copies}`} className="grid gap-3">
                            <legend className="mb-2 text-sm font-medium">
                                {product.variants.length > 1 ? variant.title : product.title}
                                <span className="font-normal text-muted-foreground">
                                    {' '}
                                    usually {money(variant.usual_price)}
                                </span>
                            </legend>
                            <div className="grid grid-cols-2 gap-3">
                                <TextField
                                    label="Units in a case"
                                    type="number"
                                    min={1}
                                    value={String(item.case_quantity)}
                                    onChange={(value) => change(index, { case_quantity: Number(value) })}
                                />
                                <TextField
                                    label="Smallest quantity"
                                    help="In units"
                                    type="number"
                                    min={1}
                                    value={String(item.minimum_quantity)}
                                    onChange={(value) => change(index, { minimum_quantity: Number(value) })}
                                />
                            </div>
                            {item.prices.length === 0 && (
                                <p className="text-sm text-muted-foreground">
                                    {money(variant.otherwise_price)} each, from the percentage.
                                </p>
                            )}
                            {item.prices.map((tier, at) => (
                                <div key={at} className="grid grid-cols-[1fr_1fr_auto] items-end gap-3">
                                    <TextField
                                        label="From this many units"
                                        type="number"
                                        min={1}
                                        value={String(tier.quantity)}
                                        onChange={(value) => setTier(index, at, { quantity: Number(value) })}
                                    />
                                    <MoneyField
                                        label="Price of one unit"
                                        currency={currency}
                                        value={tier.price}
                                        onChange={(price) => setTier(index, at, { price })}
                                    />
                                    <Button
                                        type="button"
                                        variant="ghost"
                                        size="icon"
                                        aria-label="Remove this price"
                                        onClick={() => {
                                            change(index, { prices: item.prices.filter((_, i) => i !== at) });
                                            setCopies((n) => n + 1);
                                        }}
                                    >
                                        <X />
                                    </Button>
                                </div>
                            ))}
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                className="w-fit"
                                onClick={() =>
                                    change(index, {
                                        prices: [
                                            ...item.prices,
                                            {
                                                quantity: nextQuantity(item),
                                                price: item.prices.at(-1)?.price ?? variant.otherwise_price,
                                            },
                                        ],
                                    })
                                }
                            >
                                <Plus />
                                {item.prices.length === 0 ? 'Set a price' : 'Add a price for larger orders'}
                            </Button>
                            {errors[`items.${index}`] && (
                                <p role="alert" className="text-sm text-destructive">
                                    {errors[`items.${index}`]}
                                </p>
                            )}
                            {index === 0 && product.variants.length > 1 && (
                                <Button type="button" variant="outline" size="sm" className="w-fit" onClick={copyFirst}>
                                    Use this for all variants
                                </Button>
                            )}
                        </fieldset>
                    )
                );
            })}
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}

/** The first price counts from one unit, and each next one from one case more. */
function nextQuantity({ prices, minimum_quantity: minimum, case_quantity: inCase }: Item) {
    const last = prices.at(-1);

    return last ? Math.max(last.quantity, minimum) + Math.max(inCase, 1) : 1;
}
