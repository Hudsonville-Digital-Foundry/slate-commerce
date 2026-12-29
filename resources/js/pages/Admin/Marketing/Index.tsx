import { Link } from '@inertiajs/react';
import { ChevronRight } from 'lucide-react';

import { Empty, PageHeader, Status } from '@/components/admin';
import { OnlyLogged, ResultCards } from '@/components/marketing';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import type { Campaign } from '@/lib/campaigns';
import { describeFlow, type Flow, type Results } from '@/lib/marketing';
import { NewCampaign } from '@/pages/Admin/Marketing/Campaigns';

interface Props {
    flows: (Flow & { results: Results[] })[];
    campaigns: Campaign[];
    totals: Results;
    subscribers: number;
    segments: number;
    only_logged: boolean;
}

export default function Index({ flows, campaigns, totals, subscribers, segments, only_logged: onlyLogged }: Props) {
    return (
        <>
            <PageHeader ofStore title="Marketing" description="Emails and posts that bring customers back.">
                <NewCampaign />
            </PageHeader>
            {onlyLogged && <OnlyLogged />}
            <ResultCards results={totals} />
            <div className="grid items-start gap-6 lg:grid-cols-3">
                <Card className="lg:col-span-2">
                    <CardHeader className="flex flex-wrap items-center justify-between gap-2">
                        <CardTitle>Campaigns</CardTitle>
                        {campaigns.length > 0 && (
                            <Button asChild variant="outline" size="sm">
                                <Link href="/admin/marketing/campaigns">All campaigns</Link>
                            </Button>
                        )}
                    </CardHeader>
                    <CardContent className="grid gap-2">
                        {campaigns.length === 0 && (
                            <Empty>Write to your subscribers about something new, a sale, or a story.</Empty>
                        )}
                        {campaigns.map((campaign) => (
                            <Row
                                key={campaign.id}
                                href={`/admin/marketing/campaigns/${campaign.id}`}
                                title={campaign.name}
                                note={campaign.subject || 'No subject yet'}
                                status={campaign.status}
                            />
                        ))}
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader>
                        <CardTitle>Subscribers</CardTitle>
                    </CardHeader>
                    <CardContent className="grid justify-items-start gap-1">
                        <p className="text-2xl font-semibold tabular-nums">{subscribers.toLocaleString()}</p>
                        <p className="text-sm text-muted-foreground">
                            {subscribers === 1 ? 'customer has' : 'customers have'} agreed to marketing emails.
                        </p>
                        <Button asChild variant="outline" size="sm" className="mt-2">
                            <Link href="/admin/marketing/segments">
                                {segments === 0 ? 'Make a segment' : `Segments (${segments})`}
                            </Link>
                        </Button>
                    </CardContent>
                </Card>
                <Card className="lg:col-span-2">
                    <CardHeader>
                        <CardTitle>Automatic emails</CardTitle>
                    </CardHeader>
                    <CardContent className="grid gap-2">
                        {flows.map((flow) => (
                            <Row
                                key={flow.id}
                                href={`/admin/marketing/flows/${flow.id}`}
                                title={describeFlow(flow.kind).name}
                                note={describeFlow(flow.kind).description}
                                status={flow.active ? 'on' : 'off'}
                            />
                        ))}
                    </CardContent>
                </Card>
            </div>
        </>
    );
}

function Row({ href, title, note, status }: { href: string; title: string; note: string; status: string }) {
    return (
        <Link
            href={href}
            className="flex items-center gap-4 rounded-md border p-4 outline-none hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-ring"
        >
            <span className="min-w-0 flex-1">
                <span className="block font-medium">{title}</span>
                <span className="block text-sm text-muted-foreground">{note}</span>
            </span>
            <Status value={status} />
            <ChevronRight className="size-4 text-muted-foreground" aria-hidden />
        </Link>
    );
}
