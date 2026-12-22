import { Link } from '@inertiajs/react';

import { Empty, Pager, Search } from '@/components/admin';
import { Select } from '@/components/field';
import { SyncHeader } from '@/components/sync';
import { Badge } from '@/components/ui/badge';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import type { SyncConnection, SyncProduct } from '@/lib/sync';
import type { Paginated } from '@/types';

interface Props {
    products: Paginated<SyncProduct>;
    connections: SyncConnection[];
    filters: { search: string; show: string };
}

/** Sums up one connection's copy of a product. */
function standing(product: SyncProduct, connection: SyncConnection): [string, 'secondary' | 'outline' | 'destructive'] {
    const records = (product.records ?? []).filter((r) => r.connection_id === connection.id);
    const linked = records.filter((r) => r.external_id !== null);

    if (records.some((r) => r.error || r.note)) {
        return ['Needs a person', 'destructive'];
    }

    if (linked.length === 0) {
        return ["Doesn't have it", 'secondary'];
    }

    if (linked.every((r) => r.missing)) {
        return ['Deleted there', 'secondary'];
    }

    return linked.some((r) => r.waiting.length > 0) ? ['Differs', 'outline'] : ['Same', 'secondary'];
}

export default function Products({ products, connections, filters }: Props) {
    return (
        <>
            <SyncHeader title="Synced products" />
            <Search path="/admin/sync/products" placeholder="Title, SKU or barcode" filters={filters}>
                <Select
                    name="show"
                    aria-label="Show"
                    defaultValue={filters.show}
                    options={[
                        ['', 'All products'],
                        ['waiting', 'With changes to send'],
                        ['refused', 'Needs a person'],
                        ['alone', 'In one system only'],
                        ['missing', 'Deleted somewhere'],
                        ['paused', 'Paused'],
                    ]}
                />
            </Search>
            {products.data.length === 0 ? (
                <Empty>No products match.</Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Product</TableHead>
                                    <TableHead>SKU</TableHead>
                                    {connections.map((connection) => (
                                        <TableHead key={connection.id}>{connection.name}</TableHead>
                                    ))}
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {products.data.map((product) => {
                                    const skus = (product.variants ?? []).map((v) => v.fields.sku).filter(Boolean);

                                    return (
                                        <TableRow key={product.id}>
                                            <TableCell className="font-medium whitespace-normal">
                                                <Link
                                                    href={`/admin/sync/products/${product.id}`}
                                                    className="underline-offset-4 hover:underline"
                                                >
                                                    {product.fields.title || 'Untitled'}
                                                </Link>{' '}
                                                {product.paused && <Badge variant="secondary">Paused</Badge>}
                                            </TableCell>
                                            <TableCell>
                                                {skus[0] ?? 'None'}
                                                {skus.length > 1 && ` and ${skus.length - 1} more`}
                                            </TableCell>
                                            {connections.map((connection) => {
                                                const [text, variant] = standing(product, connection);

                                                return (
                                                    <TableCell key={connection.id}>
                                                        <Badge variant={variant}>{text}</Badge>
                                                    </TableCell>
                                                );
                                            })}
                                        </TableRow>
                                    );
                                })}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={products} />
        </>
    );
}
