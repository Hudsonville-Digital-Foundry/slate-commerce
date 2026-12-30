import { usePage } from '@inertiajs/react';
import { type ReactNode, useState } from 'react';

import { PoweredBy } from '@/components/mark';
import { DialogContainer } from '@/components/ui/dialog';
import { fontFaces, type Look, styleOf } from '@/lib/branding';
import { cn } from '@/lib/utils';

interface StorePageProps {
    store: { name: string; url: string };
    /** What is on the other side of the header. */
    note?: ReactNode;
    /** How wide the header is, to match the page below it. */
    width?: string;
    /** Shows this look instead of the one that the store saved, as a part of another page. */
    preview?: Look;
    children: ReactNode;
}

/** The frame around every page that Slate hosts for a store's customers, in the store's own look. */
export function StorePage({ store, note, width = 'max-w-5xl', preview, children }: StorePageProps) {
    const { branding } = usePage().props;
    const [page, setPage] = useState<HTMLElement | null>(null);
    const look = preview ?? branding;
    const { scheme, style, header } = look ? styleOf(look) : {};

    return (
        <div
            ref={setPage}
            data-store-page
            data-scheme={scheme}
            style={style}
            className={cn('flex flex-col bg-background text-foreground', !preview && 'min-h-screen')}
        >
            {look && <style>{fontFaces(look)}</style>}
            {!preview && scheme && <style>{`:root{color-scheme:${scheme}}`}</style>}
            <header className="border-b" style={header}>
                <div className={cn('mx-auto flex items-center justify-between gap-4 px-4 py-4', width)}>
                    <a
                        href={store.url}
                        className="min-w-0 rounded text-lg font-semibold tracking-tight outline-none focus-visible:ring-2 focus-visible:ring-current focus-visible:ring-offset-4 focus-visible:ring-offset-transparent"
                    >
                        <StoreName name={store.name} logo={look?.logo?.url} />
                    </a>
                    {note && <div className="shrink-0 text-sm">{note}</div>}
                </div>
            </header>
            <div className="flex flex-1 flex-col *:w-full">
                <DialogContainer value={page}>{children}</DialogContainer>
            </div>
            {look?.credits_slate !== false && (
                <footer className="border-t py-5">
                    <PoweredBy />
                </footer>
            )}
        </div>
    );
}

function StoreName({ name, logo }: { name: string; logo?: string }) {
    return logo ? (
        <img src={logo} alt={name} className="h-12 max-w-full object-contain object-left" />
    ) : (
        <span data-store-name>{name}</span>
    );
}
