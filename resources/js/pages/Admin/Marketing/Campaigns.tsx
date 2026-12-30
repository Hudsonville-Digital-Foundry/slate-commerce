import { Link } from '@inertiajs/react';
import { Send } from 'lucide-react';

import { Empty, PageHeader, Pager, Status } from '@/components/admin';
import { Button } from '@/components/ui/button';
import { Card, CardContent } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import type { Campaign } from '@/lib/campaigns';
import { type Results, share } from '@/lib/marketing';
import { useMoney } from '@/lib/money';
import type { Paginated } from '@/types';

export default function Campaigns({ campaigns, results }: { campaigns: Paginated<Campaign>; results: Results[] }) {
    const { money } = useMoney();

    return (
        <>
            <PageHeader
                ofStore
                title="Campaigns"
                description="Emails that you write once and send to many subscribers."
            >
                <NewCampaign />
            </PageHeader>
            {campaigns.data.length === 0 ? (
                <Empty icon={Send} title="No campaigns yet">
                    Write to your subscribers about something new, a sale, or a story.
                </Empty>
            ) : (
                <Card>
                    <CardContent>
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Campaign</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead>When</TableHead>
                                    <TableHead className="text-right">Sent</TableHead>
                                    <TableHead className="text-right">Clicked</TableHead>
                                    <TableHead className="text-right">Sales</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {campaigns.data.map((campaign) => {
                                    const result = results.find((each) => each.campaign_id === campaign.id);
                                    const when = campaign.started_at ?? campaign.scheduled_at;

                                    return (
                                        <TableRow key={campaign.id}>
                                            <TableCell>
                                                <Link
                                                    href={`/admin/marketing/campaigns/${campaign.id}`}
                                                    className="font-medium underline-offset-4 hover:underline"
                                                >
                                                    {campaign.name}
                                                </Link>
                                                <span className="block text-muted-foreground">
                                                    To {campaign.segment?.name ?? 'all subscribers'}
                                                </span>
                                            </TableCell>
                                            <TableCell>
                                                <Status value={campaign.status} />
                                            </TableCell>
                                            <TableCell className="text-muted-foreground">
                                                {when ? new Date(when).toLocaleString() : ''}
                                            </TableCell>
                                            <TableCell className="text-right tabular-nums">
                                                {result?.sent.toLocaleString()}
                                            </TableCell>
                                            <TableCell className="text-right tabular-nums">
                                                {result && share(result.clicked, result.sent)}
                                            </TableCell>
                                            <TableCell className="text-right tabular-nums">
                                                {result && money(result.sales)}
                                            </TableCell>
                                        </TableRow>
                                    );
                                })}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}
            <Pager page={campaigns} />
        </>
    );
}

export function NewCampaign() {
    return (
        <Button asChild>
            <Link href="/admin/marketing/campaigns/create">New campaign</Link>
        </Button>
    );
}
