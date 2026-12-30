/** The biggest that an email shows a logo, times about three for sharp screens. */
const [mostWide, mostTall] = [1200, 216];

/** Draws an image as a PNG, because Gmail and Outlook don't show SVG or WebP everywhere. */
export async function toPNG(file: File): Promise<File> {
    const address = URL.createObjectURL(file);

    try {
        const image = new Image();
        image.src = address;
        await image.decode();

        const [width, height] = await sizeOf(file, image);
        const scale = Math.min(mostWide / width, mostTall / height);
        const canvas = document.createElement('canvas');
        canvas.width = Math.max(1, Math.round(width * scale));
        canvas.height = Math.max(1, Math.round(height * scale));
        canvas.getContext('2d')!.drawImage(image, 0, 0, canvas.width, canvas.height);

        const blob = await new Promise<Blob | null>((done) => canvas.toBlob(done, 'image/png'));
        if (!blob) {
            throw new Error('The browser could not make a PNG.');
        }

        return new File([blob], 'logo.png', { type: 'image/png' });
    } finally {
        URL.revokeObjectURL(address);
    }
}

/** An SVG may only have a viewBox, and browsers don't agree on how big it is then. */
async function sizeOf(file: File, image: HTMLImageElement): Promise<[number, number]> {
    if (file.type === 'image/svg+xml') {
        const viewBox = /<svg\b[^>]*?\sviewBox\s*=\s*["']([^"']+)["']/.exec(await file.text())?.[1] ?? '';
        const [, , width, height] = viewBox
            .trim()
            .split(/[\s,]+/)
            .map(Number);

        if (width && height) {
            return [width, height];
        }
    }

    return [image.naturalWidth || 300, image.naturalHeight || 150];
}
