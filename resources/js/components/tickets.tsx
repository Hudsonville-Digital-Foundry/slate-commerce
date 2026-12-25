import type { ReactNode } from 'react';

import { PoweredBy } from '@/components/mark';
import { type PublicDate, span } from '@/lib/events';

interface TicketsPageProps {
    store: { name: string; url: string };
    children: ReactNode;
}

export function TicketsPage({ store, children }: TicketsPageProps) {
    return (
        <div className="flex min-h-screen flex-col bg-background">
            <header className="border-b">
                <div className="mx-auto max-w-xl px-4 py-4">
                    <a
                        href={store.url}
                        className="rounded text-lg font-semibold tracking-tight outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
                    >
                        {store.name}
                    </a>
                </div>
            </header>
            <main className="mx-auto grid w-full max-w-xl flex-1 content-start gap-6 px-4 py-10 text-sm">
                {children}
            </main>
            <footer className="border-t py-5">
                <PoweredBy />
            </footer>
        </div>
    );
}

/** What the event is, and when and where. The time is that of the place. */
export function EventFacts({ event }: { event: PublicDate }) {
    return (
        <div className="grid gap-2">
            <h1 className="text-2xl font-semibold tracking-tight break-words">{event.title}</h1>
            <p className="text-base">{span(event.starts_at, event.ends_at, event.time_zone)}</p>
            {(event.place || event.address) && (
                <address className="whitespace-pre-line text-muted-foreground not-italic">
                    {[event.place, event.address].filter(Boolean).join('\n')}
                </address>
            )}
        </div>
    );
}
