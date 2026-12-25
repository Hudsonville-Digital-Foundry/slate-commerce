import { useForm } from '@inertiajs/react';
import { Trash2 } from 'lucide-react';
import { type FormEvent, useState } from 'react';

import { PageHeader } from '@/components/admin';
import { MoneyField, SelectField, TextField } from '@/components/field';
import { type FoundVariant, VariantFinder } from '@/components/lookups';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useMoney } from '@/lib/money';
import { costOf, type Supplier } from '@/lib/parts';
import { newKey } from '@/lib/utils';
import type { Location } from '@/types';

interface Need {
    variant_id: number;
    title: string;
    sku: string;
    supplier_id: number | null;
    supplier_sku: string;
    cost: number;
    /** What is left once orders arrive, and below zero when more is promised. */
    available: number;
    reorder_level: number | null;
    quantity: number;
    /** The numbers of the repairs that hold it. */
    repairs: string;
}

interface Item {
    variant_id: number;
    title: string;
    detail: string;
    quantity: number;
    cost: number;
    /** Whether staff added it, rather than Slate. */
    added: boolean;
}

interface Props {
    needs: Need[];
    suppliers: Supplier[];
    locations: Location[];
}

const why = ({ available, repairs, supplier_sku, sku }: Need) =>
    [supplier_sku || sku, available < 0 ? `${-available} too few` : `${available} left`, repairs && `for ${repairs}`]
        .filter(Boolean)
        .join(', ');

/** The parts that this supplier has, and the ones that nobody chose a supplier for. */
const suggest = (needs: Need[], supplier: number | null): Item[] =>
    needs
        .filter((need) => supplier === null || need.supplier_id === null || need.supplier_id === supplier)
        .map((need) => ({ ...need, detail: why(need), added: false }));

export default function NewOrder({ needs, suppliers, locations }: Props) {
    const { currency, money } = useMoney();
    const [key] = useState(newKey);
    const first = needs.find((need) => need.supplier_id !== null)?.supplier_id ?? null;
    const form = useForm({
        key,
        supplier_id: first,
        location_id: locations[0]?.id ?? 0,
        note: '',
        items: suggest(needs, first),
    });
    const errors = form.errors as Record<string, string | undefined>;
    const { items } = form.data;
    const supplier = suppliers.find(({ id }) => id === form.data.supplier_id);

    const chooseSupplier = (id: number | null) => {
        const suggested = suggest(needs, id);
        const added = items.filter((i) => i.added && !suggested.some((s) => s.variant_id === i.variant_id));
        form.setData({ ...form.data, supplier_id: id, items: [...suggested, ...added] });
    };

    const add = (found: FoundVariant) => {
        if (items.some((item) => item.variant_id === found.id)) {
            return;
        }

        const title = [found.title, found.variant].filter(Boolean).join(', ');
        const detail = [found.sku, `${found.on_hand} on hand`].filter(Boolean).join(', ');
        form.setData('items', [...items, { variant_id: found.id, title, detail, quantity: 1, cost: 0, added: true }]);
    };

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/parts/orders');
    };

    return (
        <>
            <PageHeader
                title="Order parts"
                description="Place the order with your supplier, and save it here so everyone knows it's coming."
                back={{ href: '/admin/parts', label: 'Parts' }}
            />
            <form onSubmit={submit} className="grid items-start gap-6 lg:grid-cols-3">
                <Card className="lg:col-span-2">
                    <CardHeader>
                        <CardTitle>
                            <h2>Parts</h2>
                        </CardTitle>
                    </CardHeader>
                    <CardContent className="grid gap-5">
                        {items.length === 0 && (
                            <p className="text-sm text-muted-foreground">
                                {needs.length === 0
                                    ? 'You have enough of everything, and no repair is missing a part. You can still add what you want to order.'
                                    : "You don't need anything from this supplier right now."}
                            </p>
                        )}
                        <ul className="grid gap-5 divide-y [&>li:not(:last-child)]:pb-5">
                            {items.map((item, index) => {
                                const set = (values: Partial<Item>) =>
                                    form.setData('items', items.with(index, { ...item, ...values }));

                                return (
                                    <li
                                        key={item.variant_id}
                                        className="grid grid-cols-2 items-start gap-3 sm:grid-cols-6"
                                    >
                                        <div className="col-span-2 text-sm sm:col-span-3">
                                            <p className="font-medium">{item.title}</p>
                                            <p className="text-muted-foreground">{item.detail}</p>
                                            {errors[`items.${index}.variant_id`] && (
                                                <p className="text-destructive">
                                                    {errors[`items.${index}.variant_id`]}
                                                </p>
                                            )}
                                            <Button
                                                type="button"
                                                variant="ghost"
                                                size="sm"
                                                className="mt-1 -ml-2.5"
                                                aria-label={`Remove ${item.title}`}
                                                onClick={() =>
                                                    form.setData(
                                                        'items',
                                                        items.filter((each) => each !== item),
                                                    )
                                                }
                                            >
                                                <Trash2 aria-hidden /> Remove
                                            </Button>
                                        </div>
                                        <TextField
                                            label="Quantity"
                                            type="number"
                                            min={1}
                                            required
                                            value={String(item.quantity)}
                                            error={errors[`items.${index}.quantity`]}
                                            onChange={(quantity) => set({ quantity: Number(quantity) })}
                                        />
                                        <div className="sm:col-span-2">
                                            <MoneyField
                                                label="Cost of one"
                                                currency={currency}
                                                value={item.cost}
                                                error={errors[`items.${index}.cost`]}
                                                onChange={(cost) => set({ cost })}
                                            />
                                        </div>
                                    </li>
                                );
                            })}
                        </ul>
                        <div className="border-t pt-5">
                            <VariantFinder onChoose={add} />
                        </div>
                        {errors.items && (
                            <p role="alert" className="text-sm text-destructive">
                                {errors.items}
                            </p>
                        )}
                    </CardContent>
                </Card>
                <Card>
                    <CardContent className="grid gap-4 text-sm">
                        <SelectField
                            label="Supplier"
                            help={supplier?.contact}
                            value={String(form.data.supplier_id ?? '')}
                            error={errors.supplier_id}
                            options={[
                                ['', 'Not on the list'],
                                ...suppliers.map(({ id, name }): [string, string] => [String(id), name]),
                            ]}
                            onChange={(id) => chooseSupplier(id ? Number(id) : null)}
                        />
                        {locations.length > 1 && (
                            <SelectField
                                label="Deliver to"
                                value={String(form.data.location_id)}
                                error={errors.location_id}
                                options={locations.map((l) => [String(l.id), l.name])}
                                onChange={(id) => form.setData('location_id', Number(id))}
                            />
                        )}
                        <TextField
                            label="Note"
                            placeholder="Their order number, or when it arrives"
                            maxLength={255}
                            value={form.data.note}
                            error={errors.note}
                            onChange={(note) => form.setData('note', note)}
                        />
                        <p className="flex justify-between">
                            Total <strong className="tabular-nums">{money(costOf(items))}</strong>
                        </p>
                        <Button disabled={form.processing || items.length === 0}>Save order</Button>
                    </CardContent>
                </Card>
            </form>
        </>
    );
}
