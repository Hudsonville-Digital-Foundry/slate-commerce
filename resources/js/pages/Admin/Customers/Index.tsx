import { Link } from '@inertiajs/react';

import { Empty, PageHeader, Pager, Search } from '@/components/admin';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import type { Customer, Paginated } from '@/types';

interface Props {
    customers: Paginated<Customer>;
    filters: { search: string };
}

export default function Index({ customers, filters }: Props) {
    return (
        <>
            <PageHeader title="Customers" />
            <Search path="/admin/customers" placeholder="Name or email" filters={filters} />
            {customers.data.length === 0 ? (
                <Empty>No customers match.</Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Name</TableHead>
                                    <TableHead>Email</TableHead>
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
                                                {`${customer.first_name} ${customer.last_name}`.trim() ||
                                                    customer.email}
                                            </Link>
                                        </TableCell>
                                        <TableCell>{customer.email}</TableCell>
                                        <TableCell>
                                            {[customer.address?.city, customer.address?.country]
                                                .filter(Boolean)
                                                .join(', ')}
                                        </TableCell>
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
