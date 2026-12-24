import { Link, router } from '@inertiajs/react';
import { useState } from 'react';

import { PageHeader } from '@/components/admin';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { formatDate } from '@/lib/money';

interface Props {
    /** When the backup that this copy came from was made, or null when someone paused the store. */
    backup_from: string | null;
    waiting: { name: string; path: string; waiting: number }[];
}

export default function Pause({ backup_from, waiting }: Props) {
    const [busy, setBusy] = useState(false);

    return (
        <>
            <PageHeader
                title="This store is paused"
                description={
                    backup_from
                        ? `It was restored from a backup of ${formatDate(backup_from)}, and nothing leaves it.`
                        : 'Nothing leaves it until you switch everything on.'
                }
            />
            <Card>
                <CardHeader>
                    <CardTitle>
                        <h2>Does this replace your real store?</h2>
                    </CardTitle>
                </CardHeader>
                <CardContent className="grid max-w-2xl gap-4 text-sm">
                    <p>
                        <strong className="font-semibold">If it does,</strong> make sure the old one is off, then switch
                        everything on. Slate goes back to syncing, sending emails and texts, publishing posts, and
                        taking payments.
                    </p>
                    <p>
                        <strong className="font-semibold">If it's only a copy,</strong> leave it paused. It has the same
                        keys as your real store, so it would email the same customers and change the same products.
                    </p>
                    <Button
                        className="w-fit"
                        disabled={busy}
                        onClick={() =>
                            router.delete('/admin/pause', {
                                onStart: () => setBusy(true),
                                onFinish: () => setBusy(false),
                            })
                        }
                    >
                        Switch everything on
                    </Button>
                </CardContent>
            </Card>
            {waiting.length > 0 && (
                <Card>
                    <CardHeader>
                        <CardTitle>
                            <h2>What's been waiting</h2>
                        </CardTitle>
                        <p className="text-sm text-muted-foreground">
                            {backup_from
                                ? 'Your old store may have done some of this after the backup was made. Cancel anything that already went out, such as a campaign, a text, or a post.'
                                : 'This starts when you switch everything on.'}
                        </p>
                    </CardHeader>
                    <CardContent>
                        <ul className="grid gap-2 text-sm">
                            {waiting.map((work) => (
                                <li key={work.name} className="flex justify-between gap-3">
                                    <Link href={work.path} className="font-medium underline-offset-4 hover:underline">
                                        {work.name}
                                    </Link>
                                    <span className="text-muted-foreground tabular-nums">{work.waiting} waiting</span>
                                </li>
                            ))}
                        </ul>
                    </CardContent>
                </Card>
            )}
        </>
    );
}
