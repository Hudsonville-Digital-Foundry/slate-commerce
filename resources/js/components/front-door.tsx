import { Head } from '@inertiajs/react';
import type { ReactNode } from 'react';

import { Mark, PoweredBy } from '@/components/mark';
import { Card, CardContent } from '@/components/ui/card';

/** A page for staff who aren't signed in yet. */
export function FrontDoor({
    title,
    heading = title,
    description,
    children,
}: {
    title: string;
    heading?: string;
    description: string;
    children: ReactNode;
}) {
    return (
        <main className="grid min-h-screen place-items-center p-4">
            <Head title={title} />
            <div className="grid w-full max-w-sm gap-6">
                <div className="grid justify-items-center gap-3 text-center">
                    <Mark className="size-10" />
                    <div>
                        <h1 className="text-xl font-semibold tracking-tight">{heading}</h1>
                        <p className="mt-1 text-sm text-muted-foreground">{description}</p>
                    </div>
                </div>
                <Card>
                    <CardContent>{children}</CardContent>
                </Card>
                <PoweredBy />
            </div>
        </main>
    );
}

/** Tells the owner of a store without accounts how to get in. */
export function NewLink() {
    return (
        <p className="text-sm">
            Run <code>./slate setup:link</code> in Slate&rsquo;s folder on your server. It gives you a link to make your
            account with, which works for 24 hours.
        </p>
    );
}
