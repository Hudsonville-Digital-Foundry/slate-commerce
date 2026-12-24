import { Link } from '@inertiajs/react';
import { BookOpen, SearchX } from 'lucide-react';

import { Empty, PageHeader, Pager, Search } from '@/components/admin';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { duration, type Guide, titleOf } from '@/lib/guides';
import { formatDate } from '@/lib/money';
import type { Paginated } from '@/types';

interface Props {
    guides: Paginated<Guide>;
    filters: { search: string };
}

export default function Index({ guides, filters }: Props) {
    return (
        <>
            <PageHeader title="Repair guides" description="What your staff know about fixing things.">
                <Button asChild>
                    <Link href="/admin/guides/create">New guide</Link>
                </Button>
            </PageHeader>
            <Search path="/admin/guides" placeholder="Device, fault, or any word" filters={filters} />
            {guides.data.length === 0 ? (
                <Empty
                    icon={filters.search ? SearchX : BookOpen}
                    title={filters.search ? 'No guides match' : 'No guides yet'}
                >
                    {filters.search
                        ? 'Try another word.'
                        : 'Write down how you fixed something. The next time a device like it comes in, the guide shows up on the repair and can fill in the work and the parts.'}
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Guide</TableHead>
                                    <TableHead>Device</TableHead>
                                    <TableHead>Fault</TableHead>
                                    <TableHead>Takes</TableHead>
                                    <TableHead>Changed</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {guides.data.map((guide) => (
                                    <TableRow key={guide.id}>
                                        <TableCell className="max-w-72 truncate">
                                            <Link
                                                href={`/admin/guides/${guide.id}`}
                                                className="font-medium underline-offset-4 hover:underline"
                                            >
                                                {titleOf(guide)}
                                            </Link>
                                        </TableCell>
                                        <TableCell className="max-w-48 truncate">{guide.device}</TableCell>
                                        <TableCell className="max-w-48 truncate">{guide.fault}</TableCell>
                                        <TableCell>{duration(guide.labor_minutes)}</TableCell>
                                        <TableCell>{formatDate(guide.updated_at)}</TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={guides} />
        </>
    );
}
