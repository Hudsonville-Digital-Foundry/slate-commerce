import { router, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { Globe } from 'lucide-react';

import { Confirm, Empty, PageHeader, Status } from '@/components/admin';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { formatDate } from '@/lib/money';

interface Release {
    id: number;
    source: string;
    files: number;
    bytes: number;
    active: boolean;
    created_at: string;
}

interface Props {
    releases: Release[];
    url: string;
    /** A server of its own shows the site, so releases don't matter. */
    has_server: boolean;
}

export default function Site({ releases, url, has_server: hasServer }: Props) {
    const form = useForm<{ site: File | null }>({ site: null });

    const submit = (event: FormEvent) => {
        event.preventDefault();
        form.post('/admin/site');
    };

    if (hasServer) {
        return (
            <>
                <PageHeader ofStore title="Site files">
                    <Button asChild variant="outline">
                        <a href={url} target="_blank" rel="noreferrer">
                            View site
                        </a>
                    </Button>
                </PageHeader>
                <Card>
                    <CardContent>
                        <Empty icon={Globe} title="Your site runs next to Slate">
                            It has a server of its own, which STOREFRONT_SERVER in Slate's settings names. To put a new
                            version online, update that server.
                        </Empty>
                    </CardContent>
                </Card>
            </>
        );
    }

    return (
        <>
            <PageHeader ofStore title="Site files">
                {releases.some((release) => release.active) && (
                    <>
                        <Button asChild variant="outline">
                            <a href={url} target="_blank" rel="noreferrer">
                                View site
                            </a>
                        </Button>
                        <Confirm
                            label="Take offline"
                            question="Take the site offline? Shoppers won't see your storefront."
                            href="/admin/site"
                        />
                    </>
                )}
            </PageHeader>
            <Card>
                <CardHeader>
                    <CardTitle>
                        <h2>Deploy</h2>
                    </CardTitle>
                    <p className="text-sm text-muted-foreground">
                        Upload a zip of the folder that your build makes, with index.html at the top. It goes live at
                        once. Only deploy code you trust, because it runs on the same address as this admin.
                    </p>
                </CardHeader>
                <CardContent>
                    <form onSubmit={submit} className="grid max-w-md gap-3">
                        <Input
                            type="file"
                            accept=".zip"
                            required
                            aria-label="Zip file"
                            onChange={(event) => form.setData('site', event.target.files?.[0] ?? null)}
                        />
                        {form.errors.site && (
                            <p role="alert" className="text-sm text-destructive">
                                {form.errors.site}
                            </p>
                        )}
                        <Button disabled={form.processing} className="w-fit">
                            {form.processing ? `Uploading ${form.progress?.percentage ?? 0}%` : 'Deploy'}
                        </Button>
                    </form>
                </CardContent>
            </Card>
            <Card>
                <CardHeader>
                    <CardTitle>
                        <h2>Releases</h2>
                    </CardTitle>
                </CardHeader>
                <CardContent className="text-sm">
                    {releases.length === 0 ? (
                        <Empty icon={Globe} title="Nothing has been deployed yet">
                            Until you deploy a site, shoppers see a placeholder page at your address.
                        </Empty>
                    ) : (
                        <ul className="divide-y">
                            {releases.map((release) => (
                                <li key={release.id} className="flex items-center justify-between gap-4 py-2">
                                    <div>
                                        <p className="flex items-center gap-2 font-medium">
                                            Release {release.id}
                                            {release.active && <Status value="live" />}
                                        </p>
                                        <p className="text-muted-foreground">
                                            {formatDate(release.created_at)} by {release.source}, {release.files} files,{' '}
                                            {(release.bytes / 1_000_000).toFixed(1)} MB
                                        </p>
                                    </div>
                                    {!release.active && (
                                        <Button
                                            variant="outline"
                                            size="sm"
                                            onClick={() => router.post(`/admin/site/releases/${release.id}/activate`)}
                                        >
                                            Make live
                                        </Button>
                                    )}
                                </li>
                            ))}
                        </ul>
                    )}
                </CardContent>
            </Card>
        </>
    );
}
