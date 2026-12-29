import { Link, router, usePage } from '@inertiajs/react';
import { CircleCheck } from 'lucide-react';
import { type ReactNode, useEffect } from 'react';

import { Mark } from '@/components/mark';
import { Button } from '@/components/ui/button';

/** The guided setup has the whole screen, because the rest of the admin is a lot to take in on day one. */
export function SetupLayout({ children }: { children: ReactNode }) {
    const { props, flash } = usePage();
    const managed = props.store.id;

    // The same as in the admin: a form is about the store that its page shows.
    useEffect(
        () =>
            router.on('before', ({ detail: { visit } }) => {
                if (visit.method !== 'get') {
                    visit.headers['X-Store'] = String(managed);
                }
            }),
        [managed],
    );

    return (
        <div className="min-h-screen">
            <header className="flex items-center gap-2.5 border-b px-4 py-3 md:px-8">
                <Mark />
                <p className="min-w-0 flex-1 truncate font-semibold tracking-tight">{props.store.name}</p>
                <Button asChild variant="ghost" size="sm">
                    <Link href="/admin">Finish later</Link>
                </Button>
            </header>
            <div className="mx-auto grid w-full max-w-5xl gap-6 p-4 pb-16 md:p-8">
                {flash.success && (
                    <p
                        role="status"
                        className="flex items-start gap-3 rounded-lg border bg-card px-4 py-3 text-sm shadow-sm"
                    >
                        <CircleCheck className="mt-0.5 size-4 shrink-0 text-brand-strong" aria-hidden />
                        {flash.success}
                    </p>
                )}
                {children}
            </div>
        </div>
    );
}
