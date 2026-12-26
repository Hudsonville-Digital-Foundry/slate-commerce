import { router, useForm } from '@inertiajs/react';
import { ExternalLink, Mail, Send } from 'lucide-react';
import { type FormEvent } from 'react';

import { Confirm, Notice, PageHeader, Status } from '@/components/admin';
import { EventFields, NextDates } from '@/components/events';
import { TextAreaField, TextField } from '@/components/field';
import { Picture } from '@/components/picture';
import { RichTextField } from '@/components/rich-text';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { type Article as Written, kinds } from '@/lib/articles';
import { toField } from '@/lib/social';

const root = '/admin/website';

interface Props {
    article: Written;
    /** Where the store's site is, if Slate knows. */
    address: string;
    /** When an event takes place next. */
    dates?: { id: number; starts_at: string; canceled_at: string | null }[];
}

export default function Article({ article, address, dates = [] }: Props) {
    const names = kinds[article.kind];
    const path = `${root}/articles/${article.id}`;
    const isNew = article.id === 0;

    return (
        <>
            <PageHeader
                ofStore
                title={isNew ? `New ${names.one.toLowerCase()}` : names.one}
                back={{ href: `${root}?kind=${article.kind}`, label: names.many }}
            >
                {!isNew && (
                    <>
                        <Status value={article.status} />
                        {article.kind !== 'guide' && (
                            <Confirm
                                label="Delete"
                                question={
                                    article.status === 'published'
                                        ? 'Delete this? Your site stops showing it at once.'
                                        : 'Delete this?'
                                }
                                href={path}
                            />
                        )}
                        {article.status !== 'draft' && (
                            <Button
                                variant="outline"
                                onClick={() => router.delete(`${path}/publication`, { preserveScroll: true })}
                            >
                                {article.status === 'published' ? 'Take offline' : "Don't publish"}
                            </Button>
                        )}
                        {article.status === 'published' && address && (
                            <Button asChild variant="outline">
                                <a
                                    href={address.replace(/\/$/, '') + names.folder + article.handle}
                                    target="_blank"
                                    rel="noreferrer"
                                >
                                    See it <ExternalLink aria-hidden />
                                </a>
                            </Button>
                        )}
                    </>
                )}
            </PageHeader>
            {article.kind === 'guide' && article.status === 'draft' && (
                <Notice tone="info">
                    Only your staff can read this guide. Your customers get what's on this page once you publish it.
                    They never see its note, costs, parts, or the repairs it helped with, so check that the text itself
                    doesn't mention any of that.
                </Notice>
            )}
            {article.changed && article.status === 'published' && (
                <Notice>Your site still shows what you published before. Publish to show these changes.</Notice>
            )}
            {article.changed && article.status === 'scheduled' && (
                <Notice>What you scheduled doesn't have these changes yet. Schedule it again to include them.</Notice>
            )}
            {article.status === 'scheduled' && article.published_at && (
                <Notice tone="info">
                    Your site shows this from {new Date(article.published_at).toLocaleString()} on.
                </Notice>
            )}
            <Editor key={article.id} article={article} />
            {article.kind === 'event' && !isNew && <NextDates articleId={article.id} dates={dates} />}
        </>
    );
}

function Editor({ article }: { article: Written }) {
    const names = kinds[article.kind];
    const form = useForm({
        kind: article.kind,
        title: article.title,
        body: article.body,
        summary: article.summary,
        author: article.author,
        tags: article.tags.join(', '),
        image_url: article.image_url,
        image_alt: article.image_alt,
        seo_title: article.seo_title,
        seo_description: article.seo_description,
        handle: article.handle,
        published_at: article.published_at,
        event: article.event && {
            ...article.event,
            // Imported events are in UTC until someone who knows better saves them...
            time_zone:
                article.event.time_zone && article.event.time_zone !== 'UTC'
                    ? article.event.time_zone
                    : Intl.DateTimeFormat().resolvedOptions().timeZone,
        },
    });
    const { data, processing } = form;
    const errors = form.errors as Record<string, string | undefined>;
    const live = article.status === 'published';
    const later = !!data.published_at && new Date(data.published_at) > new Date();

    const send = (publish: boolean) => {
        form.transform((now) => ({
            ...now,
            publish,
            tags: now.tags
                .split(',')
                .map((tag) => tag.trim())
                .filter(Boolean),
        }));
        const options = {
            preserveScroll: true,
            onSuccess: ({ props }: { props: object }) => {
                const { published_at } = (props as Props).article;
                form.setDefaults();
                form.setDefaults('published_at', published_at);
                form.setData('published_at', published_at);
            },
        };

        if (article.id === 0) {
            form.post(`${root}/articles`, options);
        } else {
            form.put(`${root}/articles/${article.id}`, options);
        }
    };

    const submit = (event: FormEvent) => {
        event.preventDefault();
        send(false);
    };

    return (
        <form onSubmit={submit} className="grid items-start gap-6 lg:grid-cols-3">
            <div className="grid min-w-0 gap-6 lg:col-span-2">
                <Card>
                    <CardContent className="grid min-w-0 gap-5">
                        <TextField
                            label="Title"
                            value={data.title}
                            error={errors.title}
                            onChange={(title) => form.setData('title', title)}
                        />
                        <RichTextField
                            media="pictures and videos"
                            label="Text"
                            value={data.body}
                            error={errors.body}
                            onChange={(body) => form.setData('body', body)}
                        />
                        {article.kind !== 'page' && (
                            <TextAreaField
                                label="Summary"
                                rows={3}
                                help={`Your site shows it in the list of ${names.many.toLowerCase()}.`}
                                value={data.summary}
                                error={errors.summary}
                                onChange={(summary) => form.setData('summary', summary)}
                            />
                        )}
                    </CardContent>
                </Card>
                {data.event && (
                    <EventFields
                        event={data.event}
                        errors={errors}
                        onChange={(event) => form.setData((now) => ({ ...now, event: { ...now.event!, ...event } }))}
                    />
                )}
                <Card>
                    <CardHeader>
                        <CardTitle>Search engines</CardTitle>
                    </CardHeader>
                    <CardContent className="grid gap-5">
                        <TextField
                            label="Title for search engines"
                            help="Leave it empty to use the title."
                            value={data.seo_title}
                            error={errors.seo_title}
                            onChange={(title) => form.setData('seo_title', title)}
                        />
                        <TextAreaField
                            label="Description"
                            rows={2}
                            help="One or two sentences that make someone want to read it."
                            value={data.seo_description}
                            error={errors.seo_description}
                            onChange={(description) => form.setData('seo_description', description)}
                        />
                        <TextField
                            label="Handle"
                            help={
                                live
                                    ? `The end of its address, after ${names.folder}. A change shows at once, and the old address leads to the new one.`
                                    : `The end of its address, after ${names.folder}. A new ${names.one.toLowerCase()} gets it from the title when you leave it empty.`
                            }
                            value={data.handle}
                            error={errors.handle}
                            onChange={(handle) => form.setData('handle', handle)}
                        />
                    </CardContent>
                </Card>
            </div>
            <div className="grid min-w-0 grid-cols-1 gap-6">
                <Card>
                    <CardHeader>
                        <CardTitle>Publish</CardTitle>
                    </CardHeader>
                    <CardContent className="grid gap-4">
                        <TextField
                            label="Date and time"
                            help={
                                live
                                    ? 'In your own time zone.'
                                    : 'In your own time zone. Leave it empty to publish it right away.'
                            }
                            type="datetime-local"
                            value={toField(data.published_at)}
                            error={errors.published_at}
                            onChange={(at) => form.setData('published_at', at ? new Date(at).toISOString() : null)}
                        />
                        <div className="flex flex-wrap gap-2">
                            <Button type="button" disabled={processing} onClick={() => send(true)}>
                                {later && !live ? 'Schedule' : live ? 'Publish changes' : 'Publish'}
                            </Button>
                            <Button variant="outline" disabled={processing}>
                                Save draft
                            </Button>
                        </div>
                        <p className="text-xs text-muted-foreground">
                            {form.isDirty ? 'You have changes that are not saved.' : 'Drafts are only for your staff.'}
                        </p>
                    </CardContent>
                </Card>
                {article.id !== 0 && article.kind !== 'page' && <Announce article={article} />}
                <Card>
                    <CardHeader>
                        <CardTitle>Picture</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <Picture
                            url={data.image_url}
                            alt={data.image_alt}
                            error={errors.image_url}
                            onChange={(image) => form.setData((now) => ({ ...now, ...image }))}
                        />
                    </CardContent>
                </Card>
                {article.kind === 'post' && (
                    <Card>
                        <CardHeader>
                            <CardTitle>About this post</CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-5">
                            <TextField
                                label="Author"
                                value={data.author}
                                error={errors.author}
                                onChange={(author) => form.setData('author', author)}
                            />
                            <TextField
                                label="Tags"
                                help="Put commas between them."
                                value={data.tags}
                                error={errors.tags}
                                onChange={(tags) => form.setData('tags', tags)}
                            />
                        </CardContent>
                    </Card>
                )}
            </div>
        </form>
    );
}

/** Drafts an email or a social post about what is published. */
function Announce({ article }: { article: Written }) {
    const form = useForm({});
    const errors = form.errors as Record<string, string | undefined>;
    const start = (what: string) => form.post(`${root}/articles/${article.id}/${what}`);

    return (
        <Card>
            <CardHeader>
                <CardTitle>Tell people about it</CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4 text-sm">
                {article.status === 'draft' ? (
                    <p className="text-muted-foreground">
                        Once this is published or scheduled, Slate can write the first draft of an email or a social
                        post about it.
                    </p>
                ) : (
                    <>
                        <p className="text-muted-foreground">
                            Slate writes a first draft from what you published. You check it, and decide when it goes
                            out.
                        </p>
                        <div className="flex flex-wrap gap-2">
                            <Button
                                type="button"
                                variant="outline"
                                disabled={form.processing}
                                onClick={() => start('campaigns')}
                            >
                                <Mail aria-hidden /> Draft an email
                            </Button>
                            <Button
                                type="button"
                                variant="outline"
                                disabled={form.processing}
                                onClick={() => start('social-posts')}
                            >
                                <Send aria-hidden /> Draft a social post
                            </Button>
                        </div>
                        {article.status === 'scheduled' && (
                            <p className="text-xs text-muted-foreground">
                                The link only works once this is public, so don't send the email before that.
                            </p>
                        )}
                        {errors.article && (
                            <p role="alert" className="text-destructive">
                                {errors.article}
                            </p>
                        )}
                    </>
                )}
            </CardContent>
        </Card>
    );
}
