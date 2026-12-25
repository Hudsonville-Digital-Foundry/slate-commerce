import { useHttp } from '@inertiajs/react';
import { useState } from 'react';

import { TextField } from '@/components/field';
import { Button } from '@/components/ui/button';

interface PictureProps {
    url: string;
    alt: string;
    error?: string;
    onChange: (image: { image_url?: string; image_alt?: string }) => void;
}

/** One picture that is uploaded as soon as someone chooses it. */
export function Picture({ url, alt, error, onChange }: PictureProps) {
    const upload = useHttp<{ image: File | null }, { url: string }>({ image: null });
    const [name, setName] = useState('');

    const send = (file: File | undefined) => {
        if (file) {
            setName(file.name);
            upload.transform(() => ({ image: file }));
            void upload.post('/admin/products/images', { onSuccess: (sent) => onChange({ image_url: sent.url }) });
        }
    };

    return (
        <div className="grid min-w-0 grid-cols-1 gap-4">
            {url && (
                <>
                    <img src={url} alt="" className="max-h-60 w-full rounded-md border object-cover" />
                    <TextField
                        label="Description"
                        help="For people who can't see the picture."
                        value={alt}
                        onChange={(text) => onChange({ image_alt: text })}
                    />
                    <Button
                        type="button"
                        variant="outline"
                        className="w-fit"
                        onClick={() => onChange({ image_url: '', image_alt: '' })}
                    >
                        Remove the picture
                    </Button>
                </>
            )}
            <label className="grid min-w-0 grid-cols-1 justify-items-start gap-1.5 text-sm font-medium">
                {url ? 'Choose another' : 'Choose a picture'}
                <input
                    type="file"
                    accept="image/jpeg,image/png,image/webp,image/gif"
                    className="max-w-full text-sm font-normal"
                    disabled={upload.processing}
                    onChange={(event) => {
                        send(event.target.files?.[0]);
                        event.target.value = '';
                    }}
                />
            </label>
            {upload.processing && <p className="text-xs text-muted-foreground">Uploading {name}...</p>}
            {(upload.errors.image || error) && (
                <p role="alert" className="text-sm text-destructive">
                    {upload.errors.image ?? error}
                </p>
            )}
        </div>
    );
}
