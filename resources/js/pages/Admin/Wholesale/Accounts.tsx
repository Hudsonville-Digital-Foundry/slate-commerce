import { Link } from '@inertiajs/react';
import { SearchX, Store } from 'lucide-react';

import { EditDialog, Empty, PageHeader, Pager, Search } from '@/components/admin';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { CompanyForm } from '@/components/wholesale';
import type { Company, PriceList } from '@/lib/wholesale';
import type { Customer, Paginated } from '@/types';

interface Props {
    companies: Paginated<Company & { customers: Customer[] }>;
    price_lists: PriceList[];
    waiting: number;
    filters: { search: string };
}

export default function Accounts({ companies, price_lists: lists, waiting, filters }: Props) {
    return (
        <>
            <PageHeader title="Wholesale" description="Businesses that buy from you, each at its own prices.">
                <Button variant="outline" asChild>
                    <Link href="/admin/wholesale/applications">
                        Applications{waiting > 0 && <Badge variant="secondary">{waiting}</Badge>}
                    </Link>
                </Button>
                <Button variant="outline" asChild>
                    <Link href="/admin/wholesale/price-lists">Price lists</Link>
                </Button>
                <EditDialog title="Add business account" trigger={<Button>Add account</Button>}>
                    {() => <CompanyForm lists={lists} />}
                </EditDialog>
            </PageHeader>
            <Search path="/admin/wholesale" placeholder="Business name" filters={filters} />
            {companies.data.length === 0 ? (
                <Empty
                    icon={filters.search ? SearchX : Store}
                    title={filters.search ? 'No accounts match' : 'No business accounts yet'}
                >
                    {filters.search
                        ? 'Try another name.'
                        : 'Start with a price list, then add a business and the people who order for it.'}
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Business</TableHead>
                                    <TableHead>Price list</TableHead>
                                    <TableHead>People</TableHead>
                                    <TableHead>Sales tax</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {companies.data.map((company) => (
                                    <TableRow key={company.id}>
                                        <TableCell className="font-medium">
                                            <Link
                                                href={`/admin/wholesale/accounts/${company.id}`}
                                                className="underline-offset-4 hover:underline"
                                            >
                                                {company.name}
                                            </Link>
                                        </TableCell>
                                        <TableCell>{company.price_list?.name ?? 'Usual prices'}</TableCell>
                                        <TableCell>{company.customers.length}</TableCell>
                                        <TableCell>{company.tax_exempt ? 'Exempt' : 'Pays tax'}</TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={companies} />
        </>
    );
}
