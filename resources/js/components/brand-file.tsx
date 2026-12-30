import { useHttp } from '@inertiajs/react';
import { useId, useState } from 'react';

import { FieldNote } from '@/components/field';
import { FileButton } from '@/components/gallery';
import { Button } from '@/components/ui/button';
import type { BrandFile } from '@/lib/branding';
import { toPNG } from '@/lib/png';

interface BrandFileFieldProps {
    kind: 'image' | 'font';
    label: string;
    help: string;
    accept?: string;
    file: BrandFile | null;
    error?: string;
    /** An image that mail apps can't show comes with a PNG of it, if the browser can make one. */
    onChange: (file: BrandFile | null, png: BrandFile | null) => void;
}

const upload = '/admin/website/branding/files';

/** A file that is uploaded as soon as someone chooses it, and used once they save. */
export function BrandFileField({ kind, label, help, accept, file, error, onChange }: BrandFileFieldProps) {
    const original = useHttp<{ kind: string; file: File | null }, BrandFile>({ kind, file: null });
    const copy = useHttp<{ kind: string; file: File | null }, BrandFile>({ kind, file: null });
    const [busy, setBusy] = useState(false);
    const id = useId();

    const send = async (chosen: File | undefined) => {
        if (!chosen) {
            return;
        }

        let kept: BrandFile | null = null;
        let png: BrandFile | null = null;
        setBusy(true);
        try {
            original.transform(() => ({ kind, file: chosen }));
            await original.post(upload, { onSuccess: (answer) => void (kept = answer) });

            if (kept && kind === 'image' && !/\.(png|jpg)$/.test((kept as BrandFile).url)) {
                const made = await toPNG(chosen);
                copy.transform(() => ({ kind, file: made }));
                await copy.post(upload, { onSuccess: (answer) => void (png = answer) });
            }
        } catch {
            // The field shows what is wrong with the file, and emails do without a PNG...
        }
        setBusy(false);

        if (kept) {
            onChange(kept, png);
        }
    };

    return (
        <div role="group" aria-labelledby={id} className="grid justify-items-start gap-2">
            <p id={id} className="text-sm leading-none font-medium">
                {label}
            </p>
            {file && kind === 'image' && (
                <img
                    src={file.url}
                    alt={`Your ${label.toLowerCase()}`}
                    className="h-16 max-w-full rounded-md border bg-[repeating-conic-gradient(#d5d9da_0_25%,#eef0f0_0_50%)] bg-size-[1rem_1rem] object-contain p-2"
                />
            )}
            {file && kind === 'font' && (
                <p className="text-sm text-muted-foreground">You have your own font here. The preview shows it.</p>
            )}
            <div className="flex flex-wrap items-center gap-2">
                <FileButton
                    label={busy ? 'Uploading...' : file ? 'Choose another' : 'Choose a file'}
                    accept={accept ?? (kind === 'image' ? '.svg,.png,.jpg,.jpeg,.webp' : '.woff2,.woff,.ttf,.otf')}
                    busy={busy}
                    onChoose={(chosen) => void send(chosen)}
                />
                {file && (
                    <Button type="button" variant="ghost" size="sm" onClick={() => onChange(null, null)}>
                        Remove
                    </Button>
                )}
            </div>
            <FieldNote id={`${id}-note`} error={original.errors.file ?? error} help={help} />
        </div>
    );
}
