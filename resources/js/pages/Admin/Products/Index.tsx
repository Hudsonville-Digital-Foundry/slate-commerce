import { Link } from '@inertiajs/react';
import { Package, SearchX } from 'lucide-react';

import { Empty, PageHeader, Pager, Search, Status } from '@/components/admin';
import { Select } from '@/components/field';
import { StoreFilter, useStoreName } from '@/components/stores';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { useMoney } from '@/lib/money';
import type { Paginated, Product } from '@/types';

interface Props {
    products: Paginated<Product>;
    available: Record<string, number>;
    filters: { search: string; status: string; store_id: number };
}

export default function Index({ products, available, filters }: Props) {
    const { money } = useMoney();
    const storeName = useStoreName();
    const several = storeName(1) !== null;

    const price = (product: Product) => {
        const prices = product.variants.map((variant) => variant.price);
        const [low, high] = [Math.min(...prices), Math.max(...prices)];

        return low === high ? money(low) : `${money(low)} to ${money(high)}`;
    };

    const stock = (product: Product) => {
        const counted = product.variants.filter((variant) => variant.track_inventory);

        return counted.length === 0 ? 'Not counted' : counted.reduce((sum, v) => sum + (available[v.id] ?? 0), 0);
    };

    const filtered = Object.values(filters).some(Boolean);

    return (
        <>
            <PageHeader title="Products">
                <Button asChild>
                    <Link href="/admin/products/create">Add product</Link>
                </Button>
            </PageHeader>
            <Search path="/admin/products" placeholder="Product title" filters={filters}>
                <StoreFilter value={filters.store_id} />
                <Select
                    name="status"
                    aria-label="Status"
                    defaultValue={filters.status}
                    options={[
                        ['', 'Any status'],
                        ['active', 'Active'],
                        ['draft', 'Draft'],
                        ['archived', 'Archived'],
                    ]}
                />
            </Search>
            {products.data.length === 0 ? (
                filtered ? (
                    <Empty icon={SearchX} title="No products match">
                        Try another title or status.
                    </Empty>
                ) : (
                    <Empty
                        icon={Package}
                        title="Add your first product"
                        action={
                            <>
                                <Button asChild>
                                    <Link href="/admin/products/create">Add product</Link>
                                </Button>
                                <Button asChild variant="outline">
                                    <Link href="/admin/import">Import from Shopify</Link>
                                </Button>
                            </>
                        }
                    >
                        Products are what you sell. Each one can have variants, such as sizes or colors.
                    </Empty>
                )
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Product</TableHead>
                                    <TableHead>Status</TableHead>
                                    {several && <TableHead>Sold in</TableHead>}
                                    <TableHead>Variants</TableHead>
                                    <TableHead>For sale online</TableHead>
                                    <TableHead className="text-right">Price</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {products.data.map((product) => (
                                    <TableRow key={product.id}>
                                        <TableCell className="font-medium">
                                            <Link
                                                href={`/admin/products/${product.id}`}
                                                className="flex items-center gap-3 underline-offset-4 hover:underline"
                                            >
                                                {product.media[0]?.thumbnail_url ? (
                                                    <img
                                                        src={product.media[0].thumbnail_url}
                                                        alt=""
                                                        className="size-10 rounded border object-cover"
                                                    />
                                                ) : (
                                                    <span className="size-10 rounded border bg-muted" />
                                                )}
                                                <span>
                                                    {product.title}
                                                    {product.variants.some((variant) => variant.bundle?.length) && (
                                                        <span className="block font-normal text-muted-foreground">
                                                            Bundle
                                                        </span>
                                                    )}
                                                </span>
                                            </Link>
                                        </TableCell>
                                        <TableCell phone="corner">
                                            <Status value={product.status} />
                                        </TableCell>
                                        {several && (
                                            <TableCell>{product.store_ids?.map(storeName).join(', ')}</TableCell>
                                        )}
                                        <TableCell phone="hidden">{product.variants.length}</TableCell>
                                        <TableCell>{stock(product)}</TableCell>
                                        <TableCell className="text-right tabular-nums">{price(product)}</TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={products} />
        </>
    );
}
