import { ExternalLink } from 'lucide-react';

import type { Release } from '@/lib/whats-new';

export const whatsNewPath = '/admin/whats-new';

export function Notes({ release, heading: Heading }: { release: Release; heading: 'h3' }) {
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
