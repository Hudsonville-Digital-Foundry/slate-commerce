import { Link } from '@inertiajs/react';
import { SearchX, Users } from 'lucide-react';

import { Empty, PageHeader, Pager, Search } from '@/components/admin';
import { personOf } from '@/components/lookups';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { customerLabel } from '@/lib/customers';
import type { Customer, Paginated } from '@/types';

interface Props {
    customers: Paginated<Customer>;
    filters: { search: string };
}

function placeOf({ addresses }: Customer) {
    const address = addresses.find((a) => a.is_default);

    return [address?.city, address?.country].filter(Boolean).join(', ');
}

export default function Index({ customers, filters }: Props) {
    return (
        <>
            <PageHeader title="Customers" />
            <Search path="/admin/customers" placeholder="Name, email, phone, or number" filters={filters} />
            {customers.data.length === 0 ? (
                <Empty
                    icon={filters.search ? SearchX : Users}
                    title={filters.search ? 'No customers match' : 'No customers yet'}
                >
                    {filters.search
                        ? 'Try another name, email, phone, or customer number.'
                        : 'Everyone who orders is added here, and you can import customers from Shopify.'}
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Name</TableHead>
                                    <TableHead>Email</TableHead>
                                    <TableHead>Phone</TableHead>
                                    <TableHead>Place</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {customers.data.map((customer) => (
                                    <TableRow key={customer.id}>
                                        <TableCell className="font-medium">
                                            <Link
                                                href={`/admin/customers/${customer.id}`}
                                                className="underline-offset-4 hover:underline"
                                            >
                                                {customerLabel(personOf(customer))}
                                            </Link>
                                        </TableCell>
                                        <TableCell phone="line">{customer.email}</TableCell>
                                        <TableCell phone="plain">{customer.phone}</TableCell>
                                        <TableCell phone="plain">{placeOf(customer)}</TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={customers} />
        </>
    );
}
