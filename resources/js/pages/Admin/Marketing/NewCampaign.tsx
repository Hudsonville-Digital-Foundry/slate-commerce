import { router, useHttp } from '@inertiajs/react';
import { FilePlus2 } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';

import { PageHeader } from '@/components/admin';
import { Button } from '@/components/ui/button';

interface Template {
    id: string;
    name: string;
    description: string;
}

interface Earlier {
    id: number;
    name: string;
    subject: string;
    updated_at: string;
}

const path = '/admin/marketing/campaigns';

/** Starts a campaign from a template, an earlier email, or nothing. */
export default function NewCampaign({ templates, campaigns }: { templates: Template[]; campaigns: Earlier[] }) {
    const [starting, setStarting] = useState(false);
    const start = (to: string, data: Record<string, string | never[]> = {}) =>
        router.post(to, data, { onStart: () => setStarting(true), onFinish: () => setStarting(false) });

    return (
        <>
            <PageHeader
                ofStore
                title="New campaign"
                description="Pick something to start from. Each one already has your look, and you can change everything."
                back={{ href: path, label: 'Campaigns' }}
            />
            <ul className="grid grid-cols-2 gap-4 lg:grid-cols-3 xl:gap-6">
                {templates.map((template) => (
                    <li key={template.id}>
                        <button
                            type="button"
                            disabled={starting}
                            className="group grid size-full content-start overflow-hidden rounded-xl border bg-card text-left shadow-sm outline-none hover:border-ring focus-visible:ring-2 focus-visible:ring-ring"
                            onClick={() => start(`/admin/marketing/templates/${template.id}/campaigns`)}
                        >
                            <Thumbnail id={template.id} />
                            <span className="grid gap-1 border-t p-4">
                                <span className="font-medium group-hover:underline group-hover:underline-offset-4">
                                    {template.name}
                                </span>
                                <span className="text-sm text-muted-foreground">{template.description}</span>
                            </span>
                        </button>
                    </li>
                ))}
                <li>
                    <button
                        type="button"
                        disabled={starting}
                        className="grid size-full min-h-48 place-content-center justify-items-center gap-2 rounded-xl border border-dashed p-4 text-center outline-none hover:border-ring focus-visible:ring-2 focus-visible:ring-ring"
                        onClick={() => start(path, { name: 'New email', blocks: [] })}
                    >
                        <FilePlus2 className="size-6 text-brand-strong" aria-hidden />
                        <span className="font-medium">Start empty</span>
                        <span className="text-sm text-muted-foreground">Build it from the first part up.</span>
                    </button>
                </li>
            </ul>
            {campaigns.length > 0 && (
                <section className="grid min-w-0 gap-3 *:min-w-0">
                    <h2 className="text-lg font-semibold">Or start from one of your own</h2>
                    <ul className="divide-y rounded-xl border bg-card">
                        {campaigns.map((campaign) => (
                            <li key={campaign.id} className="flex items-center gap-4 px-4 py-3">
                                <div className="min-w-0 flex-1">
                                    <p className="truncate font-medium">{campaign.name}</p>
                                    <p className="truncate text-sm text-muted-foreground">
                                        {campaign.subject || 'No subject yet'},{' '}
                                        {new Date(campaign.updated_at).toLocaleDateString()}
                                    </p>
                                </div>
                                <Button
                                    variant="outline"
                                    size="sm"
                                    disabled={starting}
                                    aria-label={`Make a copy of ${campaign.name}`}
                                    onClick={() => start(`${path}/${campaign.id}/copies`)}
                                >
                                    Make a copy
                                </Button>
                            </li>
                        ))}
                    </ul>
                </section>
            )}
        </>
    );
}

const width = 640;

/** The template as an email, with the store's look and products, only smaller. */
function Thumbnail({ id }: { id: string }) {
    const box = useRef<HTMLSpanElement>(null);
    const [scale, setScale] = useState(0.5);
    const [html, setHtml] = useState('');
    const http = useHttp<Record<string, never>, { html: string }>({});

    useEffect(() => {
        void http.get(`/admin/marketing/templates/${id}`, { onSuccess: (answer) => setHtml(answer.html) });
        // oxlint-disable-next-line react-hooks/exhaustive-deps
    }, [id]);

    useEffect(() => {
        const observer = new ResizeObserver(([entry]) => entry && setScale(entry.contentRect.width / width));

        if (box.current) {
            observer.observe(box.current);
        }

        return () => observer.disconnect();
    }, []);

    return (
        <span ref={box} className="relative block aspect-[4/5] overflow-hidden bg-muted">
            {html && (
                <iframe
                    title=""
                    aria-hidden
                    tabIndex={-1}
                    srcDoc={html}
                    sandbox=""
                    scrolling="no"
                    className="pointer-events-none absolute top-0 left-0 origin-top-left border-0"
                    style={{ width, height: width * 1.25, transform: `scale(${scale})` }}
                />
            )}
        </span>
    );
}
