import { router, useForm, useHttp, usePoll } from '@inertiajs/react';
import { ExternalLink, Trash2 } from 'lucide-react';
import { type FormEvent, useState } from 'react';

import { Confirm, Empty, Notice, PageHeader, Status } from '@/components/admin';
import { CheckField, TextAreaField, TextField } from '@/components/field';
import { ProductPicker } from '@/components/marketing';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { type NetworkNames, type Place, type SocialImage, type SocialPost, toField } from '@/lib/social';

const calendar = '/admin/marketing/social';

interface Props {
    post: SocialPost;
    accounts: Place[];
    /** Why the draft can't go out as it was saved. */
    problems: string[];
    networks: NetworkNames;
}

export default function Post({ post, accounts, problems, networks }: Props) {
    const [refused, setRefused] = useState('');
    const path = `${calendar}/posts/${post.id}`;
    const act = {
        preserveScroll: true,
        onSuccess: () => setRefused(''),
        onError: (errors: Record<string, string>) => setRefused(Object.values(errors).join(' ')),
    };
    const draft = post.status === 'draft';
    const pending = post.status === 'scheduled' && new Date(post.scheduled_at ?? 0) > new Date();

    return (
        <>
            <PageHeader
                ofStore={post.store_id}
                title={post.id === 0 ? 'New post' : draft ? 'Draft' : 'Post'}
                back={{ href: calendar, label: 'Social media' }}
                description={!draft && post.scheduled_at ? new Date(post.scheduled_at).toLocaleString() : undefined}
            >
                {post.id !== 0 && (
                    <>
                        <Status value={post.status} />
                        {post.status !== 'scheduled' && (
                            <Confirm
                                label="Delete"
                                question={
                                    draft
                                        ? 'Delete this draft?'
                                        : 'Delete this from the calendar? It stays on your accounts.'
                                }
                                href={path}
                            />
                        )}
                        {pending && (
                            <Button variant="outline" onClick={() => router.delete(`${path}/schedule`, act)}>
                                Change it
                            </Button>
                        )}
                        <Button variant="outline" onClick={() => router.post(`${path}/copies`, {}, act)}>
                            Copy
                        </Button>
                        {post.status === 'failed' && (
                            <Button onClick={() => router.post(`${path}/retries`, {}, act)}>Try again</Button>
                        )}
                    </>
                )}
            </PageHeader>
            {post.status === 'scheduled' && !pending && <Watch />}
            {refused && <Notice tone="danger">{refused}</Notice>}
            {draft ? (
                <Editor key={post.id} post={post} accounts={accounts} problems={problems} />
            ) : (
                <Result post={post} networks={networks} />
            )}
        </>
    );
}

function Editor({ post, accounts, problems }: Omit<Props, 'networks'>) {
    const chosen = post.id === 0 ? accounts.map(({ id }) => ({ id, text: '' })) : [];
    const form = useForm({
        text: post.text,
        link: post.link,
        link_title: post.link_title,
        images: post.images,
        accounts: [
            ...chosen,
            ...post.deliveries.flatMap(({ social_account_id: id, text }) => (id === null ? [] : [{ id, text }])),
        ],
        scheduled_at: post.scheduled_at,
    });
    const { data, processing } = form;
    const errors = form.errors as Record<string, string | undefined>;

    const send = (action: '' | 'schedule' | 'now') => {
        form.transform((now) => ({ ...now, action }));
        const options = { preserveScroll: true, onSuccess: () => form.setDefaults() };

        if (post.id === 0) {
            form.post(`${calendar}/posts`, options);
        } else {
            form.put(`${calendar}/posts/${post.id}`, options);
        }
    };

    const submit = (event: FormEvent) => {
        event.preventDefault();
        send('');
    };

    return (
        <form onSubmit={submit} className="grid items-start gap-6 lg:grid-cols-3">
            <div className="grid gap-6 lg:col-span-2">
                {problems.length > 0 && !form.isDirty && (
                    <Notice>
                        {problems.map((problem) => (
                            <span key={problem} className="block">
                                {problem}
                            </span>
                        ))}
                    </Notice>
                )}
                <Card>
                    <CardContent className="grid gap-5">
                        <TextAreaField
                            label="Text"
                            rows={6}
                            value={data.text}
                            error={errors.text}
                            onChange={(text) => form.setData('text', text)}
                        />
                        <TextField
                            label="Link"
                            type="url"
                            placeholder="https://"
                            help="Links to your own store also say which network a visitor came from, for your analytics."
                            value={data.link}
                            error={errors.link}
                            onChange={(link) => form.setData((now) => ({ ...now, link, link_title: '' }))}
                        />
                        <Images
                            images={data.images}
                            error={errors.images}
                            onChange={(change) => form.setData((now) => ({ ...now, images: change(now.images) }))}
                        />
                        <FromProduct
                            onFill={({ title, link, images }) =>
                                form.setData((now) => ({
                                    ...now,
                                    text: now.text || title,
                                    link,
                                    link_title: title,
                                    images: now.images.length > 0 ? now.images : images,
                                }))
                            }
                        />
                    </CardContent>
                </Card>
            </div>
            <div className="grid gap-6">
                <Card>
                    <CardHeader>
                        <CardTitle>Where</CardTitle>
                    </CardHeader>
                    <CardContent className="grid gap-4">
                        {accounts.length === 0 && <Empty>No account is connected yet.</Empty>}
                        {accounts.map((account) => (
                            <Target
                                key={account.id}
                                account={account}
                                shared={data.text}
                                hasImages={data.images.length > 0}
                                hasLink={data.link !== ''}
                                target={data.accounts.find(({ id }) => id === account.id)}
                                onChange={(target) =>
                                    form.setData((now) => ({
                                        ...now,
                                        accounts: [
                                            ...now.accounts.filter(({ id }) => id !== account.id),
                                            ...(target ? [target] : []),
                                        ],
                                    }))
                                }
                            />
                        ))}
                        {errors.accounts && (
                            <p role="alert" className="text-sm text-destructive">
                                {errors.accounts}
                            </p>
                        )}
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader>
                        <CardTitle>When</CardTitle>
                    </CardHeader>
                    <CardContent className="grid gap-4">
                        <TextField
                            label="Date and time"
                            help="In your own time zone."
                            type="datetime-local"
                            value={toField(data.scheduled_at)}
                            error={errors.scheduled_at}
                            onChange={(at) => form.setData('scheduled_at', at ? new Date(at).toISOString() : null)}
                        />
                        <div className="flex flex-wrap gap-2">
                            <Button
                                type="button"
                                disabled={processing || !data.scheduled_at}
                                onClick={() => send('schedule')}
                            >
                                Schedule
                            </Button>
                            <Button type="button" variant="outline" disabled={processing} onClick={() => send('now')}>
                                Post now
                            </Button>
                            <Button variant="outline" disabled={processing}>
                                Save draft
                            </Button>
                        </div>
                    </CardContent>
                </Card>
            </div>
        </form>
    );
}

interface TargetProps {
    account: Place;
    shared: string;
    hasImages: boolean;
    hasLink: boolean;
    /** Undefined when this account isn't chosen. */
    target?: { id: number; text: string };
    onChange: (target: { id: number; text: string } | undefined) => void;
}

function Target({ account, shared, hasImages, hasLink, target, onChange }: TargetProps) {
    const [own, setOwn] = useState(!!target?.text);
    const { traits } = account;
    const length = Array.from(target?.text || shared).length;
    const over = length > traits.max_text;
    const notes = [
        over && 'Too long.',
        traits.needs_image && !hasImages && 'Needs an image.',
        traits.ignores_links && hasLink && 'Shows no links.',
    ].filter(Boolean);

    return (
        <div className="grid gap-2">
            <CheckField
                label={account.name}
                help={account.network_name}
                checked={!!target}
                onChange={(checked) => onChange(checked ? { id: account.id, text: '' } : undefined)}
            />
            {target && (
                <div className="ml-6 grid gap-2">
                    {own ? (
                        <TextAreaField
                            label={`Text for ${account.name}`}
                            help="Leave it empty to use the shared text."
                            value={target.text}
                            onChange={(text) => onChange({ ...target, text })}
                        />
                    ) : (
                        <Button
                            type="button"
                            variant="link"
                            size="sm"
                            className="h-auto w-fit p-0"
                            aria-label={`Write another text for ${account.name}`}
                            onClick={() => {
                                setOwn(true);
                                onChange({ ...target, text: shared });
                            }}
                        >
                            Write another text
                        </Button>
                    )}
                    <p className={over ? 'text-xs text-destructive' : 'text-xs text-muted-foreground'}>
                        {length.toLocaleString()} of {traits.max_text.toLocaleString()} characters. {notes.join(' ')}
                    </p>
                </div>
            )}
        </div>
    );
}

interface ImagesProps {
    images: SocialImage[];
    error?: string;
    onChange: (change: (images: SocialImage[]) => SocialImage[]) => void;
}

function Images({ images, error, onChange }: ImagesProps) {
    const upload = useHttp<{ image: File | null }, { url: string }>({ image: null });

    const send = (file: File | undefined) => {
        if (file) {
            upload.transform(() => ({ image: file }));
            void upload.post('/admin/products/images', {
                onSuccess: ({ url }) => onChange((now) => [...now, { url, alt: '' }]),
            });
        }
    };

    return (
        <div className="grid gap-3">
            {images.map((image, index) => (
                // The same image may be there twice, and its place is what tells it apart...
                // oxlint-disable-next-line react/no-array-index-key
                <div key={index} className="flex items-start gap-3 rounded-md border p-3">
                    <img src={image.url} alt="" className="size-20 rounded-md object-cover" />
                    <TextField
                        label="Description"
                        help="For people who can't see the image."
                        className="flex-1"
                        value={image.alt}
                        onChange={(alt) =>
                            onChange((now) => now.map((each, i) => (i === index ? { ...each, alt } : each)))
                        }
                    />
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        aria-label={`Remove image ${index + 1}`}
                        onClick={() => onChange((now) => now.filter((_, i) => i !== index))}
                    >
                        <Trash2 aria-hidden />
                    </Button>
                </div>
            ))}
            <label className="grid justify-items-start gap-1.5 text-sm font-medium">
                {images.length > 0 ? 'Add another image' : 'Image'}
                <input
                    type="file"
                    accept="image/jpeg,image/png,image/webp"
                    className="max-w-full text-sm font-normal"
                    disabled={upload.processing}
                    onChange={(event) => {
                        send(event.target.files?.[0]);
                        event.target.value = '';
                    }}
                />
                {upload.processing && <span className="text-xs font-normal text-muted-foreground">Uploading...</span>}
            </label>
            {(upload.errors.image || error) && (
                <p role="alert" className="text-sm text-destructive">
                    {upload.errors.image ?? error}
                </p>
            )}
        </div>
    );
}

interface Suggestion {
    title: string;
    link: string;
    images: SocialImage[];
}

function FromProduct({ onFill }: { onFill: (suggestion: Suggestion) => void }) {
    const [open, setOpen] = useState(false);
    const http = useHttp<Record<string, never>, Suggestion>({});

    if (!open) {
        return (
            <Button type="button" variant="outline" className="w-fit" onClick={() => setOpen(true)}>
                Fill in from a product
            </Button>
        );
    }

    return (
        <ProductPicker
            title="Take the link and image from a product"
            onChoose={({ id }) =>
                void http.get(`${calendar}/products/${id}`, {
                    onSuccess: (suggestion) => {
                        onFill(suggestion);
                        setOpen(false);
                    },
                })
            }
        />
    );
}

const outcomes = { draft: 'draft', waiting: 'scheduled', posted: 'posted', failed: 'failed' };

/** Looks again while a post is going out. */
function Watch() {
    usePoll(5000, { only: ['post'] });

    return null;
}

function Result({ post, networks }: Pick<Props, 'post' | 'networks'>) {
    return (
        <div className="grid items-start gap-6 lg:grid-cols-3">
            <Card className="lg:col-span-2">
                <CardContent className="grid gap-4">
                    <p className="whitespace-pre-wrap">{post.text}</p>
                    {post.link && (
                        <a href={post.link} className="w-fit break-all underline underline-offset-4">
                            {post.link_title || post.link}
                        </a>
                    )}
                    <div className="flex flex-wrap gap-3">
                        {post.images.map((image, index) => (
                            // oxlint-disable-next-line react/no-array-index-key
                            <img key={index} src={image.url} alt={image.alt} className="max-h-60 rounded-md border" />
                        ))}
                    </div>
                </CardContent>
            </Card>
            <Card>
                <CardHeader>
                    <CardTitle>Accounts</CardTitle>
                </CardHeader>
                <CardContent className="grid gap-4">
                    {post.deliveries.map((delivery) => (
                        <div key={delivery.id} className="grid gap-1 text-sm">
                            <div className="flex items-center justify-between gap-2">
                                <span className="min-w-0 truncate font-medium">{delivery.account_name}</span>
                                <Status value={outcomes[delivery.status]} />
                            </div>
                            <p className="text-muted-foreground">{networks[delivery.network] ?? delivery.network}</p>
                            {delivery.text && <p className="whitespace-pre-wrap">{delivery.text}</p>}
                            {delivery.reason && <p className="text-destructive">{delivery.reason}</p>}
                            {delivery.url && (
                                <a
                                    href={delivery.url}
                                    target="_blank"
                                    rel="noreferrer"
                                    className="flex w-fit items-center gap-1 underline underline-offset-4"
                                >
                                    See the post <ExternalLink className="size-3.5" aria-hidden />
                                </a>
                            )}
                        </div>
                    ))}
                </CardContent>
            </Card>
        </div>
    );
}
