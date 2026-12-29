import { router, usePage } from '@inertiajs/react';
import { ExternalLink } from 'lucide-react';
import { useState } from 'react';

import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import type { Release } from '@/lib/whats-new';

export const whatsNewPath = '/admin/whats-new';

/** Opens by itself after an update, with everything since someone last looked. */
export function WhatsNew() {
    const { news } = usePage().props;
    const [closed, setClosed] = useState('');

    if (!news || news.releases.length === 0) {
        return null;
    }

    const { version, releases } = news;
    const close = () => {
        setClosed(version);
        router.put(whatsNewPath, { version }, { only: ['news'], preserveScroll: true, preserveState: true });
    };

    return (
        <Dialog open={closed !== version} onOpenChange={(open) => !open && close()}>
            <DialogContent
                className="max-h-[85vh] grid-rows-[auto_minmax(0,1fr)_auto] sm:max-w-xl"
                onOpenAutoFocus={(event) => {
                    // Otherwise it goes to the first guide...
                    event.preventDefault();
                    (event.currentTarget as HTMLElement).focus();
                }}
            >
                <DialogHeader className="pr-6 text-left">
                    <DialogTitle>What&rsquo;s new in Slate</DialogTitle>
                    <DialogDescription>
                        {releases.length > 1
                            ? `${releases.length} updates came out since you last looked. The newest is at the top.`
                            : 'Slate has been updated since you last looked.'}
                    </DialogDescription>
                </DialogHeader>
                <div
                    role="region"
                    aria-label="What changed"
                    tabIndex={0}
                    className="-mx-6 grid gap-6 overflow-y-auto border-y px-6 py-5 outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
                >
                    {releases.map((release) => (
                        <section key={release.version} className="grid gap-4">
                            {releases.length > 1 && (
                                <h3 className="text-xs font-medium text-muted-foreground">
                                    Version {release.version.slice(1)}
                                </h3>
                            )}
                            <Notes release={release} heading={releases.length > 1 ? 'h4' : 'h3'} />
                        </section>
                    ))}
                </div>
                <DialogFooter>
                    <Button type="button" onClick={close}>
                        Got it
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
}

export function Notes({ release, heading: Heading }: { release: Release; heading: 'h3' | 'h4' }) {
    return (
        <ul className="grid gap-4">
            {release.notes.map(({ title, text, guide }) => (
                <li key={title} className="border-l-2 border-brand-strong pl-4 text-sm">
                    <Heading className="font-medium">{title}</Heading>
                    <p className="mt-1 text-muted-foreground">{text}</p>
                    {guide && (
                        <a
                            href={`https://slate.hudsonvilledigital.com/docs/${guide}/`}
                            target="_blank"
                            rel="noreferrer"
                            aria-label={`Read the guide about: ${title}`}
                            className="mt-1.5 inline-flex items-center gap-1 rounded font-medium underline underline-offset-4 outline-none focus-visible:ring-2 focus-visible:ring-ring"
                        >
                            Read the guide
                            <ExternalLink className="size-3.5" aria-hidden />
                        </a>
                    )}
                </li>
            ))}
        </ul>
    );
}
