import { Link } from '@inertiajs/react';

import { Confirm, PageHeader } from '@/components/admin';
import { Lessons } from '@/components/repair-guides';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { useCan } from '@/lib/access';
import { duration, type Guide, type Lesson, type Revision, titleOf } from '@/lib/guides';
import { formatDate, useMoney } from '@/lib/money';
import { nameOf } from '@/lib/parts';

interface Props {
    guide: Guide;
    history: Revision[];
    /** The repairs that this helped with. */
    repairs: Lesson[];
    website: { article_id: number; public: boolean; scheduled: boolean; changed: boolean };
}

export default function Show({ guide, history, repairs, website }: Props) {
    const { money } = useMoney();
    const can = useCan();
    const parts = guide.parts ?? [];

    return (
        <>
            <PageHeader
                title={titleOf(guide)}
                description={[guide.device, guide.fault].filter(Boolean).join(', ')}
                back={{ href: '/admin/guides', label: 'Repair guides' }}
            >
                {can('repairs.manage') && (
                    <Confirm
                        label="Delete"
                        question={
                            website.public
                                ? 'Delete this guide and its history? Your website stops showing it at once.'
                                : 'Delete this guide and its history?'
                        }
                        href={`/admin/guides/${guide.id}`}
                    />
                )}
                {can('repairs.work') && (
                    <Button asChild>
                        <Link href={`/admin/guides/${guide.id}/edit`}>Edit</Link>
                    </Button>
                )}
            </PageHeader>
            <div className="grid items-start gap-6 lg:grid-cols-3">
                <div className="grid min-w-0 gap-6 lg:col-span-2">
                    <Card>
                        <CardContent>
                            {guide.article.current_revision.body ? (
                                <div
                                    className="written min-w-0 break-words"
                                    // The server cleaned it when it was saved...
                                    dangerouslySetInnerHTML={{ __html: guide.article.current_revision.body }}
                                />
                            ) : (
                                <p className="text-sm text-muted-foreground">There are no steps yet.</p>
                            )}
                        </CardContent>
                    </Card>
                    {repairs.length > 0 && (
                        <Card>
                            <CardHeader>
                                <CardTitle>
                                    <h2>Repairs that used it</h2>
                                </CardTitle>
                            </CardHeader>
                            <CardContent>
                                <Lessons lessons={repairs} />
                            </CardContent>
                        </Card>
                    )}
                </div>
                <div className="grid gap-6">
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>Work and parts</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-4 text-sm">
                            <div className="flex justify-between gap-3">
                                <p>
                                    {guide.labor_title || 'Labor'}
                                    <span className="block text-muted-foreground">{duration(guide.labor_minutes)}</span>
                                </p>
                                <p className="tabular-nums">{money(guide.labor_price)}</p>
                            </div>
                            {parts.map((part) => (
                                <div key={part.id} className="flex justify-between gap-3">
                                    <p>
                                        {part.quantity} × {nameOf(part.variant)}
                                        <span className="block text-muted-foreground">
                                            {part.variant?.levels?.reduce((sum, l) => sum + l.on_hand, 0) ?? 0} on hand
                                        </span>
                                    </p>
                                    <p className="tabular-nums">{money(part.quantity * (part.variant?.price ?? 0))}</p>
                                </div>
                            ))}
                        </CardContent>
                    </Card>
                    {guide.note && (
                        <Card>
                            <CardHeader>
                                <CardTitle>
                                    <h2>Note for staff</h2>
                                </CardTitle>
                            </CardHeader>
                            <CardContent className="text-sm whitespace-pre-line">{guide.note}</CardContent>
                        </Card>
                    )}
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>On your website</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid justify-items-start gap-3 text-sm">
                            <p className="text-muted-foreground">
                                {website.public
                                    ? 'Your customers can read the title and the steps. The rest stays with your staff.'
                                    : website.scheduled
                                      ? 'It has a date to go on your website. Until then, only your staff can read it.'
                                      : 'Only your staff can read this guide.'}
                                {website.changed && " The latest changes aren't on it yet."}
                            </p>
                            {can('website.manage') && (
                                <Button asChild variant="outline" size="sm">
                                    <Link href={`/admin/website/articles/${website.article_id}`}>
                                        {website.public || website.scheduled ? 'Manage' : 'Share it on your website'}
                                    </Link>
                                </Button>
                            )}
                        </CardContent>
                    </Card>
                    <Card>
                        <CardHeader>
                            <CardTitle>
                                <h2>History</h2>
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-3 text-sm">
                            {history.map((revision, index) => (
                                <details key={revision.id} className="min-w-0">
                                    <summary className="cursor-pointer">
                                        {formatDate(revision.updated_at)}
                                        {revision.user && `, ${revision.user.name}`}
                                        {index === 0 && ' (now)'}
                                    </summary>
                                    <div className="mt-2 grid gap-2 rounded-md border p-3">
                                        <p className="font-medium">{revision.title}</p>
                                        <div
                                            className="written min-w-0 break-words"
                                            dangerouslySetInnerHTML={{ __html: revision.body }}
                                        />
                                    </div>
                                </details>
                            ))}
                        </CardContent>
                    </Card>
                </div>
            </div>
        </>
    );
}
