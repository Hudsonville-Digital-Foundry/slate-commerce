import { Link } from '@inertiajs/react';
import { Boxes, SearchX } from 'lucide-react';

import { Empty, PageHeader, Pager, Search } from '@/components/admin';
import { StockCount } from '@/components/stock';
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
                                            {variant.made_to_order && (
                                                <p className="text-xs font-normal text-muted-foreground">
                                                    Made to order at zero
                                                </p>
                                            )}
                                        </TableCell>
                                        <TableCell>{variant.sku}</TableCell>
                                        {locations.map((location) => (
                                            <TableCell key={location.id}>
                                                <StockCount variant={variant} location={location} />
                                            </TableCell>
                                        ))}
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
