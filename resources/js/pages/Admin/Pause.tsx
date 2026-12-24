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
                        : 'Nothing leaves it.'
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
                        <strong className="font-semibold">If it does,</strong> make sure that the old one is off, then
                        switch everything on. Slate starts to sync, send emails and texts, publish posts and take
                        payments again.
                    </p>
                    <p>
                        <strong className="font-semibold">If it is only a copy,</strong> leave it paused. It has the
                        same keys as your real store, so it would write to the same customers and change the same
                        products.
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
                            <h2>What starts then</h2>
                        </CardTitle>
                        <p className="text-sm text-muted-foreground">
                            {backup_from
                                ? "The old store may have done some of this after the backup was made. Cancel what mustn't go out twice, such as a campaign or a post."
                                : 'This has been waiting since the store was paused.'}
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
