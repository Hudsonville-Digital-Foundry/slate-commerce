import { useHttp } from '@inertiajs/react';
import { ArrowDown, ArrowUp, Play, RotateCw, Trash2 } from 'lucide-react';
import { useEffect, useRef } from 'react';

import { CheckField, TextField } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import type { Medium } from '@/types';

const imageTypes = 'image/jpeg,image/png,image/webp,image/gif,image/avif';
const videoTypes = 'video/mp4,video/webm,video/quicktime,.mov,.m4v';

interface GalleryProps {
    media: Medium[];
    error?: string;
    /** Changes what the form has by then, because files take a while to arrive. */
    onChange: (change: (media: Medium[]) => Medium[]) => void;
}

/** The images and videos of a product. */
export function Gallery({ media, error, onChange }: GalleryProps) {
    const image = useHttp<{ image: File | null }, Medium>({ image: null });
    const video = useHttp<{ video: File | null }, Medium>({ video: null });
    const link = useHttp<{ link: string }, Medium>({ link: '' });

    const add = (added: Medium) =>
        onChange((now) => (now.some((each) => each.url === added.url) ? now : [...now, added]));
    const change = (url: string, values: Partial<Medium>) =>
        onChange((now) => now.map((each) => (each.url === url ? { ...each, ...values } : each)));
    const update = ({ url, video, thumbnail_url }: Medium) =>
        onChange((now) =>
            now.map((each) =>
                // A cover that someone chose stays when the video gets one of its own...
                each.url === url ? { ...each, video, ...(each.cover_url === '' && { thumbnail_url }) } : each,
            ),
        );
    const move = (index: number, by: number) =>
        onChange((now) => {
            const moved = [...now];
            moved.splice(index + by, 0, ...moved.splice(index, 1));

            return moved;
        });

    useProgress(media, update);

    const send = (file: File | undefined) => {
        if (!file) {
            return;
        }

        if (file.type.startsWith('image/')) {
            image.transform(() => ({ image: file }));
            void image.post('/admin/products/images', { onSuccess: add });
        } else {
            video.transform(() => ({ video: file }));
            void video.post('/admin/videos', { onSuccess: add });
        }
    };

    const addLink = () =>
        void link.post('/admin/videos', {
            onSuccess: (added) => {
                add(added);
                link.setData('link', '');
            },
        });

    const busy = image.processing || video.processing;
    const percentage = (video.processing ? video : image).progress?.percentage;
    const problem = image.errors.image ?? video.errors.video ?? error;

    return (
        <Card>
            <CardHeader>
                <CardTitle>
                    <h2>Images and videos</h2>
                </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4">
                {media.map((medium, index) => (
                    <Row
                        key={medium.url}
                        medium={medium}
                        onChange={(values) => change(medium.url, values)}
                        onMoveUp={index > 0 ? () => move(index, -1) : undefined}
                        onMoveDown={index < media.length - 1 ? () => move(index, 1) : undefined}
                        onRemove={() => onChange((now) => now.filter((each) => each.url !== medium.url))}
                    />
                ))}
                <div>
                    <FileButton
                        label={busy ? `Uploading ${percentage ?? 0}%` : 'Add image or video'}
                        accept={`${imageTypes},${videoTypes}`}
                        busy={busy}
                        onChoose={send}
                    />
                    <p className="mt-2.5 text-xs text-muted-foreground">
                        Images up to 10 MB. MP4, WebM or MOV videos up to 500 MB and 10 minutes.
                    </p>
                </div>
                {problem && (
                    <p role="alert" className="text-sm text-destructive">
                        {problem}
                    </p>
                )}
                <div className="flex items-start gap-2">
                    <TextField
                        className="flex-1"
                        label="YouTube or Vimeo link"
                        type="url"
                        value={link.data.link}
                        error={link.errors.link}
                        onChange={(value) => link.setData('link', value)}
                        onKeyDown={(event) => {
                            // Enter would save the product...
                            if (event.key === 'Enter') {
                                event.preventDefault();
                                addLink();
                            }
                        }}
                    />
                    <Button
                        type="button"
                        variant="outline"
                        className="mt-5"
                        disabled={link.processing || link.data.link === ''}
                        onClick={addLink}
                    >
                        Add link
                    </Button>
                </div>
            </CardContent>
        </Card>
    );
}

/** Keeps up with videos that the server is still working on. */
function useProgress(media: Medium[], update: (now: Medium) => void) {
    const latest = useRef(update);
    latest.current = update;

    const working = media
        .flatMap(({ video }) => (video && ['waiting', 'running'].includes(video.status) ? [video.id] : []))
        .join();

    useEffect(() => {
        if (working === '') {
            return;
        }

        const timer = setInterval(() => {
            for (const id of working.split(',')) {
                fetch(`/admin/videos/${id}`, { headers: { Accept: 'application/json' } })
                    .then((answer) => (answer.ok ? (answer.json() as Promise<Medium>) : undefined))
                    .then(
                        (now) => now && latest.current(now),
                        // It's asked again in a moment...
                        () => undefined,
                    );
            }
        }, 3000);

        return () => clearInterval(timer);
    }, [working]);
}

function Row({
    medium,
    onChange,
    onMoveUp,
    onMoveDown,
    onRemove,
}: {
    medium: Medium;
    onChange: (values: Partial<Medium>) => void;
    onMoveUp?: () => void;
    onMoveDown?: () => void;
    onRemove: () => void;
}) {
    const { video } = medium;
    const kind = video ? 'video' : 'image';

    return (
        <div className="grid gap-2">
            <div className="flex items-end gap-3">
                <Thumbnail medium={medium} />
                <TextField
                    className="min-w-0 flex-1"
                    label={`What the ${kind} shows`}
                    value={medium.alt}
                    onChange={(alt) => onChange({ alt })}
                />
                <div className="flex">
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        aria-label={`Move ${kind} up`}
                        disabled={!onMoveUp}
                        onClick={onMoveUp}
                    >
                        <ArrowUp />
                    </Button>
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        aria-label={`Move ${kind} down`}
                        disabled={!onMoveDown}
                        onClick={onMoveDown}
                    >
                        <ArrowDown />
                    </Button>
                    <Button type="button" variant="ghost" size="icon" aria-label={`Remove ${kind}`} onClick={onRemove}>
                        <Trash2 />
                    </Button>
                </div>
            </div>
            {video && <VideoOptions medium={medium} onChange={onChange} />}
        </div>
    );
}

function Thumbnail({ medium }: { medium: Medium }) {
    return (
        <div className="relative size-16 shrink-0 overflow-hidden rounded border bg-muted">
            {medium.thumbnail_url && <img src={medium.thumbnail_url} alt="" className="size-full object-cover" />}
            {medium.video && (
                <span className="absolute inset-0 m-auto grid size-7 place-items-center rounded-full bg-black/65 text-white">
                    <Play className="size-3.5 fill-current" />
                </span>
            )}
        </div>
    );
}

function VideoOptions({ medium, onChange }: { medium: Medium; onChange: (values: Partial<Medium>) => void }) {
    const upload = useHttp<{ image: File | null }, Medium>({ image: null });
    const retry = useHttp<Record<string, never>, Medium>({});
    const video = medium.video!;

    const setCover = (file: File | undefined) => {
        if (file) {
            upload.transform(() => ({ image: file }));
            void upload.post('/admin/products/images', {
                onSuccess: ({ url, thumbnail_url }) => onChange({ cover_url: url, thumbnail_url }),
            });
        }
    };

    return (
        <div className="grid gap-2 pl-19 text-sm">
            <Status video={video} />
            {video.status === 'failed' && (
                <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    className="w-fit"
                    disabled={retry.processing}
                    onClick={() =>
                        void retry.post(`/admin/videos/${video.id}/conversions`, {
                            onSuccess: (now) => onChange({ video: now.video }),
                        })
                    }
                >
                    <RotateCw /> Try again
                </Button>
            )}
            <div className="flex flex-wrap items-center gap-x-5 gap-y-2">
                {video.provider === '' && (
                    <CheckField
                        label="Play by itself, without sound"
                        checked={medium.loops}
                        onChange={(loops) => onChange({ loops })}
                    />
                )}
                <FileButton
                    label={upload.processing ? 'Uploading' : medium.cover_url ? 'Replace cover' : 'Choose cover'}
                    accept={imageTypes}
                    busy={upload.processing}
                    onChoose={setCover}
                />
            </div>
            {upload.errors.image && (
                <p role="alert" className="text-destructive">
                    {upload.errors.image}
                </p>
            )}
        </div>
    );
}

function Status({ video }: { video: NonNullable<Medium['video']> }) {
    const linked = video.provider !== '';

    if (video.status === 'failed') {
        return (
            <p role="alert" className="text-destructive">
                {video.problem}
            </p>
        );
    }

    if (video.status === 'ready') {
        const seconds = Math.round(video.seconds);

        return (
            <p className="text-muted-foreground">
                {linked
                    ? { youtube: 'On YouTube', vimeo: 'On Vimeo', '': '' }[video.provider]
                    : `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`}
            </p>
        );
    }

    if (linked) {
        return <p className="text-muted-foreground">Getting the cover</p>;
    }

    return (
        <div className="grid gap-1.5">
            <p className="text-muted-foreground">
                {video.status === 'waiting' ? 'Waiting to be converted' : `Converting, ${video.progress}%`}. You can
                save the product now. Shoppers see the video when it&apos;s ready.
            </p>
            <div
                role="progressbar"
                aria-label="Converting"
                aria-valuenow={video.progress}
                className="h-1.5 overflow-hidden rounded-full bg-muted"
            >
                <div className="h-full bg-brand-strong" style={{ width: `${video.progress}%` }} />
            </div>
        </div>
    );
}

export function FileButton({
    label,
    accept,
    busy,
    onChoose,
}: {
    label: string;
    accept?: string;
    busy: boolean;
    onChoose: (file: File | undefined) => void;
}) {
    return (
        <label className="w-fit cursor-pointer rounded-md border px-3 py-1.5 text-sm font-medium shadow-xs focus-within:ring-[3px] focus-within:ring-ring/50 hover:bg-accent">
            {label}
            <input
                type="file"
                accept={accept}
                className="sr-only"
                disabled={busy}
                onChange={(event) => {
                    onChoose(event.target.files?.[0]);
                    event.target.value = '';
                }}
            />
        </label>
    );
}
