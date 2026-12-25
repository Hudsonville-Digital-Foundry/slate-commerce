import { router, useHttp, usePoll } from '@inertiajs/react';
import { useState } from 'react';

import { Confirm, EditDialog, Empty, Notice, PageHeader, Pager, Status } from '@/components/admin';
import { OnlyLogged, Outcome, ResultCards } from '@/components/marketing';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { type Campaign, noResults } from '@/lib/campaigns';
import type { Results } from '@/lib/marketing';
import type { Paginated } from '@/types';

interface Message {
    id: number;
    email: string;
    status: string;
    reason: string;
    order_id: number | null;
    sent_at: string | null;
    clicked_at: string | null;
    unsubscribed_at: string | null;
}

interface Props {
    campaign: Campaign;
    results: Results[];
    states: { status: string; count: number }[];
    messages: Paginated<Message>;
    only_logged: boolean;
}

export default function CampaignResults({ campaign, results, states, messages, only_logged: onlyLogged }: Props) {
    const sending = campaign.status === 'sending';
    const path = `/admin/marketing/campaigns/${campaign.id}`;
    const count = (status: string) => states.find((state) => state.status === status)?.count ?? 0;
    const waiting = messages.data.find((message) => message.status === 'queued' && message.reason)?.reason;

    usePoll(5000, {}, { autoStart: sending });

    return (
        <>
            <PageHeader
                ofStore={campaign.store_id}
                title={campaign.name}
                description={`To ${campaign.segment?.name ?? 'all subscribers'}, ${campaign.recipients.toLocaleString()} in all`}
                back={{ href: '/admin/marketing/campaigns', label: 'Campaigns' }}
            >
                <Status value={campaign.status} />
                {sending && (
                    <Confirm
                        label="Stop"
                        question="Stop sending? Those who got it already keep it."
                        href={`${path}/schedule`}
                    />
                )}
                <Preview path={path} subject={campaign.subject} />
                <Button variant="outline" onClick={() => router.post(`${path}/copies`)}>
                    Make a copy
                </Button>
            </PageHeader>
            {onlyLogged && <OnlyLogged />}
            {sending && (
                <Notice tone="info">
                    {count('queued').toLocaleString()} still to send.
                    {waiting && ` Slate tries again soon, because of this: ${waiting}`}
                </Notice>
            )}
            <ResultCards results={results[0] ?? noResults} note={`of ${campaign.recipients.toLocaleString()} emails`} />
            <Card>
                <CardHeader>
                    <CardTitle>Emails</CardTitle>
                    <p className="text-sm text-muted-foreground">
                        {count('skipped').toLocaleString()} skipped, {count('failed').toLocaleString()} failed,{' '}
                        {(results[0]?.unsubscribed ?? 0).toLocaleString()} unsubscribed
                    </p>
                </CardHeader>
                <CardContent className="grid gap-4">
                    {messages.data.length === 0 ? (
                        <Empty>Nobody was in this segment when it went out.</Empty>
                    ) : (
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>To</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead>What came of it</TableHead>
                                    <TableHead>When</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {messages.data.map((message) => (
                                    <TableRow key={message.id}>
                                        <TableCell className="font-medium">{message.email}</TableCell>
                                        <TableCell>
                                            <Status value={message.status} />
                                        </TableCell>
                                        <TableCell className="whitespace-normal">
                                            <Outcome message={message} />
                                        </TableCell>
                                        <TableCell className="text-muted-foreground">
                                            {message.sent_at && new Date(message.sent_at).toLocaleString()}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    )}
                    <Pager page={messages} />
                </CardContent>
            </Card>
        </>
    );
}

function Preview({ path, subject }: { path: string; subject: string }) {
    const [html, setHtml] = useState('');
    const http = useHttp<Record<string, never>, { html: string }>({});

    return (
        <EditDialog
            title={subject}
            trigger={
                <Button
                    variant="outline"
                    onClick={() => void http.get(`${path}/preview`, { onSuccess: (answer) => setHtml(answer.html) })}
                >
                    See the email
                </Button>
            }
        >
            {() => (
                <iframe
                    title={`The email ${subject}`}
                    srcDoc={html}
                    sandbox=""
                    className="h-[60vh] w-full rounded-md border bg-white"
                />
            )}
        </EditDialog>
    );
}
