import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { Boxes, SearchX } from 'lucide-react';

import { EditDialog, Empty, PageHeader, Pager, Search } from '@/components/admin';
import { TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import type { Location, Paginated, Variant } from '@/types';

interface Props {
    variants: Paginated<Variant>;
    locations: Location[];
    filters: { search: string };
}

export default function Index({ variants, locations, filters }: Props) {
    return (
        <>
            <PageHeader title="Inventory" />
            <Search path="/admin/inventory" placeholder="Product or SKU" filters={filters} />
            {variants.data.length === 0 ? (
                <Empty
                    icon={filters.search ? SearchX : Boxes}
                    title={filters.search ? 'No products match' : 'Nothing to count yet'}
                >
                    {filters.search
                        ? 'Try another product name or SKU.'
                        : 'Stock for each variant shows up here once you add products.'}
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Product</TableHead>
                                    <TableHead>SKU</TableHead>
                                    {locations.map((location) => (
                                        <TableHead key={location.id}>{location.name}</TableHead>
                                    ))}
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {variants.data.map((variant) => (
                                    <TableRow key={variant.id}>
                                        <TableCell className="font-medium">
                                            <Link
                                                href={`/admin/inventory/${variant.id}`}
                                                className="underline-offset-4 hover:underline"
                                            >
                                                {variant.product?.title}
                                                {variant.title !== 'Default' && `, ${variant.title}`}
                                            </Link>
                                        </TableCell>
                                        <TableCell>{variant.sku}</TableCell>
                                        {locations.map((location) => {
                                            const level = variant.levels?.find((l) => l.location_id === location.id);
                                            const onHand = level?.on_hand ?? 0;

                                            return (
                                                <TableCell key={location.id}>
                                                    <EditDialog
                                                        title={`Count at ${location.name}`}
                                                        trigger={
                                                            <Button
                                                                variant="outline"
                                                                size="sm"
                                                                className="tabular-nums"
                                                                aria-label={`${onHand} on hand at ${location.name}. Change it`}
                                                            >
                                                                {onHand}
                                                            </Button>
                                                        }
                                                    >
                                                        {(close) => (
                                                            <CountForm
                                                                variantId={variant.id}
                                                                locationId={location.id}
                                                                onHand={onHand}
                                                                close={close}
                                                            />
                                                        )}
                                                    </EditDialog>
                                                    {!!level?.committed && (
                                                        <span className="ml-2 text-xs text-muted-foreground">
                                                            {level.committed} promised to orders
                                                        </span>
                                                    )}
                                                </TableCell>
                                            );
                                        })}
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={variants} />
        </>
    );
}

interface CountFormProps {
    variantId: number;
    locationId: number;
    onHand: number;
    close: () => void;
}

function CountForm({ variantId, locationId, onHand, close }: CountFormProps) {
    const form = useForm({ variant_id: variantId, location_id: locationId, on_hand: onHand, reason: '' });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.put('/admin/inventory', { onSuccess: close, preserveScroll: true });
    };

    return (
        <form onSubmit={submit} className="grid gap-4">
            <TextField
                label="Units on the shelf"
                help="Include units that are promised to orders but not sent yet."
                type="number"
                required
                value={String(form.data.on_hand)}
                error={form.errors.on_hand}
                onChange={(value) => form.setData('on_hand', Number(value))}
            />
            <TextField
                label="Reason"
                placeholder="Counted, damaged, received"
                value={form.data.reason}
                error={form.errors.reason}
                onChange={(reason) => form.setData('reason', reason)}
            />
            <Button disabled={form.processing}>Save</Button>
        </form>
    );
}
