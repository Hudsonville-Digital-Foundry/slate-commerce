import { Link, useForm } from '@inertiajs/react';
import { Cog, SearchX, TriangleAlert } from 'lucide-react';
import { type FormEvent, useState } from 'react';

import { Confirm, EditDialog, Empty, Notice, PageHeader, Pager, Search } from '@/components/admin';
import { MoneyField, SelectField, TextField } from '@/components/field';
import { type FoundVariant, VariantFinder } from '@/components/lookups';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useCan } from '@/lib/access';
import { useMoney } from '@/lib/money';
import { nameOf, type Part, type Supplier } from '@/lib/parts';
import type { Paginated } from '@/types';

interface Props {
    parts: Paginated<Part>;
    suppliers: Supplier[];
    /** How many parts have to be ordered. */
    needed: number;
    filters: { search: string };
}

export default function Index({ parts, suppliers, needed, filters }: Props) {
    const { money } = useMoney();
    const manages = useCan()('repairs.manage');

    return (
        <>
            <PageHeader title="Parts" description="What you repair things with, and where you buy it.">
                <Button asChild variant="outline">
                    <Link href="/admin/parts/orders">Orders</Link>
                </Button>
                <Button asChild variant={manages ? 'outline' : 'default'}>
                    <Link href="/admin/parts/orders/create">Order parts</Link>
                </Button>
                {manages && (
                    <EditDialog title="Add a part" trigger={<Button>Add a part</Button>}>
                        {(close) => <NewPart suppliers={suppliers} close={close} />}
                    </EditDialog>
                )}
            </PageHeader>
            {needed > 0 && (
                <Notice>
                    {needed === 1 ? "It's time to order a part." : `It's time to order ${needed} parts.`}{' '}
                    <Link href="/admin/parts/orders/create">See what to order</Link>
                </Notice>
            )}
            <Search path="/admin/parts" placeholder="Name or SKU" filters={filters} />
            {parts.data.length === 0 ? (
                <Empty icon={filters.search ? SearchX : Cog} title={filters.search ? 'No parts match' : 'No parts yet'}>
                    {filters.search
                        ? 'Try another search.'
                        : 'Add what you use for repairs. Slate sets it aside for a repair, takes it out of your stock, and tells you when to order more.'}
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Part</TableHead>
                                    <TableHead>Supplier</TableHead>
                                    <TableHead className="text-right">Cost</TableHead>
                                    <TableHead className="text-right">Price</TableHead>
                                    <TableHead className="text-right">On hand</TableHead>
                                    <TableHead className="text-right">Free</TableHead>
                                    <TableHead className="text-right">Order at</TableHead>
                                    {manages && <TableHead />}
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {parts.data.map((part) => {
                                    const levels = part.variant.levels ?? [];
                                    const onHand = levels.reduce((sum, l) => sum + l.on_hand, 0);
                                    const free = levels.reduce((sum, l) => sum + l.on_hand - l.committed, 0);
                                    const low = free < 0 || (part.reorder_level !== null && free <= part.reorder_level);

                                    return (
                                        <TableRow key={part.id}>
                                            <TableCell>
                                                <Link
                                                    href={`/admin/inventory/${part.variant_id}`}
                                                    className="font-medium underline-offset-4 hover:underline"
                                                >
                                                    {nameOf(part.variant)}
                                                </Link>
                                                <p className="text-xs text-muted-foreground">{part.variant.sku}</p>
                                            </TableCell>
                                            <TableCell>
                                                {part.supplier?.name}
                                                <p className="text-xs text-muted-foreground">{part.supplier_sku}</p>
                                            </TableCell>
                                            <TableCell className="text-right tabular-nums">
                                                {money(part.cost)}
                                            </TableCell>
                                            <TableCell className="text-right tabular-nums">
                                                {money(part.variant.price)}
                                            </TableCell>
                                            <TableCell className="text-right tabular-nums">{onHand}</TableCell>
                                            <TableCell
                                                className={`text-right tabular-nums ${low ? 'font-medium text-warning' : ''}`}
                                            >
                                                {low && (
                                                    <TriangleAlert
                                                        className="mr-1 inline size-3.5 align-[-0.125em]"
                                                        aria-label="Running low"
                                                    />
                                                )}
                                                {free}
                                            </TableCell>
                                            <TableCell className="text-right tabular-nums">
                                                {part.reorder_level ?? 'When needed'}
                                            </TableCell>
                                            {manages && (
                                                <TableCell className="text-right">
                                                    <EditDialog
                                                        title={nameOf(part.variant)}
                                                        trigger={
                                                            <Button
                                                                variant="ghost"
                                                                size="sm"
                                                                aria-label={`Change ${nameOf(part.variant)}`}
                                                            >
                                                                Change
                                                            </Button>
                                                        }
                                                    >
                                                        {(close) => (
                                                            <ChangePart
                                                                part={part}
                                                                suppliers={suppliers}
                                                                close={close}
                                                            />
                                                        )}
                                                    </EditDialog>
                                                </TableCell>
                                            )}
                                        </TableRow>
                                    );
                                })}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={parts} />
            <Suppliers suppliers={suppliers} manages={manages} />
        </>
    );
}

interface Details {
    supplier_id: number | null;
    supplier_sku: string;
    cost: number;
    reorder_level: number | null;
    reorder_quantity: number;
}

interface DetailFieldsProps {
    values: Details;
    errors: Record<string, string | undefined>;
    suppliers: Supplier[];
    onChange: (values: Partial<Details>) => void;
}

function DetailFields({ values, errors, suppliers, onChange }: DetailFieldsProps) {
    const { currency } = useMoney();

    return (
        <div className="grid gap-4 sm:grid-cols-2">
            <SelectField
                label="Supplier"
                value={String(values.supplier_id ?? '')}
                error={errors.supplier_id}
                options={[['', 'Not known'], ...suppliers.map(({ id, name }): [string, string] => [String(id), name])]}
                onChange={(id) => onChange({ supplier_id: id ? Number(id) : null })}
            />
            <TextField
                label="Their SKU"
                maxLength={100}
                value={values.supplier_sku}
                error={errors.supplier_sku}
                onChange={(supplier_sku) => onChange({ supplier_sku })}
            />
            <MoneyField
                label="Cost"
                help="What you pay for one."
                currency={currency}
                value={values.cost}
                error={errors.cost}
                onChange={(cost) => onChange({ cost })}
            />
            <div className="hidden sm:block" />
            <TextField
                label="Order more at"
                help="When you have this many left. Leave it empty to order only when a repair needs it."
                type="number"
                min={0}
                value={String(values.reorder_level ?? '')}
                error={errors.reorder_level}
                onChange={(level) => onChange({ reorder_level: level === '' ? null : Number(level) })}
            />
            <TextField
                label="How many at a time"
                type="number"
                min={1}
                required
                value={String(values.reorder_quantity)}
                error={errors.reorder_quantity}
                onChange={(quantity) => onChange({ reorder_quantity: Number(quantity) })}
            />
        </div>
    );
}

function NewPart({ suppliers, close }: { suppliers: Supplier[]; close: () => void }) {
    const { currency } = useMoney();
    const [chosen, setChosen] = useState<FoundVariant | null>(null);
    const form = useForm({
        variant_id: null as number | null,
        title: '',
        sku: '',
        price: 0,
        supplier_id: null as number | null,
        supplier_sku: '',
        cost: 0,
        reorder_level: null as number | null,
        reorder_quantity: 1,
    });
    const errors = form.errors as Record<string, string | undefined>;

    const choose = (variant: FoundVariant | null) => {
        setChosen(variant);
        form.setData('variant_id', variant?.id ?? null);
    };

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/parts', { onSuccess: close, preserveScroll: true });
    };

    return (
        <form onSubmit={submit} className="grid gap-5">
            {chosen ? (
                <div className="flex items-start justify-between gap-3 text-sm">
                    <p>
                        <span className="font-medium">{chosen.title}</span>
                        <span className="block text-muted-foreground">
                            {[chosen.variant, chosen.sku].filter(Boolean).join(', ')}
                        </span>
                    </p>
                    <Button type="button" variant="ghost" size="sm" onClick={() => choose(null)}>
                        Change
                    </Button>
                </div>
            ) : (
                <>
                    <div className="grid gap-2">
                        <p className="text-sm">Find something you already have, or enter a new part below.</p>
                        <VariantFinder onChoose={choose} />
                    </div>
                    <div className="grid gap-4 sm:grid-cols-2">
                        <TextField
                            label="Name"
                            className="sm:col-span-2"
                            help="New parts start out as draft products, so shoppers won't see them."
                            required
                            maxLength={255}
                            value={form.data.title}
                            error={errors.title}
                            onChange={(title) => form.setData('title', title)}
                        />
                        <TextField
                            label="SKU"
                            maxLength={100}
                            value={form.data.sku}
                            error={errors.sku ?? errors['variants.0.sku']}
                            onChange={(sku) => form.setData('sku', sku)}
                        />
                        <MoneyField
                            label="Price"
                            help="What customers pay for one."
                            currency={currency}
                            value={form.data.price}
                            error={errors.price ?? errors['variants.0.price']}
                            onChange={(price) => form.setData('price', price)}
                        />
                    </div>
                </>
            )}
            {errors.variant_id && (
                <p role="alert" className="text-sm text-destructive">
                    {errors.variant_id}
                </p>
            )}
            <DetailFields
                values={form.data}
                errors={errors}
                suppliers={suppliers}
                onChange={(values) => form.setData({ ...form.data, ...values })}
            />
            <Button disabled={form.processing} className="w-fit">
                Add part
            </Button>
        </form>
    );
}

function ChangePart({ part, suppliers, close }: { part: Part; suppliers: Supplier[]; close: () => void }) {
    const form = useForm<Details>({
        supplier_id: part.supplier_id,
        supplier_sku: part.supplier_sku,
        cost: part.cost,
        reorder_level: part.reorder_level,
        reorder_quantity: part.reorder_quantity,
    });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put(`/admin/parts/${part.id}`, { onSuccess: close, preserveScroll: true });
    };

    return (
        <form onSubmit={submit} className="grid gap-5">
            <DetailFields
                values={form.data}
                errors={form.errors}
                suppliers={suppliers}
                onChange={(values) => form.setData({ ...form.data, ...values })}
            />
            <div className="flex flex-wrap items-center justify-between gap-2">
                <Button disabled={form.processing}>Save</Button>
                <Confirm
                    label="Not a part"
                    question="Take it off this list? The product and its stock stay."
                    href={`/admin/parts/${part.id}`}
                />
            </div>
        </form>
    );
}

function Suppliers({ suppliers, manages }: { suppliers: Supplier[]; manages: boolean }) {
    return (
        <Card>
            <CardHeader className="flex items-center justify-between">
                <CardTitle>
                    <h2>Suppliers</h2>
                </CardTitle>
                {manages && (
                    <EditDialog
                        title="Add a supplier"
                        trigger={
                            <Button variant="outline" size="sm">
                                Add a supplier
                            </Button>
                        }
                    >
                        {(close) => <SupplierForm close={close} />}
                    </EditDialog>
                )}
            </CardHeader>
            <CardContent className="text-sm">
                {suppliers.length === 0 ? (
                    <p className="text-muted-foreground">Add who you buy parts from, to order from one at a time.</p>
                ) : (
                    <ul className="grid divide-y">
                        {suppliers.map((supplier) => (
                            <li key={supplier.id} className="flex items-center justify-between gap-3 py-2">
                                <p className="min-w-0">
                                    <span className="font-medium">{supplier.name}</span>
                                    <span className="block break-words text-muted-foreground">{supplier.contact}</span>
                                </p>
                                {manages && (
                                    <EditDialog
                                        title={supplier.name}
                                        trigger={
                                            <Button variant="ghost" size="sm" aria-label={`Change ${supplier.name}`}>
                                                Change
                                            </Button>
                                        }
                                    >
                                        {(close) => <SupplierForm supplier={supplier} close={close} />}
                                    </EditDialog>
                                )}
                            </li>
                        ))}
                    </ul>
                )}
            </CardContent>
        </Card>
    );
}

function SupplierForm({ supplier, close }: { supplier?: Supplier; close: () => void }) {
    const form = useForm({ name: supplier?.name ?? '', contact: supplier?.contact ?? '' });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        const options = { onSuccess: close, preserveScroll: true };

        if (supplier) {
            form.put(`/admin/suppliers/${supplier.id}`, options);
        } else {
            form.post('/admin/suppliers', options);
        }
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Name"
                required
                maxLength={255}
                value={form.data.name}
                error={form.errors.name}
                onChange={(name) => form.setData('name', name)}
            />
            <TextField
                label="How to order"
                help="Such as a website, a phone number, or your account number."
                maxLength={255}
                value={form.data.contact}
                error={form.errors.contact}
                onChange={(contact) => form.setData('contact', contact)}
            />
            <Button disabled={form.processing} className="w-fit">
                Save
            </Button>
        </form>
    );
}
