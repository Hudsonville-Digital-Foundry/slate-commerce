import { useHttp } from '@inertiajs/react';
import { X } from 'lucide-react';

import { FileButton } from '@/components/gallery';
import { Button } from '@/components/ui/button';
import type { Medium, Photo } from '@/types';

interface CopyPhotosProps {
    photos: Photo[];
    /** What the photos show, such as PSA 9. */
    name: string;
    error?: string;
    /** Changes what the form has by then, because files take a while to arrive. */
    onChange: (change: (photos: Photo[]) => Photo[]) => void;
}

/** Photos of something that is one of a kind, such as both sides of a graded card. */
export function CopyPhotos({ photos, name, error, onChange }: CopyPhotosProps) {
    const upload = useHttp<{ image: File | null }, Medium>({ image: null });

    const send = (file: File | undefined) => {
        if (!file) {
            return;
        }

        upload.transform(() => ({ image: file }));
        void upload
            .post('/admin/products/images', {
                onSuccess: ({ url, thumbnail_url }) =>
                    onChange((now) =>
                        now.some((photo) => photo.url === url) ? now : [...now, { url, alt: '', thumbnail_url }],
                    ),
            })
            // What went wrong is in upload.errors...
            .catch(() => undefined);
    };
    const problem = upload.errors.image ?? error;

    return (
        <div className="grid w-full gap-2 sm:col-span-2">
            <div className="flex flex-wrap items-center gap-3">
                {photos.map((photo, index) => (
                    <div key={photo.url} className="relative">
                        <img
                            src={photo.thumbnail_url}
                            alt={photo.alt || `Photo ${index + 1} of ${name}`}
                            className="h-20 w-15 rounded-md border object-cover"
                        />
                        <Button
                            type="button"
                            variant="outline"
                            size="icon-sm"
                            className="absolute -top-2 -right-2 size-6 rounded-full"
                            aria-label={`Remove photo ${index + 1} of ${name}`}
                            onClick={() => onChange((now) => now.filter(({ url }) => url !== photo.url))}
                        >
                            <X />
                        </Button>
                    </div>
                ))}
                <FileButton
                    label={upload.processing ? `Uploading ${upload.progress?.percentage ?? 0}%` : 'Add photo'}
                    accept="image/jpeg,image/png,image/webp,image/avif"
                    busy={upload.processing}
                    onChoose={send}
                />
            </div>
            {problem && (
                <p role="alert" className="text-sm text-destructive">
                    {problem}
                </p>
            )}
        </div>
    );
}
